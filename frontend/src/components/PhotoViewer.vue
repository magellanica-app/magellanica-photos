<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { useDisplay } from 'vuetify'

import { api, copyUrl, downloadUrl, isVideo, motionUrl, originalUrl, previewUrl, videoUrl, type AlbumRef, type Photo, type TagRef, type ViewerField } from '../api/client'
import { formatLongDate, t } from '../i18n'
import { apiError } from '../i18n/apiErrors'
import { aperture, exposureTime, placeText, round } from '../lib/photoText'
import { rawFormats } from '../lib/rawFormats'
import { useAppearanceStore } from '../stores/appearance'
import { useAuthStore } from '../stores/auth'
import { useNoticesStore } from '../stores/notices'
import { usePhotosStore } from '../stores/photos'
import AppDialog from './AppDialog.vue'
import AppFormGroup from './AppFormGroup.vue'
import { useUsersStore } from '../stores/users'
import ViewerInfo from './ViewerInfo.vue'

// paused leaves the keyboard to a dialog opened over the viewer.
const props = defineProps<{
  photos: Photo[]
  photo: Photo
  canTag: boolean
  // Whether the viewer offers to add the photo to an album: the user's own, in a library list.
  canAddToAlbum: boolean
  canManage: boolean
  // Whether the viewer offers to find photos that look like this one.
  canFindSimilar: boolean
  // Whether the viewer offers to archive the photo: not in the trash.
  canArchive: boolean
  // The photo is another user's in the current user's album.
  canSetCover?: boolean
  paused: boolean
}>()
const emit = defineEmits<{
  close: []
  navigate: [photo: Photo]
  trash: [photo: Photo]
  archive: [photo: Photo, value: boolean, done: (ok: boolean) => void]
  cover: [photo: Photo]
  tags: [photo: Photo]
  album: [photo: Photo]
  leaveAlbum: [photo: Photo, album: AlbumRef, done: () => void]
  share: [photo: Photo]
  similar: [photo: Photo]
  // The photo came back changed, such as turned, and replaces the one shown.
  changed: [photo: Photo]
}>()


const auth = useAuthStore()
const users = useUsersStore()

// Versions can replace the image, details and download. Navigation and
// library actions still use the photo that opened the viewer.
const original = ref<Photo | null>(null)
const raw = ref<Photo | null>(null)
const selectedVersion = ref<'edited' | 'raw' | null>(null)
const shown = computed(() => (selectedVersion.value === 'raw' ? raw.value : selectedVersion.value === 'edited' ? original.value : null) ?? props.photo)

// Whether the photo is the user's favorite, which only the photo's own
// address tells: undefined until it answers, null where the photo has no mark.
// The heart acts on the photo of the list, also while its original is shown.
const favorite = ref<boolean | null | undefined>(undefined)
// Whether the photo is in the user's archive, which the photo's own address
// tells too.
const archived = ref<boolean | null>(null)
// What the photo's own address tells about a file in a library folder: whether
// it cannot be read now, and, to the owner, its path. A photo stored in the
// library has no entry.
const libraryFiles = ref(new Map<number, { missing: boolean; path: string | null }>())
const libraryFile = computed(() => libraryFiles.value.get(shown.value.id))

function noteLibraryFile(photo: Photo) {
  if (photo.fileMissing !== undefined) {
    libraryFiles.value.set(photo.id, { missing: photo.fileMissing, path: photo.sourcePath ?? null })
  }
}

watch(
  () => props.photo.id,
  async (id) => {
    selectedVersion.value = null
    original.value = null
    raw.value = null
    // Where the last photo had no mark, or this one is in the trash, no heart
    // is drawn ahead of the answer, or it would blink.
    favorite.value = props.photo.deletedAt || favorite.value === null ? null : undefined
    archived.value = null
    libraryFiles.value = new Map()
    const { data } = await api.GET('/photos/{id}', { params: { path: { id } } })
    if (id !== props.photo.id) {
      return
    }
    if (!data) {
      favorite.value = null
      return
    }
    favorite.value = data.favorite ?? null
    archived.value = data.archived ?? null
    noteLibraryFile(data)
    const editedVersion = data.versions?.find((v) => v.kind === 'edited')
    if (editedVersion) {
      const { data: photo } = await api.GET('/photos/{id}', { params: { path: { id: editedVersion.id } } })
      if (id !== props.photo.id) {
        return
      }
      original.value = photo ?? null
      if (photo) {
        noteLibraryFile(photo)
      }
    }
    const rawVersion = data.versions?.find((v) => v.kind === 'raw')
      ?? original.value?.versions?.find((v) => v.kind === 'raw')
    if (rawVersion) {
      const { data: photo } = await api.GET('/photos/{id}', { params: { path: { id: rawVersion.id } } })
      if (photo && id === props.photo.id) {
        raw.value = photo
        noteLibraryFile(photo)
      }
    }
  },
  { immediate: true },
)

// The description goes with the photo to everyone who sees it; its owner
// edits it in a dialog, which keeps the keyboard while it is open.
const MAX_DESCRIPTION = 2000
const photosStore = usePhotosStore()
const saved = reactive(new Map<number, string>())
const description = computed(() => saved.get(shown.value.id) ?? shown.value.description)
const canEditDescription = computed(() => shown.value.ownerId === auth.user?.id)
const descriptionOpen = ref(false)
const descriptionDraft = ref('')
const descriptionSaving = ref(false)
const descriptionError = ref('')

// The owner turns a photo, with the versions hidden under it; the turned
// previews come back at once. Videos and photos in the trash are not turned.
const canRotate = computed(
  () => canEditDescription.value && shown.value.id === props.photo.id && !isVideo(props.photo) && !props.photo.deletedAt,
)
const rotating = ref(false)
const notices = useNoticesStore()

async function rotate(degrees: 90 | 270) {
  if (rotating.value) {
    return
  }
  rotating.value = true
  const { data, error } = await api.POST('/photos/{id}/rotate', {
    params: { path: { id: props.photo.id } },
    body: { degrees },
  })
  rotating.value = false
  if (!data) {
    notices.notify(apiError(error), 'error')
    return
  }
  photosStore.merge([data])
  emit('changed', data)
}

function editDescription() {
  descriptionDraft.value = description.value
  descriptionError.value = ''
  descriptionOpen.value = true
}

async function saveDescription() {
  const photo = shown.value
  descriptionSaving.value = true
  const { data, error } = await api.PATCH('/photos/{id}', {
    params: { path: { id: photo.id } },
    body: { description: descriptionDraft.value },
  })
  descriptionSaving.value = false
  if (!data) {
    descriptionError.value = apiError(error)
    return
  }
  saved.set(data.id, data.description)
  // A hidden original is not in the lists and must not join them.
  if (data.id === props.photo.id) {
    photosStore.merge([data])
  }
  descriptionOpen.value = false
}

// A phone has the main actions in a bar under the photo. A screen narrower
// than 960px, such as a phone on its side, has no room for the details beside the photo and lays them over
// it, closed for each viewer; a wider one remembers whether they are open.
const { xs, width } = useDisplay()
const wide = computed(() => width.value >= 960)
const appearance = useAppearanceStore()
const sheetOpen = ref(false)
const infoOpen = computed(() => (wide.value ? appearance.viewerInfo === 'open' : sheetOpen.value))

function setInfoOpen(open: boolean) {
  if (wide.value) {
    appearance.viewerInfo = open ? 'open' : 'closed'
  } else {
    sheetOpen.value = open
  }
}

