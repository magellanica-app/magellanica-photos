<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, shallowRef, useTemplateRef, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'

import { api, type Album } from '../api/client'
import AppPageHeader from '../components/AppPageHeader.vue'
import AlbumLinksDialog from '../components/AlbumLinksDialog.vue'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import EmptyState from '../components/EmptyState.vue'
import LoadFailed from '../components/LoadFailed.vue'
import { apiError } from '../i18n/apiErrors'
import NameDialog from '../components/NameDialog.vue'
import PhotoBrowser, { type ExtraAction } from '../components/PhotoBrowser.vue'
import ShareDialog from '../components/ShareDialog.vue'
import UploadDropZone from '../components/UploadDropZone.vue'
import { useAuthStore } from '../stores/auth'
import { inBatches, usePhotosStore } from '../stores/photos'
import { useUploadsStore, type UploadAlbum } from '../stores/uploads'
import { t } from '../i18n'

const route = useRoute()
const router = useRouter()
const auth = useAuthStore()
const photos = usePhotosStore()
const uploads = useUploadsStore()
const browser = useTemplateRef('browser')

const id = computed(() => Number(route.params.id))
const album = shallowRef<Album | null>(null)
const renameOpen = ref(false)
const deleteOpen = ref(false)
const shareOpen = ref(false)
const linksOpen = ref(false)
// Another user's album takes photos only from those given the right, an
// administrator included.
const owned = computed(() => album.value?.ownerId === auth.user?.id)
const canAdd = computed(() => album.value?.canAdd ?? false)
// With other users' photos in it, a viewer may have their own to take out.
const mode = computed(() => (owned.value || canAdd.value || album.value?.collaborative ? 'library' : 'shared'))
const notice = computed(() => {
  if (!album.value?.collaborative) {
    return null
  }
  return {
    title: t(album.value.publicLink ? 'album.noticePublic' : 'album.noticeShared'),
    text: !owned.value && canAdd.value ? t('album.noticeOriginals') : undefined,
  }
})
const breadcrumbs = computed(() => [{ title: t('nav.albums'), to: '/albums' }])
const photoCount = computed(() => t('common.photos', album.value?.photoCount ?? 0))

async function open() {
  await loadAlbum()
  if (album.value) {
    await photos.open({ album: id.value })
  }
}

onMounted(open)

const failed = ref(false)

async function loadAlbum() {
  const { data, response } = await api.GET('/albums/{id}', { params: { path: { id: id.value } } })
  if (!data) {
    // Only an album that is not there sends the user away. A failed reread of the header
    // keeps the one shown.
    if (response.status === 404) await router.replace('/albums')
    else failed.value = !album.value
    return
  }
  failed.value = false
  album.value = data
}

const uploadTarget = computed<UploadAlbum | null>(() => (album.value ? { id: album.value.id, name: album.value.name } : null))

// Uploads into this album place their photos in the grid themselves; the count
// and the cover in the header come from the album, read again at most once a second.
let refresh: ReturnType<typeof setTimeout> | undefined
watch(
  () => uploads.landed,
  (landed) => {
    if (landed?.album === id.value && refresh === undefined) {
      refresh = setTimeout(() => {
        refresh = undefined
        void loadAlbum()
      }, 1000)
    }
  },
)
onBeforeUnmount(() => clearTimeout(refresh))

async function rename(name: string) {
  const { data, error } = await api.PATCH('/albums/{id}', { params: { path: { id: id.value } }, body: { name } })
  if (error) {
    return apiError(error)
  }
  album.value = data
  return null
}

async function remove() {
  const { error } = await api.DELETE('/albums/{id}', { params: { path: { id: id.value } } })
  if (error) {
    browser.value?.say(apiError(error), 'error')
    return
  }
  await router.push('/albums')
}

async function removeFromAlbum(ids: number[]) {
  await inBatches(ids, (batch) => api.POST('/albums/{id}/photos/remove', { params: { path: { id: id.value } }, body: { ids: batch } }))
  photos.remove(ids)
  await loadAlbum()
}

async function setCover(photoId: number | null) {
  const { data, error } = await api.PUT('/albums/{id}/cover', { params: { path: { id: id.value } }, body: { photoId } })
  if (error) {
    throw new Error(apiError(error))
  }
  album.value = data
}

