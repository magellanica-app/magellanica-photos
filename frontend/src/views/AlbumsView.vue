<script setup lang="ts">
import { computed, onMounted, ref, shallowRef } from 'vue'
import { useDisplay } from 'vuetify'

import { api, type Album } from '../api/client'
import AlbumCard from '../components/AlbumCard.vue'
import AppPageHeader from '../components/AppPageHeader.vue'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import EmptyState from '../components/EmptyState.vue'
import LoadFailed from '../components/LoadFailed.vue'
import { apiError } from '../i18n/apiErrors'
import NameDialog from '../components/NameDialog.vue'
import ShareDialog from '../components/ShareDialog.vue'
import { useAuthStore } from '../stores/auth'
import { useNoticesStore } from '../stores/notices'
import { useUsersStore } from '../stores/users'
import { t } from '../i18n'

const auth = useAuthStore()
const users = useUsersStore()
const notices = useNoticesStore()
const { xs } = useDisplay()

const own = shallowRef<Album[]>([])
// Other users' albums the user can see.
const others = shallowRef<Album[]>([])
// Whether the list shows them next to the user's own: a setting of the user,
// as the timeline's switch is.
const withShared = computed(() => auth.user?.albumsIncludeShared ?? true)
const savingScope = ref(false)
const albums = computed(() => (withShared.value ? [...own.value, ...others.value].sort((a, b) => a.name.localeCompare(b.name) || a.id - b.id) : own.value))
const loaded = ref(false)
const failed = ref(false)
const error = ref('')

const createOpen = ref(false)
const renaming = shallowRef<Album | null>(null)
const renameOpen = ref(false)
const deleting = shallowRef<Album | null>(null)
const deleteOpen = ref(false)
const sharing = shallowRef<Album | null>(null)
const shareOpen = ref(false)

onMounted(() => {
  void users.load()
  void load()
})

async function load() {
  const [mine, shared] = await Promise.all([api.GET('/albums'), api.GET('/albums/shared')])
  failed.value = !mine.data || !shared.data
  own.value = mine.data ?? []
  others.value = shared.data ?? []
  loaded.value = true
}

async function setWithShared(value: boolean) {
  if (value === withShared.value) {
    return
  }
  savingScope.value = true
  const { data, error: failure } = await api.PATCH('/me', { body: { albumsIncludeShared: value } })
  savingScope.value = false
  if (data) {
    auth.user = data
  } else {
    notices.notify(apiError(failure, t('profile.saveFailed')), 'error')
  }
}

function owned(album: Album) {
  return album.ownerId === auth.user?.id
}

// Another user's album names its owner.
function subtitle(album: Album) {
  const count = t('common.photos', album.photoCount)
  const owner = owned(album) ? '' : users.author(album.ownerId)
  return owner ? `${count} · ${owner}` : count
}

async function create(name: string) {
  const { error: failure } = await api.POST('/albums', { body: { name } })
  if (failure) {
    return apiError(failure)
  }
  await load()
  return null
}

async function rename(name: string) {
  const { error: failure } = await api.PATCH('/albums/{id}', { params: { path: { id: renaming.value!.id } }, body: { name } })
  if (failure) {
    return apiError(failure)
  }
  await load()
  return null
}

async function remove() {
  const { error: failure } = await api.DELETE('/albums/{id}', { params: { path: { id: deleting.value!.id } } })
  error.value = failure ? apiError(failure) : ''
  await load()
}

function startRename(album: Album) {
  renaming.value = album
  renameOpen.value = true
}

function startShare(album: Album) {
  sharing.value = album
  shareOpen.value = true
}

function startDelete(album: Album) {
  deleting.value = album
  deleteOpen.value = true
}
</script>

<template>
  <div class="page">
    <AppPageHeader :title="t('nav.albums')">
      <template #actions>
        <v-btn color="primary" prepend-icon="fa-plus" :text="t('albums.new')" @click="createOpen = true" />
      </template>
    </AppPageHeader>
    <div class="px-4 px-sm-6 pb-4">
      <v-btn-toggle
        :model-value="withShared ? 'all' : 'mine'"
        mandatory
        :disabled="savingScope"
        @update:model-value="setWithShared($event === 'all')"
      >
        <v-btn v-if="xs" value="mine" icon="fa-user" :aria-label="t('timeline.mine')" />
        <v-btn v-else value="mine" :text="t('timeline.mine')" />
        <v-btn v-if="xs" value="all" icon="fa-users" :aria-label="t('timeline.all')" />
        <v-btn v-else value="all" :text="t('timeline.all')" />
      </v-btn-toggle>
    </div>
    <div class="page-section pt-0">
      <v-alert v-if="error" type="error" density="compact" class="mb-4" :title="error" />

      <LoadFailed v-if="failed" @retry="load" />
      <EmptyState
        v-else-if="loaded && albums.length === 0"
        icon="fa-book-open"
        :title="t('albums.none')"
        :text="t('albums.noneText')"
      >
        <template #actions>
          <v-btn :text="t('albums.create')" color="primary" prepend-icon="fa-plus" @click="createOpen = true" />
        </template>
      </EmptyState>

      <div class="albums">
        <AlbumCard v-for="album in albums" :key="album.id" :album="album" :subtitle="subtitle(album)">
          <template #actions>
            <v-icon v-if="album.shared || !owned(album)" icon="fa-users" size="small" class="mr-1" :aria-label="t('albums.shared')" />
            <v-menu v-if="owned(album)">
              <template #activator="{ props }">
                <v-btn v-bind="props" icon="fa-ellipsis-vertical" size="small" variant="text" :aria-label="t('albums.actions')" @click.prevent />
              </template>
              <v-list density="compact">
                <v-list-item :title="t('common.rename')" prepend-icon="fa-pen" @click="startRename(album)" />
                <v-list-item v-if="!auth.user?.demo" :title="t('browser.share')" prepend-icon="fa-share-nodes" @click="startShare(album)" />
                <v-list-item :title="t('common.delete')" prepend-icon="fa-trash-can" @click="startDelete(album)" />
              </v-list>
            </v-menu>
          </template>
        </AlbumCard>
      </div>

      <NameDialog v-model="createOpen" :title="t('albums.new')" :label="t('common.name')" :action="t('common.create')" :save="create" />
      <NameDialog
        v-model="renameOpen"
        :title="t('albums.rename')"
        :label="t('common.name')"
        :action="t('common.rename')"
        :initial="renaming?.name" :save="rename" />
      <ShareDialog v-model="shareOpen" :album-id="sharing?.id" @done="load" />
      <ConfirmDialog
        v-model="deleteOpen"
        :title="t('albums.deleteTitle')"
        :text="t('albums.deleteText', { name: deleting?.name })"
        :action="t('common.delete')"
        @confirm="remove"
      />
    </div>
  </div>
</template>

<style scoped>
.albums {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(220px, 1fr));
  gap: 16px;
}
</style>