watch(wide, () => (sheetOpen.value = false))

// The viewer is dark in every theme, so its controls take a dark one.
const dark = computed(() =>
  appearance.theme === 'spectrum' ? 'spectrum' : appearance.theme.endsWith('-hc') ? 'dark-hc' : 'dark',
)

// The menus take Escape and the arrows while they are open.
const moreOpen = ref(false)
const downloadOpen = ref(false)

// The user's own tags, read again when the dialog that changes them closes.
const tags = ref<TagRef[]>([])
async function loadTags() {
  const id = props.photo.id
  if (!props.canTag) {
    return
  }
  const { data } = await api.GET('/photos/{id}/tags', { params: { path: { id } } })
  if (id === props.photo.id) {
    tags.value = data ?? []
  }
}
watch(
  () => props.photo.id,
  () => {
    tags.value = []
    void loadTags()
  },
  { immediate: true },
)

// The albums that hold the photo, read while the details show them.
const albums = ref<AlbumRef[]>([])
async function loadAlbums() {
  const id = props.photo.id
  if (!props.canAddToAlbum || !infoOpen.value) {
    return
  }
  const { data } = await api.GET('/photos/{id}/albums', { params: { path: { id } } })
  if (data && id === props.photo.id) {
    albums.value = data
  }
}
watch(
  [() => props.photo.id, infoOpen],
  ([id], [previousId]) => {
    if (id !== previousId) {
      albums.value = []
    }
    void loadAlbums()
  },
  { immediate: true },
)

watch(
  () => props.paused,
  (paused) => {
    if (!paused) {
      void loadTags()
      void loadAlbums()
    }
  },
)

// The versions of the photo, when it has more than the one shown.
const versions = computed(() => {
  if (!original.value && !raw.value) {
    return []
  }
  return [
    { key: 'photo', value: null, text: original.value ? t('viewer.versionEdited') : t('viewer.versionPhoto') },
    ...(original.value ? [{ key: 'original', value: 'edited' as const, text: t('viewer.originalVersion') }] : []),
    ...(raw.value ? [{ key: 'raw', value: 'raw' as const, text: 'RAW' }] : []),
  ]
})

// Actions used less often, in groups of the "⋮" menu. The description and the
// tags are changed in the details.
interface ViewerAction {
  key: string
  icon: string
  text: string
  click: () => void
}
const menuGroups = computed(() => {
  const edit: ViewerAction[] = canRotate.value
    ? [
        { key: 'rotate-left', icon: 'fa-rotate-left', text: t('viewer.rotateLeft'), click: () => rotate(270) },
        { key: 'rotate-right', icon: 'fa-rotate-right', text: t('viewer.rotateRight'), click: () => rotate(90) },
      ]
    : []
  const photo: ViewerAction[] = [
    ...(props.canAddToAlbum ? [{ key: 'album', icon: 'fa-book-open', text: t('browser.addToAlbum'), click: () => emit('album', props.photo) }] : []),
    ...(props.canFindSimilar ? [{ key: 'similar', icon: 'fa-clone', text: t('viewer.similar'), click: () => emit('similar', props.photo) }] : []),
    ...(props.canSetCover ? [{ key: 'cover', icon: 'fa-image', text: t('album.setCover'), click: () => emit('cover', props.photo) }] : []),
    ...(archived.value !== null && props.canArchive
      ? [
          {
            key: 'archive',
            icon: archived.value ? 'fa-box-open' : 'fa-box-archive',
            text: archived.value ? t('browser.unarchive') : t('browser.archive'),
            click: toggleArchive,
          },
        ]
      : []),
  ]
  return [
    { key: 'edit', title: t('viewer.menuEdit'), actions: edit },
    { key: 'photo', title: t('viewer.menuPhoto'), actions: photo },
  ].filter((group) => group.actions.length > 0)
})

// The mark sends no event, and the photo stays in the list until the page
// loads again, also on the Favorites page, so that the viewer keeps its place.
async function toggleFavorite() {
  const id = props.photo.id
  const value = !favorite.value
  const { response } = await api.POST('/photos/favorites', { body: { ids: [id], favorite: value } })
  if (response.ok && id === props.photo.id) {
    favorite.value = value
  }
}

function toggleArchive() {
  const id = props.photo.id
  const value = !archived.value
  emit('archive', props.photo, value, (ok) => {
    if (ok && id === props.photo.id) {
      archived.value = value
    }
  })
}

const ready = computed(() => props.photos.filter((p) => p.status === 'ready'))
const index = computed(() => ready.value.findIndex((p) => p.id === props.photo.id))
const previous = computed(() => ready.value[index.value - 1])
const next = computed(() => ready.value[index.value + 1])

const hidden = computed(() => new Set<ViewerField>(auth.user?.viewerHiddenFields ?? []))

// A phone has no room for the time beside the buttons.
const date = computed(() => formatLongDate(shown.value.takenAt ?? shown.value.createdAt, !xs.value))
const owner = computed(() => (shown.value.ownerId === auth.user?.id ? null : users.author(shown.value.ownerId)))

const location = computed(() => {
  const l = shown.value.location
  if (!l || hidden.value.has('location')) {
    return null
  }
  const lat = l.latitude.toFixed(5)
  const lon = l.longitude.toFixed(5)
  const text = placeText(l)
  return { text, to: { path: '/map', query: { lat, lon, zoom: '15' } } }
})

// Under the date: what tells this photo from others, or else its name.
const subtitle = computed(() =>
  [selectedVersion.value === 'edited' && t('viewer.originalVersion'), owner.value && t('viewer.sharedBy', { owner: owner.value }), location.value?.text]
    .filter(Boolean)
    .join(' · ') || shown.value.name,
)

// The shooting settings over the photo, such as "35 mm · ƒ/2.8 · 1/250 s ·
// ISO 100", leaving out the fields the user hid in the profile.
const settings = computed(() => {
  const c = shown.value.camera
  if (!c) {
    return []
  }
  const parts: [ViewerField, unknown][] = [
    ['focalLength', c.focalLength && t('viewer.mm', { value: round(c.focalLength) })],
    ['aperture', c.fNumber && aperture(c.fNumber)],
    ['exposureTime', c.exposureTime && exposureTime(c.exposureTime)],
    ['iso', c.iso && `ISO ${c.iso}`],
    ['exposureCompensation', c.exposureCompensation && `${c.exposureCompensation > 0 ? '+' : '−'}${round(Math.abs(c.exposureCompensation))} EV`],
    ['flash', c.flash && t('viewer.flash')],
  ]
  return parts.filter(([field, text]) => text && !hidden.value.has(field)).map(([, text]) => text as string)
})

// Chosen in the profile: whether zooming in loads the original. Otherwise the
// viewer zooms the preview.
const showOriginals = computed(() => auth.user?.viewerShowsOriginals ?? false)

// Formats the browser failed to decode, such as HEIC outside Safari. Their
// originals are not downloaded again, and the viewer keeps the preview.
const undecodable = reactive(new Set<string>())

// Only the owner has the original, which carries the place and the camera; others get the
// preview and a video without its metadata.
const ownItem = computed(() => shown.value.ownerId === auth.user?.id)

// The original of a video is no image, and can be gigabytes. A turned photo
// zooms into its preview, as the original is not turned. Only the owner may load it.
function canShowOriginal(photo: Photo) {
  return photo.ownerId === auth.user?.id && !isVideo(photo) && !rawFormats.has(photo.mime) && !undecodable.has(photo.mime) && !photo.rotation
}

