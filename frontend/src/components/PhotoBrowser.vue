<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, shallowRef, useTemplateRef, watch } from 'vue'
import { useRouter } from 'vue-router'

import { api, type AlbumRef, type Photo } from '../api/client'
import type { TimelineView } from '../stores/appearance'
import { useAuthStore } from '../stores/auth'
import { type NoticeType, useNoticesStore } from '../stores/notices'
import { usePhotosStore } from '../stores/photos'
import { useUsersStore } from '../stores/users'
import { apiError } from '../i18n/apiErrors'
import AddToAlbumDialog from './AddToAlbumDialog.vue'
import PurgeDialog from './PurgeDialog.vue'
import EmptyState from './EmptyState.vue'
import PhotoCompare from './PhotoCompare.vue'
import PhotoGrid from './PhotoGrid.vue'
import PhotoViewer from './PhotoViewer.vue'
import ShareDialog from './ShareDialog.vue'
import TagDialog from './TagDialog.vue'
import { t } from '../i18n'

// The grid, the viewer and the bulk actions shared by all lists of photos. A
// library list edits the user's photos, and the trash restores or purges them.
// An administrator's list shares or trashes the photos of any user. Photos
// shared with the user are read-only, also where a library list shows them
// next to the user's own.
// Extra actions on the selection, such as an album's, come before the
// browser's own; each runs on the selected ids and reports done when it ends.
export interface ExtraAction {
  key: string
  icon: string
  text: string
  action: () => Promise<void>
  // Left out by an action that only opens a dialog, which reports for itself.
  done?: string
}

const props = defineProps<{
  mode: 'library' | 'trash' | 'admin' | 'shared'
  extraActions?: (ids: number[]) => ExtraAction[]
  // Lets other users' photos be selected too, for the extra actions only.
  selectsOthers?: boolean
  // For an album's owner: choosing another user's photo, which cannot be
  // selected, as the cover.
  setCover?: (photoId: number) => Promise<void>
  // For a list of short sections, such as memories: on a phone one fills the width.
  fillShortSections?: boolean
  // Rows of details instead of the grid of photos.
  view?: TimelineView
}>()
const emit = defineEmits<{ tagged: []; albumChanged: [] }>()

const router = useRouter()
const auth = useAuthStore()
const photos = usePhotosStore()
const notices = useNoticesStore()
const users = useUsersStore()

const opened = shallowRef<Photo | null>(null)
const selected = shallowRef<ReadonlySet<number>>(new Set())
const anchor = ref<number | null>(null)
const busy = ref(false)

const tagDialog = ref(false)
const albumDialog = ref(false)
const purgeDialog = ref(false)
const shareDialog = ref(false)
const viewerTargets = ref<number[]>([])
const compareDialog = ref(false)
const compared = ref<Photo[]>([])

const selectedIds = computed(() => [...selected.value])
// The tag, share and album dialogs serve both the selection and the photo in the viewer.
const tagTargets = computed(() => (viewerTargets.value.length > 0 ? viewerTargets.value : selectedIds.value))
const dialogOpen = computed(() => tagDialog.value || albumDialog.value || purgeDialog.value || shareDialog.value)
const canManage = computed(() => props.mode === 'library' || props.mode === 'admin')

// Whether the user can select a photo and act on it. Only an administrator's
// list manages other users' photos.
function selectable(photo: Photo) {
  if (props.mode === 'library') {
    return photo.ownerId === auth.user?.id
  }
  return props.mode !== 'shared'
}

// Whether a photo can be picked for the selection, which may take more than the
// user can act on in the viewer.
function pickable(photo: Photo) {
  return selectable(photo) || props.selectsOthers === true
}

const viewerCanTag = computed(() => props.mode === 'library' && opened.value !== null && selectable(opened.value))
const viewerCanManage = computed(() => canManage.value && opened.value !== null && selectable(opened.value))

// The viewer steps through the loaded photos around the open one, and the
// months next to it load as it gets there.
const viewerPhotos = computed(() => (opened.value ? photos.around(opened.value) : []))