// The album's owner selects any photo, others only their own. A single one can
// become the cover of the user's album; any selected can leave the album.
function albumActions(ids: number[]): ExtraAction[] {
  const actions: ExtraAction[] = []
  if (owned.value && ids.length === 1) {
    actions.push({ key: 'cover', icon: 'fa-image', text: t('album.setCover'), action: () => setCover(ids[0]!), done: t('album.coverChanged') })
  }
  actions.push({
    key: 'remove',
    icon: 'fa-circle-minus',
    text: t('album.remove'),
    action: () => removeFromAlbum(ids),
    done: t('album.removed', ids.length),
  })
  return actions
}

// A change of sharing changes who adds, and whose photos the album shows.
async function sharingChanged() {
  await loadAlbum()
  await photos.reload()
}

// A link made or revoked changes the notice.
watch(linksOpen, (open) => {
  if (!open) {
    void loadAlbum()
  }
})

async function resetCover() {
  try {
    await setCover(null)
    browser.value?.say(t('album.coverReset'))
  } catch (failure) {
    browser.value?.say(apiError((failure as Error).message), 'error')
  }
}
</script>

<template>
  <div v-if="failed" class="page">
    <LoadFailed @retry="open" />
  </div>
  <UploadDropZone v-else-if="album" :hint="t('album.drop')" :disabled="!canAdd" @files="(chosen) => uploads.add(chosen.files, uploadTarget, chosen.skipped)">
    <PhotoBrowser ref="browser" :mode="mode" :extra-actions="mode === 'library' ? albumActions : undefined" :set-cover="owned ? setCover : undefined" :selects-others="owned" @tagged="loadAlbum" @album-changed="loadAlbum">
      <template #header>
        <AppPageHeader :title="album.name" :description="photoCount" keep-description :breadcrumbs="breadcrumbs">
          <template v-if="canAdd" #actions>
            <v-menu>
              <template #activator="{ props }">
                <v-btn v-bind="props" icon="fa-ellipsis-vertical" variant="text" :aria-label="t('albums.actions')" />
              </template>
              <v-list density="compact">
                <v-list-item :title="t('album.upload')" prepend-icon="fa-upload" @click="uploads.openDialog(uploadTarget)" />
                <template v-if="owned">
                  <v-list-item :title="t('common.rename')" prepend-icon="fa-pen" @click="renameOpen = true" />
                  <template v-if="!auth.user?.demo">
                    <v-list-item :title="t('browser.share')" prepend-icon="fa-share-nodes" @click="shareOpen = true" />
                    <v-list-item :title="t('publicLinks.title')" prepend-icon="fa-link" @click="linksOpen = true" />
                  </template>
                  <v-list-item
                    v-if="album.coverChosen"
                    :title="t('album.resetCover')"
                    prepend-icon="fa-arrow-rotate-left"
                    @click="resetCover"
                  />
                  <v-list-item :title="t('album.delete')" prepend-icon="fa-trash-can" @click="deleteOpen = true" />
                </template>
              </v-list>
            </v-menu>
          </template>
        </AppPageHeader>
        <v-alert v-if="notice" type="info" :title="notice.title" :text="notice.text" class="mx-4 mx-sm-6 mb-4 flex-0-0" data-testid="album-notice" />
      </template>
      <template #empty>
        <EmptyState v-if="canAdd" icon="fa-book-open" :title="t('album.empty')" :text="t('album.emptyText')">
          <template #actions>
            <v-btn :text="t('album.uploadPhotos')" color="primary" prepend-icon="fa-upload" @click="uploads.openDialog(uploadTarget)" />
            <v-btn :text="t('common.openTimeline')" color="primary" variant="text" to="/" />
          </template>
        </EmptyState>
        <EmptyState v-else icon="fa-book-open" :title="t('album.empty')" />
      </template>
    </PhotoBrowser>
  </UploadDropZone>

  <ShareDialog v-model="shareOpen" :album-id="id" @done="sharingChanged" />
  <AlbumLinksDialog v-model="linksOpen" :album-id="id" />
  <NameDialog
    v-model="renameOpen"
    :title="t('albums.rename')"
    :label="t('common.name')"
    :action="t('common.rename')"
    :initial="album?.name" :save="rename" />
  <ConfirmDialog
    v-model="deleteOpen"
    :title="t('albums.deleteTitle')"
    :text="t('albums.deleteText', { name: album?.name })"
    :action="t('common.delete')"
    @confirm="remove"
  />
</template>