// The RAW under a JPEG may be one the application cannot decode: it has no preview.
const unreadable = computed(() => shown.value.status === 'failed')

// What the download button offers: the owner chooses the original or the file without metadata;
// others get only the latter.
const downloads = computed(() => {
  const id = shown.value.id
  const stripped = video.value
    ? { key: 'clean', text: t('viewer.downloadVideoClean'), href: downloadUrl(id, 'clean') }
    : { key: 'preview', text: t('viewer.downloadPreview'), href: downloadUrl(id, 'preview') }
  if (!ownItem.value) {
    return [stripped]
  }
  const own = { key: 'original', text: t('viewer.downloadOriginal'), href: downloadUrl(id, 'original') }
  return unreadable.value ? [own] : [own, stripped]
})

// A video plays in place of the photo once the user starts it: stepping
// through a library must not download every video on the way. It plays its
// H.264 copy when there is one, and its original until then. When the browser
// cannot play the original, such as HEVC in some browsers, the viewer shows
// the poster and offers the download, and waits for the copy if one is coming.
const video = computed(() => isVideo(shown.value))
const videoElement = ref<HTMLVideoElement | null>(null)
const unplayable = ref(false)

// The state of the copy, which the viewer learns again while it waits.
const videoCopy = ref(shown.value.videoCopy)
const copyReady = computed(() => videoCopy.value === 'ready')
// Others than the owner play a version without metadata until a copy is ready. It is made the
// first time someone asks, so they may wait for it as for a copy.
const cleanVideo = ref(shown.value.cleanVideo)
const sharedReady = computed(() => copyReady.value || cleanVideo.value === 'ready')

// What the video element plays, chosen when the item opens, so that a copy
// made meanwhile does not interrupt the original playing.
const videoSource = ref(playSource())
function playSource() {
  return shown.value.videoCopy === 'ready' ? copyUrl(shown.value.id) : videoUrl(shown.value.id)
}
// Whether a copy was asked for and is still being made.
const copyComing = ref(false)
let copyPoll = 0

// Asks for the copy once the user starts the video or the motion, which puts
// it before the other items waiting. Copies are made only where the
// graphics allow, so the answer may be that none is coming.
let copyAsked = 0
async function askForCopy(): Promise<boolean> {
  const id = shown.value.id
  const asked = ownItem.value ? videoCopy.value !== null : sharedReady.value || cleanVideo.value !== null
  if (asked || copyAsked === id) {
    return copyComing.value
  }
  copyAsked = id
  const { data } = await api.POST('/photos/{id}/copy', { params: { path: { id } } })
  if (id === shown.value.id && data?.queued) {
    copyComing.value = true
    pollCopy(id)
    return true
  }
  return false
}

// An HDR video plays grey in browsers that do not tone map it, such as
// Firefox, so its first play waits for the copy, which is tone mapped, rather
// than starting the original. When no copy is coming, the original plays.
const waitingForCopy = ref(false)

async function onVideoPlay() {
  const element = videoElement.value
  if (waitingForCopy.value) {
    element?.pause()
    return
  }
  const id = shown.value.id
  if (!shown.value.hdr || videoCopy.value !== null || copyAsked === id || element === null) {
    askForCopy()
    return
  }
  element.pause()
  waitingForCopy.value = true
  const coming = await askForCopy()
  if (!coming && waitingForCopy.value && id === shown.value.id) {
    stopWaitingForCopy()
  }
}

// Plays what the video element now holds: the copy, or the original when no
// copy came or the user chose not to wait, as when the transcoder stopped
// halfway or the copy of a long video takes minutes. A copy that arrives
// later does not interrupt the original. A browser may refuse to start it outside the user's click; the
// user then starts it.
function stopWaitingForCopy() {
  waitingForCopy.value = false
  nextTick(() => videoElement.value?.play().catch(() => {}))
}

function pollCopy(id: number) {
  clearTimeout(copyPoll)
  copyPoll = window.setTimeout(async () => {
    const { data } = await api.GET('/photos/{id}', { params: { path: { id } } })
    if (id !== shown.value.id) {
      return
    }
    if (!ownItem.value && data && data.videoCopy !== 'ready') {
      // Others wait for the version without metadata, unless the copy comes first.
      if (data.cleanVideo == null) {
        pollCopy(id)
        return
      }
      cleanArrived(data.cleanVideo)
      return
    }
    if (data?.videoCopy == null) {
      pollCopy(id)
      return
    }
    copyArrived(data.videoCopy)
  }, 3000)
}

// Switches to the copy where the original could not play or has not started.
function copyArrived(state: NonNullable<Photo['videoCopy']>) {
  copyComing.value = false
  clearTimeout(copyPoll)
  videoCopy.value = state
  if (waitingForCopy.value) {
    if (state === 'ready') {
      videoSource.value = copyUrl(shown.value.id)
      // An original the browser could not decode, such as HEVC, may have
      // failed while the viewer waited.
      unplayable.value = false
    }
    stopWaitingForCopy()
    return
  }
  const element = videoElement.value
  const started = element !== null && (!element.paused || element.currentTime > 0)
  if (state === 'ready' && (unplayable.value || !started)) {
    videoSource.value = copyUrl(shown.value.id)
    unplayable.value = false
  }
}

// Plays the version without metadata once it is made, in place of the request that found it missing.
function cleanArrived(state: NonNullable<Photo['cleanVideo']>) {
  copyComing.value = false
  clearTimeout(copyPoll)
  cleanVideo.value = state
  if (state === 'ready') {
    // A new address, as the element has failed on the old one.
    videoSource.value = `${videoUrl(shown.value.id)}?clean=1`
    unplayable.value = false
  }
  if (waitingForCopy.value) {
    stopWaitingForCopy()
  }
}

function onVideoUnplayable() {
  // A copy made since the item opened plays instead.
  if (copyReady.value && videoSource.value !== copyUrl(shown.value.id)) {
    videoSource.value = copyUrl(shown.value.id)
    return
  }
  unplayable.value = true
  askForCopy()
}

// Some browsers play the sound of a video they cannot decode over a black
// picture, without an error; the picture's size then stays zero.
function onVideoMetadata(event: Event) {
  if ((event.target as HTMLVideoElement).videoWidth === 0) {
    onVideoUnplayable()
  }
}

// The motion of a motion photo or a Live Photo plays once over the photo, by the button, and
// the photo comes back at its end.
const motionPlaying = ref(false)
const motionFailed = ref(false)
// Chosen when the motion starts, like the video's source.
const motionSource = ref('')
let motionFailedTimer = 0

function toggleMotion() {
  if (motionPlaying.value) {
    motionPlaying.value = false
    return
  }
  resetView()
  motionSource.value = copyReady.value ? copyUrl(shown.value.id) : motionUrl(shown.value.id, shown.value.previewVersion)
  motionPlaying.value = true
  askForCopy()
}

const motionElement = ref<HTMLVideoElement | null>(null)

// Started from code rather than by autoplay: a browser may refuse to play it
// with sound, without an error, and it then plays muted.
watch(motionElement, (element) => {
  element?.play().catch(() => {
    if (motionElement.value !== element) {
      return
    }
    element.muted = true
    element.play().catch(onMotionFailed)
  })
})

function onMotionFailed() {
  if (!copyReady.value) {
    askForCopy()
  }
  motionPlaying.value = false
  motionFailed.value = true
  clearTimeout(motionFailedTimer)
  motionFailedTimer = window.setTimeout(() => (motionFailed.value = false), 4000)
}