watch(opened, (photo) => {
  if (photo) {
    photos.loadAround(photo)
  }
})

onMounted(() => {
  photos.connect()
  void users.load()
})

// The photos of the selection that the comparison window can show: two or three, no videos.
function openCompare() {
  const list = photos.photos.filter((p) => selected.value.has(p.id))
  if (list.length < 2 || list.length > 3 || list.some((p) => p.mime.startsWith('video/'))) {
    say(t('compare.needPhotos'), 'error')
    return
  }
  compared.value = list
  compareDialog.value = true
}

function clearSelection() {
  selected.value = new Set()
  anchor.value = null
}

// With range, selects everything between the last toggled photo and this one.
function toggle(photo: Photo, range: boolean) {
  const next = new Set(selected.value)
  const list = photos.photos
  const from = anchor.value === null ? -1 : list.findIndex((p) => p.id === anchor.value)
  if (range && from >= 0) {
    const to = list.findIndex((p) => p.id === photo.id)
    for (const p of list.slice(Math.min(from, to), Math.max(from, to) + 1)) {
      if (pickable(p)) {
        next.add(p.id)
      }
    }
  } else if (next.has(photo.id)) {
    next.delete(photo.id)
  } else {
    next.add(photo.id)
  }
  anchor.value = photo.id
  selected.value = next
}

function say(message: string, type: NoticeType = 'success') {
  notices.notify(message, type)
}

// Runs an action on the selection and reports what happened.
async function run(action: () => Promise<void>, done: string) {
  busy.value = true
  try {
    await action()
    clearSelection()
    say(done)
  } catch (failure) {
    say(apiError((failure as Error).message), 'error')
  } finally {
    busy.value = false
  }
}

function trashSelected() {
  const ids = selectedIds.value
  void run(() => photos.trash(ids), t('browser.trashed', ids.length))
}

function restoreSelected() {
  const ids = selectedIds.value
  void run(() => photos.restore(ids), t('browser.restored', ids.length))
}

function favoriteSelected(value: boolean) {
  const ids = selectedIds.value
  void run(() => photos.favorite(ids, value), t(value ? 'browser.favorited' : 'browser.unfavorited', ids.length))
}

function archiveSelected(value: boolean) {
  const ids = selectedIds.value
  void run(async () => void (await photos.archive(ids, value)), t(value ? 'browser.archived' : 'browser.unarchived', ids.length))
}

// Archiving the open photo where it leaves the list moves the viewer to a
// neighbour, as trashing does. done tells the viewer the new state when the
// photo stays.
async function archiveOpened(photo: Photo, value: boolean, done: (ok: boolean) => void) {
  const ready = viewerPhotos.value.filter((p) => p.status === 'ready')
  const index = ready.findIndex((p) => p.id === photo.id)
  const neighbour = ready[index + 1] ?? ready[index - 1] ?? null
  try {
    const left = await photos.archive([photo.id], value)
    if (left) {
      opened.value = neighbour
    }
    done(true)
    say(t(value ? 'browser.archived' : 'browser.unarchived', 1))
  } catch (failure) {
    done(false)
    say(apiError((failure as Error).message), 'error')
  }
}

function onPurged(deleted: number) {
  clearSelection()
  if (deleted > 0) {
    say(t('browser.deleted', deleted))
  }
}

function openSelectionTags() {
  viewerTargets.value = []
  tagDialog.value = true
}

function openViewerTags(photo: Photo) {
  viewerTargets.value = [photo.id]
  tagDialog.value = true
}

function onTagged() {
  if (viewerTargets.value.length === 0) {
    clearSelection()
  }
  say(t('browser.tagsSaved'))
  emit('tagged')
}

function openSelectionSharing() {
  viewerTargets.value = []
  shareDialog.value = true
}

function openViewerSharing(photo: Photo) {
  viewerTargets.value = [photo.id]
  shareDialog.value = true
}

function onShared() {
  if (viewerTargets.value.length === 0) {
    clearSelection()
  }
  say(t('browser.sharingSaved'))
}

function openSelectionAlbums() {
  viewerTargets.value = []
  albumDialog.value = true
}