function onMotionMetadata(event: Event) {
  if ((event.target as HTMLVideoElement).videoWidth === 0) {
    onMotionFailed()
  }
}

watch(
  () => shown.value.id,
  () => {
    unplayable.value = false
    motionPlaying.value = false
    motionFailed.value = false
    videoCopy.value = shown.value.videoCopy
    cleanVideo.value = shown.value.cleanVideo
    videoSource.value = playSource()
    copyComing.value = false
    waitingForCopy.value = false
    clearTimeout(copyPoll)
  },
)

// Events bring the copy too, for the owner's own items.
watch(
  () => shown.value.videoCopy,
  (state) => {
    if (state !== null && videoCopy.value === null) {
      copyArrived(state)
    }
  },
)

onBeforeUnmount(() => {
  clearTimeout(motionFailedTimer)
  clearTimeout(copyPoll)
})

// The original replaces the preview only once it has been decoded, so the
// preview stays on the screen while a large file loads.
const originalShown = ref(false)
let originalRequested = 0

function loadOriginal() {
  const photo = shown.value
  if (originalShown.value || originalRequested === photo.id || !canShowOriginal(photo)) {
    return
  }
  originalRequested = photo.id
  const image = new Image()
  image.src = originalUrl(photo.id)
  image.decode().then(
    () => {
      if (shown.value.id === photo.id) {
        originalShown.value = true
      }
    },
    () => {
      undecodable.add(photo.mime)
    },
  )
}

// The version changes when the previews are made again, such as after a turn.
const source = computed(() =>
  originalShown.value ? originalUrl(shown.value.id) : previewUrl(shown.value.id, 'viewer', shown.value.previewVersion),
)

// Loads the neighbours ahead of time, so that stepping through photos feels instant.
watch(
  [previous, next],
  (neighbours) => {
    for (const photo of neighbours) {
      if (photo) {
        new Image().src = previewUrl(photo.id, 'viewer', photo.previewVersion)
      }
    }
  },
  { immediate: true },
)

// The image is laid out at the size that fits the screen, and a transform
// scales it up to the resolution of what zooming shows, one image pixel per
// CSS pixel.
const stage = ref<HTMLElement | null>(null)
const image = ref<HTMLImageElement | null>(null)
const stageSize = ref({ width: 0, height: 0 })
// The preview's own size, measured when it loads; the original replaces it
// only later and leaves this as it is.
const naturalSize = ref<{ width: number; height: number } | null>(null)

const photoSize = computed(() =>
  shown.value.width && shown.value.height ? { width: shown.value.width, height: shown.value.height } : naturalSize.value,
)

// Zooming shows the original only when the profile asks for it and the
// browser can decode it. Otherwise it enlarges the preview, which goes no
// further than the preview's own resolution: past it the photo only blurs.
const zoomSize = computed(() =>
  showOriginals.value && canShowOriginal(shown.value) ? photoSize.value : naturalSize.value,
)

// A video keeps clear of the settings and switches over its bottom edge, which
// would otherwise cover its controls and take their clicks.
const foot = ref<HTMLElement | null>(null)
const footHeight = ref(0)
const videoReserve = computed(() => (video.value ? footHeight.value : 0))

const fit = computed(() => {
  const size = photoSize.value
  if (!size || stageSize.value.width === 0) {
    return null
  }
  const height = stageSize.value.height - videoReserve.value
  const ratio = Math.min(1, stageSize.value.width / size.width, height / size.height)
  const width = size.width * ratio
  const maxScale = Math.max(1, (zoomSize.value?.width ?? 0) / width)
  return { width, height: size.height * ratio, maxScale }
})

// The scale over the fitting size, and the offset of the photo's centre from
// the centre of the screen, in screen pixels.
type View = { scale: number; x: number; y: number }
type Point = { x: number; y: number }

const view = ref<View>({ scale: 1, x: 0, y: 0 })
// Set for a zoom by a click or a key, which animates; gestures follow the
// fingers directly.
const animated = ref(false)

const zoomable = computed(() => !video.value && !motionPlaying.value && (fit.value?.maxScale ?? 1) > 1.01)
const zoomed = computed(() => view.value.scale > 1.001)

const transform = computed(() => {
  const { scale, x, y } = view.value
  return scale === 1 && x === 0 && y === 0 ? undefined : `translate(${x}px, ${y}px) scale(${scale})`
})

function clampScale(scale: number) {
  return Math.min(Math.max(scale, 1), fit.value?.maxScale ?? 1)
}

// A photo larger than the screen can move until its edge meets the edge of the
// screen; a smaller one stays in the middle.
function setView(scale: number, x: number, y: number, animate = false) {
  const f = fit.value
  if (!f) {
    return
  }
  scale = clampScale(scale)
  const spareX = Math.max(0, (f.width * scale - stageSize.value.width) / 2)
  const spareY = Math.max(0, (f.height * scale - stageSize.value.height) / 2)
  view.value = { scale, x: Math.min(Math.max(x, -spareX), spareX), y: Math.min(Math.max(y, -spareY), spareY) }
  animated.value = animate
}

function resetView(animate = false) {
  setView(1, 0, 0, animate)
}

// Scales the photo from the view start, so that the point of the photo that
// was under the screen point from comes under the screen point to. With the
// same point, as for a click or the wheel, that point stays in place.
function zoomAround(scale: number, start: View, from: Point, to: Point, animate = false) {
  const rect = stage.value?.getBoundingClientRect()
  if (!rect) {
    return
  }
  const cx = rect.left + rect.width / 2
  const cy = rect.top + rect.height / 2
  const k = clampScale(scale) / start.scale
  setView(scale, to.x - cx - k * (from.x - cx - start.x), to.y - cy - k * (from.y - cy - start.y), animate)
}

// Zoomed out for each photo and each screen size.
watch([() => shown.value.id, () => stageSize.value.width, () => stageSize.value.height], () => {
  view.value = { scale: 1, x: 0, y: 0 }
  animated.value = false
})

// The limit falls when an original turns out to be undecodable, or when the
// profile setting changes; a zoomed photo then stays zoomed, within the limit.
watch(() => fit.value?.maxScale, () => {
  const { scale, x, y } = view.value
  setView(scale, x, y)
})

// A turn shows the turned preview, as the original is not turned.
watch(
  () => [shown.value.id, shown.value.rotation],
  () => {
    originalShown.value = false
    naturalSize.value = null
  },
)

watch([() => shown.value.id, showOriginals, zoomed], () => {
  if (showOriginals.value && zoomed.value) {
    loadOriginal()
  }
}, { immediate: true })

function measure() {
  if (stage.value) {
    stageSize.value = { width: stage.value.clientWidth, height: stage.value.clientHeight }
  }
  footHeight.value = foot.value?.offsetHeight ?? 0
}

// The stage changes size with the window and with the details beside it, and
// the foot with what each photo has.
const sizes = new ResizeObserver(measure)

function onImageLoad() {
  if (image.value && !naturalSize.value) {
    naturalSize.value = { width: image.value.naturalWidth, height: image.value.naturalHeight }
  }
}

// A wheel notch zooms by about a tenth; a touchpad pinch, which comes as
// wheel events with small deltas, zooms smoothly.
function onWheel(event: WheelEvent) {
  if (!zoomable.value) {
    return
  }
  const delta = (event.deltaY || event.deltaX) * (event.deltaMode === WheelEvent.DOM_DELTA_LINE ? 16 : 1)
  const point = { x: event.clientX, y: event.clientY }
  const start = view.value
  zoomAround(start.scale * Math.exp(-Math.max(-100, Math.min(100, delta)) / 1000), start, point, point)
}

// Pointers down on the stage, by id. Moves and releases are taken from the
// window, so that a drag continues over the bars or outside the window.
const pointers = new Map<number, Point>()
let downAt: Point = { x: 0, y: 0 }

function middle(a: Point, b: Point) {
  return { x: (a.x + b.x) / 2, y: (a.y + b.y) / 2 }
}

// A horizontal swipe with one finger steps to the neighbouring photo, unless
// the photo is zoomed in, when the finger moves the photo instead. Two fingers
// zoom: the scale follows the distance between them, and the point between
// them stays under them. The mouse moves a zoomed photo too.
//
// For a swipe the photos lie in a row, and the row follows the finger, so the
// neighbour comes in from the side. On release the row slides either back or
// on to the neighbour, and only once the neighbour is in place does it become
// the viewer's photo.
type Gesture =
  | { kind: 'swipe' }
  | { kind: 'pan'; start: View; from: Point }
  | { kind: 'pinch'; start: View; from: Point; distance: number }

const SWIPE_DISTANCE = 50
const SLIDE_GAP = 16
let gesture: Gesture | null = null
const swipeOffset = ref(0)
const sliding = ref(false)
let slideTarget: Photo | null = null
let slideFallback = 0

// Starts the gesture that the pointers now down make, such as a pan with the
// finger left after a pinch.
function startGesture(swipe: boolean) {
  const [a, b] = pointers.values()
  if (gesture?.kind === 'swipe') {
    slideTo(0, null)
  }
  gesture = null
  if (a && b && zoomable.value && !sliding.value) {
    gesture = { kind: 'pinch', start: view.value, from: middle(a, b), distance: Math.max(1, Math.hypot(a.x - b.x, a.y - b.y)) }
  } else if (a && !b && zoomed.value) {
    gesture = { kind: 'pan', start: view.value, from: a }
  } else if (a && !b && swipe && !sliding.value) {
    gesture = { kind: 'swipe' }
  }
  if (gesture && gesture.kind !== 'swipe') {
    animated.value = false
  }
}

// The height of the controls a browser draws at the bottom of a video.
const VIDEO_CONTROLS = 56

function onPointerDown(event: PointerEvent) {
  // The video's own controls take the mouse, and a finger on its bottom
  // edge, where dragging along the time bar must not step to another photo.
  if (videoElement.value && event.target === videoElement.value) {
    const rect = videoElement.value.getBoundingClientRect()
    if (event.pointerType === 'mouse' || event.clientY > rect.bottom - VIDEO_CONTROLS) {
      return
    }
  }
  const point = { x: event.clientX, y: event.clientY }
  pointers.set(event.pointerId, point)
  if (pointers.size === 1) {
    downAt = point
  }
  startGesture(event.pointerType !== 'mouse')
}

function onPointerMove(event: PointerEvent) {
  if (!pointers.has(event.pointerId)) {
    return
  }
  pointers.set(event.pointerId, { x: event.clientX, y: event.clientY })
  const [a, b] = pointers.values()
  if (gesture?.kind === 'pinch' && b) {
    const distance = Math.hypot(a.x - b.x, a.y - b.y)
    zoomAround((gesture.start.scale * distance) / gesture.distance, gesture.start, gesture.from, middle(a, b))
  } else if (gesture?.kind === 'pan') {
    const { start, from } = gesture
    setView(start.scale, start.x + a.x - from.x, start.y + a.y - from.y)
  } else if (gesture?.kind === 'swipe') {
    const dx = event.clientX - downAt.x
    // Past the first or the last photo, the photo moves only a little.
    swipeOffset.value = (dx > 0 ? previous.value : next.value) ? dx : dx / 4
  }
}

// Chrome on Android turns a swipe into a scroll with a fling even under
// touch-action: none, and the first tap after it only stops the fling: the
// buttons took no click for most of a second after a swipe. A cancelled
// touchmove starts no scroll. The video's controls, which make no gesture,
// keep their touches.
function onTouchMove(event: TouchEvent) {
  if (gesture && event.cancelable) {
    event.preventDefault()
  }
}

function onPointerUp(event: PointerEvent) {
  if (!pointers.delete(event.pointerId)) {
    return
  }
  if (gesture?.kind !== 'swipe') {
    startGesture(false)
    return
  }
  gesture = null
  const dx = event.clientX - downAt.x
  const dy = event.clientY - downAt.y
  const target = dx > 0 ? previous.value : next.value
  if (event.type !== 'pointerup' || Math.abs(dx) < SWIPE_DISTANCE || Math.abs(dx) < Math.abs(dy) || !target) {
    slideTo(0, null)
    return
  }
  slideTo(Math.sign(dx) * (stageSize.value.width + SLIDE_GAP), target)
}

function slideTo(offset: number, target: Photo | null) {
  if (swipeOffset.value === offset) {
    finishSlide(target)
    return
  }
  slideTarget = target
  sliding.value = true
  swipeOffset.value = offset
  // In case transitionend never comes, such as in a hidden tab.
  clearTimeout(slideFallback)
  slideFallback = window.setTimeout(() => finishSlide(slideTarget), 500)
}

function onSlideEnd(event: TransitionEvent) {
  if (sliding.value && event.target === event.currentTarget && event.propertyName === 'transform') {
    finishSlide(slideTarget)
  }
}

function finishSlide(target: Photo | null) {
  clearTimeout(slideFallback)
  slideTarget = null
  if (target) {
    // The row jumps back to the middle in the same update that makes the
    // neighbour the viewer's photo, see the watch on the photo below.
    emit('navigate', target)
  } else {
    sliding.value = false
    swipeOffset.value = 0
  }
}

watch(
  () => shown.value.id,
  () => {
    clearTimeout(slideFallback)
    slideTarget = null
    sliding.value = false
    swipeOffset.value = 0
  },
)

onBeforeUnmount(() => clearTimeout(slideFallback))

// A click zooms to the photo's own resolution at the clicked point, or back.
// Dragging the photo also ends in a click, which must not zoom.
function onClick(event: MouseEvent) {
  if (!zoomable.value || Math.hypot(event.clientX - downAt.x, event.clientY - downAt.y) > 5) {
    return
  }
  if (zoomed.value) {
    resetView(true)
  } else if (event.target === image.value) {
    const point = { x: event.clientX, y: event.clientY }
    zoomAround(fit.value!.maxScale, view.value, point, point, true)
  }
}

// Full screen takes the whole page, not the viewer alone: menus and dialogs
// are drawn outside the viewer and would not show over it. Safari on iPhone
// has no full screen for pages, so there is no button there.
const canFullscreen = document.fullscreenEnabled
// The ref draws the button. What a key or the closing does is asked of the
// browser, as its event comes a frame after the change.
const fullscreen = ref(false)

function isFullscreen() {
  return document.fullscreenElement === document.documentElement
}

function onFullscreenChange() {
  fullscreen.value = isFullscreen()
}

// A browser may refuse, such as in a frame; the viewer then stays as it was.
function toggleFullscreen() {
  const done = isFullscreen() ? document.exitFullscreen() : document.documentElement.requestFullscreen()
  done.catch(() => {})
}