function openViewerAlbums(photo: Photo) {
  viewerTargets.value = [photo.id]
  albumDialog.value = true
}

function onAddedToAlbum(album: string, id: number) {
  // Back in the album on the page, so it stays in the grid.
  if (left.value?.album === id && left.value.photos.delete(viewerTargets.value[0]!)) {
    emit('albumChanged')
  }
  const n = tagTargets.value.length
  if (viewerTargets.value.length === 0) {
    clearSelection()
  }
  say(t('browser.addedToAlbum', { album }, n))
}

// Stays in the viewer on a neighbouring photo, if there is one.
async function trashOpened(photo: Photo) {
  const ready = viewerPhotos.value.filter((p) => p.status === 'ready')
  const index = ready.findIndex((p) => p.id === photo.id)
  const neighbour = ready[index + 1] ?? ready[index - 1] ?? null
  try {
    await photos.trash([photo.id])
    opened.value = neighbour
    say(t('browser.trashed', 1))
  } catch (failure) {
    say(apiError((failure as Error).message), 'error')
  }
}

// The photos taken out of the album on the page while the viewer is open. They stay in the list, so
// that the viewer keeps the photo and its place among the others, and leave the grid as it closes.
const left = shallowRef<{ album: number; photos: Set<number> } | null>(null)

watch(opened, (photo) => {
  if (photo === null && left.value) {
    if (photos.query.album === left.value.album) {
      photos.remove(left.value.photos)
    }
    left.value = null
  }
})

// done tells the viewer to read the albums again.
async function leaveAlbum(photo: Photo, album: AlbumRef, done: () => void) {
  const { error } = await api.POST('/albums/{id}/photos/remove', { params: { path: { id: album.id } }, body: { ids: [photo.id] } })
  if (error) {
    say(apiError(error), 'error')
    return
  }
  say(t('album.removed', 1))
  if (photos.query.album === album.id) {
    if (opened.value === null) {
      // The viewer closed before the answer came.
      photos.remove([photo.id])
    } else {
      left.value ??= { album: album.id, photos: new Set() }
      left.value.photos.add(photo.id)
    }
    emit('albumChanged')
  }
  done()
}

const viewerCanSetCover = computed(() => props.setCover !== undefined && opened.value !== null && !selectable(opened.value))

async function coverOpened(photo: Photo) {
  try {
    await props.setCover!(photo.id)
    say(t('album.coverChanged'))
  } catch (failure) {
    say(apiError((failure as Error).message), 'error')
  }
}

function findSimilar(photo: Photo) {
  opened.value = null
  void router.push({ path: '/search', query: { similar: String(photo.id) } })
}

interface SelectionAction {
  key: string
  icon: string
  text: string
  click: () => void
  danger?: boolean
  // Shows progress on the button while the action runs; the others are disabled.
  spins?: boolean
}