onMounted(() => {
  onFullscreenChange()
  document.addEventListener('fullscreenchange', onFullscreenChange)
})
onBeforeUnmount(() => {
  document.removeEventListener('fullscreenchange', onFullscreenChange)
  if (isFullscreen()) {
    toggleFullscreen()
  }
})

function onKey(event: KeyboardEvent) {
  if (props.paused || descriptionOpen.value || moreOpen.value || downloadOpen.value) {
    return
  }
  if (event.key === 'Escape' && !wide.value && sheetOpen.value) {
    sheetOpen.value = false
  } else if (event.key === 'Escape' && zoomed.value) {
    resetView(true)
  } else if (event.key === 'Escape' && isFullscreen()) {
    // Most browsers leave full screen themselves and keep the key.
    toggleFullscreen()
  } else if (event.key === 'Escape') {
    emit('close')
  } else if (event.code === 'KeyF' && canFullscreen && !event.ctrlKey && !event.metaKey && !event.altKey && !event.repeat) {
    toggleFullscreen()
  } else if (videoElement.value && document.activeElement === videoElement.value) {
    // The arrows of a focused video seek it.
  } else if (event.key === 'ArrowLeft' && previous.value) {
    emit('navigate', previous.value)
  } else if (event.key === 'ArrowRight' && next.value) {
    emit('navigate', next.value)
  }
}

onMounted(() => {
  measure()
  sizes.observe(stage.value!)
  sizes.observe(foot.value!)
  window.addEventListener('keydown', onKey)
  window.addEventListener('pointermove', onPointerMove)
  window.addEventListener('pointerup', onPointerUp)
  window.addEventListener('pointercancel', onPointerUp)
})
onBeforeUnmount(() => {
  window.removeEventListener('keydown', onKey)
  sizes.disconnect()
  window.removeEventListener('pointermove', onPointerMove)
  window.removeEventListener('pointerup', onPointerUp)
  window.removeEventListener('pointercancel', onPointerUp)
})
</script>