// The actions on the selection: buttons in the bar, or, on a phone, where they
// do not fit beside the count, items of a menu.
const selectionActions = computed<SelectionAction[]>(() => {
  const ids = selectedIds.value
  const list: SelectionAction[] = (props.extraActions?.(ids) ?? []).map((extra) => ({
    key: extra.key,
    icon: extra.icon,
    text: extra.text,
    click: () => void (extra.done === undefined ? extra.action() : run(extra.action, extra.done)),
  }))
  // With another user's photo selected, only the page's own actions apply.
  if (props.selectsOthers && photos.photos.some((p) => selected.value.has(p.id) && !selectable(p))) {
    return list
  }
  // Reading only, so every page has it, and only while two or three photos are selected.
  if (selected.value.size === 2 || selected.value.size === 3) {
    list.push({ key: 'compare', icon: 'fa-code-compare', text: t('compare.action'), click: openCompare })
  }
  if (canManage.value) {
    if (props.mode === 'library') {
      list.push(
        { key: 'album', icon: 'fa-book-open', text: t('browser.addToAlbum'), click: openSelectionAlbums },
        { key: 'tags', icon: 'fa-tag', text: t('browser.tags'), click: openSelectionTags },
      )
      // On the Favorites page every photo is one already.
      if (!photos.query.favorites) {
        list.push({ key: 'favorite', icon: 'fa-heart', text: t('browser.addToFavorites'), click: () => favoriteSelected(true), spins: true })
      }
      list.push({
        key: 'unfavorite',
        icon: 'fa-regular-heart',
        text: t('browser.removeFromFavorites'),
        click: () => favoriteSelected(false),
        spins: true,
      })
      // The Archive page takes photos out; other pages put them in.
      list.push(
        photos.query.archived
          ? { key: 'unarchive', icon: 'fa-box-open', text: t('browser.unarchive'), click: () => archiveSelected(false), spins: true }
          : { key: 'archive', icon: 'fa-box-archive', text: t('browser.archive'), click: () => archiveSelected(true), spins: true },
      )
    }
    if (!auth.user?.demo) {
      list.push({ key: 'share', icon: 'fa-share-nodes', text: t('browser.share'), click: openSelectionSharing })
    }
    list.push(
      { key: 'trash', icon: 'fa-trash-can', text: t('browser.moveToTrash'), click: trashSelected, spins: true },
    )
  } else {
    list.push(
      { key: 'restore', icon: 'fa-trash-can-arrow-up', text: t('browser.restore'), click: restoreSelected, spins: true },
      { key: 'delete', icon: 'fa-trash-can', text: t('common.delete'), click: () => (purgeDialog.value = true), danger: true },
    )
  }
  return list
})

// The actions fold into a menu when their buttons do not fit: how much room they
// take depends on the page and the language, so it is measured.
const selectionBar = useTemplateRef<{ $el: HTMLElement }>('selectionBar')
const folded = ref(false)

async function fit() {
  folded.value = false
  await nextTick()
  const content = selectionBar.value?.$el.querySelector('.v-toolbar__content')
  folded.value = !!content && content.scrollWidth > content.clientWidth
}

const resized = new ResizeObserver(fit)
watch(selectionBar, (bar) => {
  resized.disconnect()
  if (bar) {
    resized.observe(bar.$el)
  }
})
watch(() => [selected.value.size, ...selectionActions.value.map((action) => action.text)], fit, { flush: 'post' })
onBeforeUnmount(() => resized.disconnect())

defineExpose({ clearSelection, say })
</script>

<template>
  <div class="browser">
    <!-- The selection bar lies over the page's toolbar, or over its header where
         there is no toolbar, and takes its height, so that the photos stay
         where they are. -->
    <div v-if="$slots.toolbar" class="above">
      <slot name="header" />
    </div>
    <div class="bar">
      <div :class="{ covered: selected.size > 0 }">
        <slot v-if="$slots.toolbar" name="toolbar" />
        <slot v-else name="header" />
      </div>
      <v-toolbar
        v-if="selected.size > 0"
        density="compact"
        color="surface-variant"
        ref="selectionBar"
        class="selection-bar"
        :class="{ over: $slots.toolbar || $slots.header }"
      >
        <v-btn icon="fa-xmark" :aria-label="t('browser.clearSelection')" @click="clearSelection" />
        <v-toolbar-title>{{ t('selection.count', { n: selected.size }) }}</v-toolbar-title>
        <v-menu v-if="folded">
          <template #activator="{ props: menu }">
            <v-btn v-bind="menu" icon="fa-ellipsis-vertical" :loading="busy" :aria-label="t('browser.selectionActions')" />
          </template>
          <v-list density="compact">
            <v-list-item
              v-for="action in selectionActions"
              :key="action.key"
              :title="action.text"
              :prepend-icon="action.icon"
              :base-color="action.danger ? 'error' : undefined"
              :disabled="busy"
              @click="action.click"
            />
          </v-list>
        </v-menu>
        <template v-else>
          <v-btn
            v-for="action in selectionActions"
            :key="action.key"
            :prepend-icon="action.icon"
            :text="action.text"
            :color="action.danger ? 'error' : undefined"
            :loading="action.spins && busy"
            :disabled="busy && !action.spins"
            @click="action.click"
          />
        </template>
      </v-toolbar>
    </div>
    <!-- Off while photos are selected: a changed filter could take selected
         photos out of the list, and the actions would still reach them. -->
    <div :inert="selected.size > 0" :class="{ off: selected.size > 0 }">
      <slot name="below-toolbar" />
    </div>

    <div class="content">
      <EmptyState
        v-if="photos.failedToOpen"
        icon="fa-circle-exclamation"
        :title="t('browser.loadFailed')"
        :text="t('browser.loadFailedText')"
        danger
      >
        <template #actions>
          <v-btn :text="t('common.retry')" color="primary" @click="photos.reload()" />
        </template>
      </EmptyState>
      <slot v-else-if="photos.empty" name="empty" />
      <PhotoGrid
        v-else
        :sections="photos.sections"
        :fill-short-sections="fillShortSections"
        :by-month="photos.byMonth"
        :titled="photos.titled"
        :selected="selected"
        :selectable="pickable"
        :view="view"
        :mark-shared="props.mode === 'library'"
        @open="opened = $event"
        @toggle="toggle"
        @want="photos.want"
        @retry="photos.retry"
      />
    </div>

    <PhotoViewer
      v-if="opened"
      :photos="viewerPhotos"
      :photo="opened"
      :can-tag="viewerCanTag"
      :can-add-to-album="viewerCanTag"
      :can-manage="viewerCanManage"
      :can-find-similar="props.mode !== 'trash'"
      :can-archive="props.mode !== 'trash' && props.mode !== 'admin'"
      :paused="dialogOpen"
      :can-set-cover="viewerCanSetCover"
      @cover="coverOpened"
      @close="opened = null"
      @navigate="opened = $event"
      @changed="opened = $event"
      @trash="trashOpened"
      @archive="archiveOpened"
      @tags="openViewerTags"
      @album="openViewerAlbums"
      @leave-album="leaveAlbum"
      @share="openViewerSharing"
      @similar="findSimilar"
    />

    <PhotoCompare v-model="compareDialog" :photos="compared" />
    <TagDialog v-model="tagDialog" :photo-ids="tagTargets" @done="onTagged" />
    <ShareDialog v-model="shareDialog" :photo-ids="tagTargets" @done="onShared" />
    <AddToAlbumDialog v-model="albumDialog" :photo-ids="tagTargets" @done="onAddedToAlbum" />
    <PurgeDialog
      v-model="purgeDialog"
      :ids="selectedIds"
      :title="t('browser.purgeTitle')"
      :text="t('browser.purgeText', selected.size)"
      :action="t('common.delete')"
      @done="onPurged"
    />
  </div>
</template>

<style scoped>
.browser {
  position: relative;
  display: flex;
  flex-direction: column;
  height: 100%;
}

.bar {
  position: relative;
}

/* Hidden rather than removed: it keeps the height, and nothing in it takes focus. */
.covered {
  visibility: hidden;
}

.off {
  opacity: 0.4;
}

/* The count keeps its width, so that too many buttons overflow the bar. */
.selection-bar :deep(.v-toolbar-title) {
  flex: 1 0 auto;
}

.selection-bar.over {
  position: absolute;
  inset: 0;
}

/* Vuetify sets the content's height inline. */
.selection-bar.over :deep(.v-toolbar__content) {
  height: 100% !important;
}

/* The close icon lines up with the photos below (24px, 16px on a phone; the
   icon sits 16px inside its button), and the last action ends where they end. */
.selection-bar :deep(.v-toolbar__content) {
  padding-inline: 8px 24px;
}

.selection-bar :deep(.v-toolbar__content > .v-btn:first-child) {
  margin-inline-start: 0;
}

.selection-bar :deep(.v-toolbar__content > .v-btn:last-child) {
  margin-inline-end: 0;
}

@media (max-width: 599.98px) {
  .selection-bar :deep(.v-toolbar__content) {
    padding-inline: 0 16px;
  }
}

.content {
  display: flex;
  flex-direction: column;
  flex: 1;
  min-height: 0;
}
</style>