<template>
  <v-theme-provider :theme="dark">
    <div class="viewer" :class="{ phone: xs }" data-testid="viewer" role="dialog" aria-modal="true" :aria-label="shown.name">
      <div class="main">
      <div
        ref="stage"
        class="stage"
        :class="{ zoomable, zoomed }"
        @pointerdown="onPointerDown"
        @touchmove="onTouchMove"
        @click="onClick"
        @wheel.prevent="onWheel"
      >
        <div
          class="track"
          :class="{ sliding }"
          :style="swipeOffset ? { transform: `translateX(${swipeOffset}px)` } : undefined"
          @transitionend="onSlideEnd"
        >
          <div v-if="previous" :key="previous.id" class="slide neighbour" :style="{ left: `calc(-100% - ${SLIDE_GAP}px)` }">
            <img :src="previewUrl(previous.id, 'viewer', previous.previewVersion)" alt="" class="image" draggable="false" />
          </div>
          <div v-if="video" class="slide" :style="{ paddingBottom: `${videoReserve}px` }">
            <template v-if="!unplayable">
              <video
                ref="videoElement"
                :key="shown.id"
                :src="videoSource"
                :poster="previewUrl(shown.id, 'viewer', shown.previewVersion)"
                :style="fit ? { width: `${fit.width}px`, height: `${fit.height}px` } : undefined"
                class="image"
                data-testid="viewer-video"
                controls
                playsinline
                preload="none"
                @error="onVideoUnplayable"
                @loadedmetadata="onVideoMetadata"
                @play="onVideoPlay"
              />
              <div v-if="waitingForCopy" class="unplayable" data-testid="video-hdr-copy-coming">
                <v-progress-circular indeterminate size="16" width="2" class="mr-2" />{{ t('viewer.videoHdrCopyComing') }}
                <div>
                  <v-btn variant="text" class="mt-2" data-testid="video-play-original" :text="t('viewer.playOriginal')" @click="stopWaitingForCopy" />
                </div>
              </div>
            </template>
            <template v-else>
              <img
                :src="previewUrl(shown.id, 'viewer', shown.previewVersion)"
                :alt="shown.name"
                :style="fit ? { width: `${fit.width}px`, height: `${fit.height}px` } : undefined"
                class="image"
                draggable="false"
              />
              <div v-if="!ownItem && !sharedReady" class="unplayable" data-testid="video-preparing">
                <template v-if="cleanVideo === 'failed' || cleanVideo === 'no_space'">
                  <div>{{ t('viewer.videoUnavailable') }}</div>
                </template>
                <template v-else>
                  <div><v-progress-circular indeterminate size="16" width="2" class="mr-2" />{{ t('viewer.videoPreparing') }}</div>
                  <div class="details">{{ t('viewer.videoPreparingText') }}</div>
                </template>
              </div>
              <div v-else class="unplayable" data-testid="video-unplayable">
                <div>{{ t('viewer.videoUnsupported') }}</div>
                <div v-if="copyComing" class="details" data-testid="video-copy-coming">
                  <v-progress-circular indeterminate size="16" width="2" class="mr-2" />{{ t('viewer.videoCopyComing') }}
                </div>
                <div v-else class="details">{{ t('viewer.videoUnsupportedText') }}</div>
                <v-btn :href="downloads[0].href" prepend-icon="fa-download" variant="flat" class="mt-3" :text="downloads[0].text" />
              </div>
            </template>
          </div>
          <div v-else-if="unreadable" class="slide">
            <div class="unplayable" data-testid="raw-unreadable">
              <div>{{ t('viewer.rawUnreadable') }}</div>
              <v-btn v-if="ownItem" :href="downloads[0].href" prepend-icon="fa-download" variant="flat" class="mt-3" :text="downloads[0].text" />
            </div>
          </div>
          <div v-else class="slide">
            <video
              v-if="motionPlaying"
              :key="`motion-${shown.id}`"
              :src="motionSource"
              :style="fit ? { width: `${fit.width}px`, height: `${fit.height}px` } : undefined"
              class="image motion"
              ref="motionElement"
              data-testid="viewer-motion"
              playsinline
              @ended="motionPlaying = false"
              @error="onMotionFailed"
              @loadedmetadata="onMotionMetadata"
            />
            <img
              ref="image"
              :key="shown.id"
              :src="source"
              :alt="shown.name"
              :data-source="originalShown ? 'original' : 'preview'"
              :style="fit ? { width: `${fit.width}px`, height: `${fit.height}px`, transform } : undefined"
              :class="{ animated }"
              class="image"
              data-testid="viewer-image"
              draggable="false"
              @load="onImageLoad"
            />
          </div>
          <div v-if="next" :key="next.id" class="slide neighbour" :style="{ left: `calc(100% + ${SLIDE_GAP}px)` }">
            <img :src="previewUrl(next.id, 'viewer', next.previewVersion)" alt="" class="image" draggable="false" />
          </div>
        </div>
      </div>

        <div class="shade" />

        <div class="lead">
          <v-btn icon="fa-arrow-left" variant="text" class="round" :aria-label="t('common.close')" :title="t('common.close')" @click="emit('close')" />
          <div class="titles">
            <div class="date">{{ date }}</div>
            <div class="subtitle">{{ subtitle }}</div>
          </div>
        </div>

        <div class="side">
          <v-btn
            v-if="favorite !== null"
            :icon="favorite ? 'fa-heart' : 'fa-regular-heart'"
            variant="text"
            class="round heart"
            :class="{ marked: favorite }"
            :disabled="favorite === undefined"
            data-testid="viewer-favorite-button"
            :aria-pressed="favorite === true"
            :aria-label="favorite ? t('viewer.removeFavorite') : t('viewer.addFavorite')"
            :title="favorite ? t('viewer.removeFavorite') : t('viewer.addFavorite')"
            @click="toggleFavorite"
          />
        </div>

        <component :is="xs ? 'nav' : 'div'" class="actions" :aria-label="xs ? t('viewer.actions') : undefined">
          <v-btn
            v-if="canManage && !auth.user?.demo"
            variant="text"
            :class="xs ? 'tab' : 'round'"
            data-testid="viewer-share-button"
            :aria-label="t('browser.share')"
            :title="t('browser.share')"
            @click="emit('share', photo)"
          >
            <v-icon icon="fa-share-nodes" />
            <span v-if="xs">{{ t('browser.share') }}</span>
          </v-btn>
          <v-btn
            v-if="libraryFile?.missing"
            variant="text"
            :class="xs ? 'tab' : 'round'"
            disabled
            :aria-label="t('viewer.fileMissing')"
            :title="t('viewer.fileMissing')"
            data-testid="viewer-download-missing"
          >
            <v-icon icon="fa-download" />
            <span v-if="xs">{{ t('viewer.download') }}</span>
          </v-btn>
          <v-menu v-else-if="downloads.length > 1" v-model="downloadOpen">
            <template #activator="{ props: menu }">
              <v-btn v-bind="menu" variant="text" :class="xs ? 'tab' : 'round'" data-testid="viewer-download" :aria-label="t('viewer.download')" :title="t('viewer.download')">
                <v-icon icon="fa-download" />
                <span v-if="xs">{{ t('viewer.download') }}</span>
              </v-btn>
            </template>
            <v-list density="compact">
              <v-list-item v-for="item in downloads" :key="item.key" :href="item.href" :title="item.text" :data-testid="`viewer-download-${item.key}`" />
            </v-list>
          </v-menu>
          <v-btn
            v-else
            :href="downloads[0].href"
            variant="text"
            :class="xs ? 'tab' : 'round'"
            data-testid="viewer-download"
            :aria-label="downloads[0].text"
            :title="downloads[0].text"
          >
            <v-icon icon="fa-download" />
            <span v-if="xs">{{ t('viewer.download') }}</span>
          </v-btn>
          <v-btn
            v-if="canManage"
            variant="text"
            :class="xs ? 'tab trash' : 'round'"
            :aria-label="t('browser.moveToTrash')"
            :title="t('browser.moveToTrash')"
            @click="emit('trash', photo)"
          >
            <v-icon icon="fa-trash-can" />
            <span v-if="xs">{{ t('browser.moveToTrash') }}</span>
          </v-btn>
          <div v-if="!xs" class="divider" />
          <v-btn
            variant="text"
            :class="[xs ? 'tab' : 'round', { on: infoOpen }]"
            data-testid="viewer-info"
            :aria-pressed="infoOpen"
            :aria-label="t('viewer.info')"
            :title="t('viewer.info')"
            @click="setInfoOpen(!infoOpen)"
          >
            <v-icon icon="fa-circle-info" />
            <span v-if="xs">{{ t('viewer.info') }}</span>
          </v-btn>
        </component>

        <div class="more">
          <v-menu v-if="menuGroups.length || canFullscreen" v-model="moreOpen">
            <template #activator="{ props: menu }">
              <v-btn v-bind="menu" icon="fa-ellipsis-vertical" variant="text" class="round" data-testid="viewer-more" :aria-label="t('viewer.moreActions')" :title="t('viewer.moreActions')" />
            </template>
            <v-list density="compact" min-width="260">
              <template v-for="(group, i) in menuGroups" :key="group.key">
                <v-divider v-if="i > 0" class="separator" />
                <v-list-subheader>{{ group.title }}</v-list-subheader>
                <v-list-item
                  v-for="action in group.actions"
                  :key="action.key"
                  :title="action.text"
                  :prepend-icon="action.icon"
                  :data-testid="`viewer-${action.key}-button`"
                  @click="action.click"
                />
              </template>
              <template v-if="canFullscreen">
                <v-divider v-if="menuGroups.length" class="separator" />
                <v-list-item
                  :title="fullscreen ? t('viewer.exitFullscreen') : t('viewer.fullscreen')"
                  :prepend-icon="fullscreen ? 'fa-compress' : 'fa-expand'"
                  data-testid="viewer-fullscreen"
                  @click="toggleFullscreen"
                />
              </template>
            </v-list>
          </v-menu>
        </div>

        <div ref="foot" class="foot">
          <div v-if="libraryFile?.missing" class="notice" role="status" data-testid="file-missing">{{ t('viewer.fileMissing') }}</div>
          <div v-else-if="motionFailed" class="notice" role="status">
            {{ t(copyComing ? 'viewer.motionCopyComing' : 'viewer.motionUnsupported') }}
          </div>
          <div v-if="settings.length" class="settings" data-testid="viewer-settings" :aria-label="t('viewer.shooting')" role="group">
            <span v-for="(part, i) in settings" :key="i">{{ part }}</span>
          </div>
          <div class="dock">
            <v-btn
              v-if="shown.hasMotion && !video"
              variant="text"
              class="pill"
              data-testid="viewer-motion-button"
              :prepend-icon="motionPlaying ? 'fa-stop' : 'fa-regular-circle-dot'"
              :text="motionPlaying ? t('viewer.stopMotion') : t('viewer.playMotion')"
              @click="toggleMotion"
            />
            <div v-if="versions.length" class="versions" role="group" :aria-label="t('viewer.versions')">
              <button
                v-for="version in versions"
                :key="version.key"
                type="button"
                :data-testid="`viewer-${version.key}-button`"
                :aria-pressed="selectedVersion === version.value"
                @click="selectedVersion = version.value"
              >
                {{ version.text }}
              </button>
            </div>
          </div>
        </div>

        <v-btn v-if="previous" class="nav left round" icon="fa-angle-left" variant="text" :aria-label="t('viewer.previous')" @click="emit('navigate', previous)" />
        <v-btn v-if="next" class="nav right round" icon="fa-angle-right" variant="text" :aria-label="t('viewer.next')" @click="emit('navigate', next)" />
      </div>

      <ViewerInfo
        v-if="infoOpen"
        :class="wide ? 'beside' : 'sheet'"
        :photo="shown"
        :description="description"
        :can-edit-description="canEditDescription"
        :can-tag="canTag"
        :tags="tags"
        :can-add-to-album="canAddToAlbum"
        :albums="albums"
        :place="location"
        :hidden="hidden"
        :owner="owner"
        :folder="libraryFile?.path ?? null"
        @close="setInfoOpen(false)"
        @edit-description="editDescription"
        @edit-tags="emit('tags', photo)"
        @add-to-album="emit('album', photo)"
        @open-album="emit('close')"
        @leave-album="emit('leaveAlbum', photo, $event, loadAlbums)"
      />
    </div>
  </v-theme-provider>
  <!-- Outside the dark theme of the viewer, as the other dialogs over it are. -->
  <AppDialog
    v-model="descriptionOpen"
    :title="t('viewer.editDescription')"
    :action="t('common.save')"
    :error="descriptionError"
    :loading="descriptionSaving"
    :disabled="descriptionDraft.trim().length > MAX_DESCRIPTION"
    :form="false"
    :max-width="560"
    @submit="saveDescription"
  >
    <AppFormGroup v-slot="field" :label="t('viewer.description')">
      <v-textarea
        v-bind="field"
        v-model="descriptionDraft"
        data-testid="description-field"
        rows="4"
        auto-grow
        autofocus
        :counter="MAX_DESCRIPTION"
      />
    </AppFormGroup>
  </AppDialog>
</template>

<style scoped>
.viewer {
  position: fixed;
  inset: 0;
  z-index: 1200;
  display: flex;
  background: #000;
  color: #fff;
}

/* The photo fills it, under the controls: a row of them on top and one at the
   bottom. A phone has one more row, for the main actions, under the photo. */
.main {
  position: relative;
  flex: 1;
  min-width: 0;
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto auto auto;
  grid-template-rows: auto minmax(0, 1fr) auto auto;
}

.stage {
  position: relative;
  grid-area: 1 / 1 / -1 / -1;
  min-height: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  overflow: hidden;
  /* Swipes and pinches are the viewer's, not the browser's. */
  touch-action: none;
}

/* The photo and its neighbours in a row, moved by a swipe. The row follows
   the finger directly and animates only when it slides on release. */
.track {
  position: absolute;
  inset: 0;
}

.track.sliding {
  transition: transform 0.25s ease-out;
}

.slide {
  position: absolute;
  top: 0;
  left: 0;
  box-sizing: border-box;
  width: 100%;
  height: 100%;
  display: flex;
  align-items: center;
  justify-content: center;
}

.neighbour {
  pointer-events: none;
}

.neighbour .image {
  width: 100%;
  height: 100%;
}

/* The motion lies over the photo, at its size, and leaves gestures to it. */
.image.motion {
  position: absolute;
  pointer-events: none;
}

.unplayable {
  position: absolute;
  padding: 16px 24px;
  border-radius: 8px;
  background: rgba(0, 0, 0, 0.7);
  text-align: center;
}

.image.animated {
  transition: transform 0.25s ease-out;
}

.stage.zoomable {
  cursor: zoom-in;
}

.stage.zoomed {
  cursor: grab;
}

.stage.zoomed:active {
  cursor: grabbing;
}

/* Until the size is known, the image fits the screen the plain way. */
.image {
  flex: none;
  max-width: 100%;
  max-height: 100%;
  object-fit: contain;
  user-select: none;
}

.shade {
  position: relative;
  grid-area: 1 / 1 / 2 / -1;
  height: 96px;
  background: linear-gradient(rgba(0, 0, 0, 0.7), transparent);
  pointer-events: none;
}

.lead,
.side,
.actions,
.more {
  position: relative;
  display: flex;
  align-items: center;
  align-self: start;
  gap: 8px;
  padding-top: 16px;
}

.lead {
  grid-area: 1 / 1;
  min-width: 0;
  gap: 14px;
  padding-left: 16px;
}

.side {
  grid-area: 1 / 2;
}

.actions {
  grid-area: 1 / 3;
  padding-left: 8px;
}

.more {
  grid-area: 1 / 4;
  padding: 16px 16px 0 8px;
}

.separator {
  opacity: 0.2;
}

.titles {
  min-width: 0;
  text-shadow: 0 1px 4px rgba(0, 0, 0, 0.8);
}

.date,
.subtitle {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.date {
  font-family: var(--pf-t--global--font--family--heading);
  font-size: 1.125rem;
  font-weight: 600;
}

.subtitle {
  font-size: 0.8125rem;
  opacity: 0.8;
}

/* Controls over the photo stay readable on any of its colors. */
.round,
.pill,
.settings,
.versions {
  background: rgba(30, 30, 30, 0.72);
  backdrop-filter: blur(16px);
}

.round.v-btn {
  width: 44px;
  min-width: 44px;
  height: 44px;
  padding: 0;
  border-radius: 50%;
}

.round.on {
  background: #e879f9;
  color: #1f1f1f;
}

/* The heart keeps its look while the photo's mark is still unknown. */
.heart.v-btn--disabled {
  opacity: 1;
}

.heart.v-btn--disabled :deep(.v-btn__overlay) {
  opacity: 0;
}

.marked {
  color: #e879f9;
}

.divider {
  width: 1px;
  height: 24px;
  background: rgba(255, 255, 255, 0.25);
}

/* What lies over the bottom of the photo leaves it the gestures between the
   controls. */
.foot {
  position: relative;
  grid-area: 3 / 1 / 4 / -1;
  display: flex;
  flex-wrap: wrap;
  align-items: flex-end;
  gap: 12px;
  padding: 0 16px 16px;
  pointer-events: none;
}

.foot > * {
  pointer-events: auto;
}

.foot > .notice {
  flex-basis: 100%;
  width: fit-content;
  text-align: center;
}

.notice {
  padding: 8px 16px;
  border-radius: 999px;
  background: rgba(0, 0, 0, 0.75);
}

.settings {
  display: flex;
  flex-wrap: wrap;
  column-gap: 14px;
  padding: 5px 14px;
  border-radius: 16px;
  font-size: 0.8125rem;
  font-weight: 600;
  white-space: nowrap;
}

.foot > .dock {
  display: flex;
  flex-wrap: wrap;
  justify-content: flex-end;
  gap: 12px;
  margin-left: auto;
  pointer-events: none;
}

.dock > * {
  pointer-events: auto;
}

.versions {
  display: flex;
  gap: 2px;
  padding: 4px;
  border-radius: 999px;
}

.versions button {
  height: 32px;
  padding: 0 14px;
  border: 0;
  border-radius: 999px;
  font: inherit;
  color: inherit;
  background: none;
  cursor: pointer;
}

.versions button[aria-pressed='true'] {
  background: #e879f9;
  color: #1f1f1f;
  font-weight: 600;
}

.versions button:focus-visible {
  outline: 2px solid #e879f9;
  outline-offset: 2px;
}

.pill {
  height: 40px;
}

.nav {
  position: absolute;
  top: 50%;
  transform: translateY(-50%);
}

.left {
  left: 16px;
}

.right {
  right: 16px;
}

.beside {
  flex: none;
  width: 360px;
  border-left: 1px solid #383838;
}

.sheet {
  position: absolute;
  right: 0;
  bottom: 0;
  left: 0;
  max-height: 75%;
  border-radius: 20px 20px 0 0;
  box-shadow: 0 -8px 32px rgba(0, 0, 0, 0.6);
}

/* A phone: the photo ends above the bar of actions. */
.phone .stage {
  grid-row: 1 / 4;
}

.phone .lead {
  grid-column: 1 / 3;
  gap: 8px;
  padding-left: 12px;
}

.phone .side {
  grid-column: 3;
}

.phone .more {
  padding-right: 12px;
}

.phone .foot {
  padding: 0 12px 8px;
}

.phone .foot > .dock {
  justify-content: center;
  width: 100%;
}

.phone .actions {
  grid-area: 4 / 1 / 5 / -1;
  display: grid;
  grid-auto-flow: column;
  grid-auto-columns: minmax(0, 1fr);
  gap: 4px;
  padding: 8px;
  border-top: 1px solid #333;
  background: #141414;
}

.actions .tab {
  height: auto;
  min-height: 56px;
  min-width: 0;
  padding: 6px 2px;
}

.tab :deep(.v-btn__content) {
  flex-direction: column;
  gap: 4px;
  font-size: 0.75rem;
  white-space: normal;
}

/* The trash goes last, after the details. */
.actions .trash {
  order: 1;
}
</style>
