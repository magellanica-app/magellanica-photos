<script setup lang="ts">
import { computed, provide, ref, watch, watchEffect } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useDisplay, useTheme } from 'vuetify'

import AppearanceMenu from './components/AppearanceMenu.vue'
import AppToasts from './components/AppToasts.vue'
import BrandName from './components/BrandName.vue'
import ConfirmDialog from './components/ConfirmDialog.vue'
import EmptyState from './components/EmptyState.vue'
import UploadDialog, { type AlbumChoice } from './components/UploadDialog.vue'
import UploadPanel from './components/UploadPanel.vue'
import { api, notifyUnauthorized, UPLOAD_OWNER_HEADER } from './api/client'
import { APP_VERSION, SOURCE_URL } from './lib/source'
import { apiError } from './i18n/apiErrors'
import { useNoticesStore } from './stores/notices'
import { ACCEPT, sift } from './lib/uploadFiles'
import { useAppearanceStore } from './stores/appearance'
import { useAuthStore } from './stores/auth'
import { usePhotosStore } from './stores/photos'
import { pickUploadsKey, useUploadsStore, type UploadAlbum, type UploadSession } from './stores/uploads'
import { t } from './i18n'

const auth = useAuthStore()
const photos = usePhotosStore()
const uploads = useUploadsStore()
const appearance = useAppearanceStore()
const theme = useTheme()
const route = useRoute()
const router = useRouter()
// On a phone the upload button is an icon, to leave room in the app bar.
const { xs } = useDisplay()
const uploadColor = computed(() => appearance.variant === 'spectrum' ? 'accent' : 'primary')

watchEffect(() => theme.change(appearance.theme))

const navExpanded = ref(localStorage.getItem('navExpanded') === 'true')

watch(navExpanded, (value) => localStorage.setItem('navExpanded', String(value)))

// On a phone the navigation can stay hidden until the menu button opens it
// over the page, as a profile setting chooses. Elsewhere it is a permanent rail.
const navOverlay = computed(() => xs.value && (auth.user?.navigationHiddenOnPhones ?? true))
const navOpen = ref(false)

watch(
  () => route.fullPath,
  () => (navOpen.value = false),
)

function toggleNav() {
  if (navOverlay.value) {
    navOpen.value = !navOpen.value
  } else {
    navExpanded.value = !navExpanded.value
  }
}

const navShownInFull = computed(() => (navOverlay.value ? navOpen.value : navExpanded.value))

const navItems = computed(() => [
  { to: '/', icon: 'fa-images', title: t('nav.photos'), exact: true },
  { to: '/search', icon: 'fa-magnifying-glass', title: t('nav.search') },
  { to: '/albums', icon: 'fa-book-open', title: t('nav.albums') },
  { to: '/memories', icon: 'fa-clock-rotate-left', title: t('nav.memories') },
  { to: '/map', icon: 'fa-map-location-dot', title: t('nav.map') },
  { to: '/favorites', icon: 'fa-heart', title: t('nav.favorites') },
  { to: '/tags', icon: 'fa-tags', title: t('nav.tags') },
  { to: '/people', icon: 'fa-users', title: t('people.title') },
  { to: '/similar', icon: 'fa-clone', title: t('nav.similar') },
  { to: '/archive', icon: 'fa-box-archive', title: t('nav.archive') },
  { to: '/trash', icon: 'fa-trash-can', title: t('nav.trash') },
  ...(auth.isAdmin ? [{ to: '/all', icon: 'fa-user-shield', title: t('nav.all') }] : []),
])
// The app bar and the navigation appear once the server says who the user is,
// after the page area is on the screen. Its padding must not glide from the
// edge of the window to its place then, only when the navigation is toggled:
// the transition is off until the new layout has been painted.
const settling = ref(false)
watch(
  () => Boolean(auth.user),
  () => {
    settling.value = true
    requestAnimationFrame(() => requestAnimationFrame(() => (settling.value = false)))
  },
  { immediate: true },
)

const fileInput = ref<HTMLInputElement>()
const folderInput = ref<HTMLInputElement>()
provide(pickUploadsKey, () => uploads.openDialog())

// The album chosen in the upload dialog, for the files the picker hands over
// next. Files set on the input any other way go into the library only.
let picked: { choice: AlbumChoice; session: UploadSession } | null = null

function pick(choice: AlbumChoice, folder: boolean) {
  const session = uploads.session()
  if (!session) return
  picked = { choice, session }
  const input = folder ? folderInput.value : fileInput.value
  input?.click()
}

async function chosen(event: Event) {
  const input = event.target as HTMLInputElement
  if (input !== fileInput.value && input !== folderInput.value) return
  const session = picked?.session ?? uploads.session()
  const choice = picked?.choice ?? null
  picked = null
  const all = Array.from(input.files ?? [])
  input.value = ''
  if (!session || session.signal.aborted) return
  const { files, skipped } = input === folderInput.value ? sift(all) : { files: all, skipped: [] }
  const album = await albumFor(choice, session)
  if (!session.signal.aborted && album !== undefined) {
    uploads.add(files, album, skipped)
  }
}

// Creates a new album when a name was typed. Undefined means the selection is no longer usable.
async function albumFor(choice: AlbumChoice, { owner, signal }: UploadSession): Promise<UploadAlbum | null | undefined> {
  if (typeof choice !== 'string') {
    return choice
  }
  try {
    const { data, error, response } = await api.POST('/albums', {
      body: { name: choice },
      headers: { [UPLOAD_OWNER_HEADER]: String(owner) },
      signal,
    })
    if (signal.aborted) return undefined
    if (response.status === 409) {
      notifyUnauthorized()
      return undefined
    }
    if (data) return { id: data.id, name: data.name }
    useNoticesStore().notify(t('uploadDialog.createFailed', { error: apiError(error) }), 'error')
  } catch {
    if (!signal.aborted) {
      useNoticesStore().notify(t('uploadDialog.createFailed', { error: apiError(undefined) }), 'error')
    }
  }
  return undefined
}

const retrying = ref(false)

// After the server answers again, a signed-in user stays where they were (a login page goes home) and
// nobody goes to the login page, as the router's guard would have sent them at a fresh start.
async function retrySession() {
  retrying.value = true
  try {
    await auth.load()
    if (auth.unavailable || route.meta.anyone) {
      return
    }
    if (auth.user && route.meta.public) {
      await router.replace('/')
    } else if (!auth.user && !route.meta.public) {
      await router.replace('/login')
    }
  } finally {
    retrying.value = false
  }
}

const confirmLogout = ref(false)

watch(() => auth.user?.id, () => {
  confirmLogout.value = false
  picked = null
}, { flush: 'sync' })

function requestLogout() {
  if (uploads.running) {
    confirmLogout.value = true
  } else {
    void logout()
  }
}

async function logout() {
  uploads.leaving = true
  const left = await auth.logout()
  uploads.leaving = false
  if (!left) {
    useNoticesStore().notify(t('common.sessionUnavailable'), 'error')
    return
  }
  photos.reset()
  await router.push('/login')
}

window.addEventListener('beforeunload', (event) => {
  if (uploads.running) {
    event.preventDefault()
  }
})
</script>

<template>
  <v-app>
    <v-app-bar v-if="auth.user" density="comfortable">
      <template #prepend>
        <v-app-bar-nav-icon
          :aria-label="navShownInFull ? t('nav.collapse') : t('nav.expand')"
          :aria-expanded="navShownInFull"
          @click="toggleNav"
        />
      </template>
      <v-app-bar-title>
        <router-link to="/" class="brand">
          <BrandName />
        </router-link>
      </v-app-bar-title>

      <v-chip v-if="photos.pending > 0" class="mr-2" size="small" prepend-icon="fa-gear">
        {{ t('nav.processing', { n: photos.pending }) }}
      </v-chip>

      <v-btn
        v-if="xs"
        :color="uploadColor"
        icon="fa-upload"
        :aria-label="t('nav.upload')"
        @click="uploads.openDialog()"
      />
      <v-btn v-else :color="uploadColor" variant="flat" prepend-icon="fa-upload" class="mr-2" @click="uploads.openDialog()">
        {{ t('nav.upload') }}
      </v-btn>
      <input
        :key="`files-${auth.user.id}`"
        ref="fileInput"
        data-testid="upload-files"
        type="file"
        multiple
        :accept="ACCEPT"
        hidden
        @change="chosen"
      />
      <input :key="`folder-${auth.user.id}`" ref="folderInput" data-testid="upload-folder" type="file" webkitdirectory hidden @change="chosen" />

      <AppearanceMenu />

      <v-menu>
        <template #activator="{ props }">
          <v-btn v-bind="props" icon="fa-circle-user" :aria-label="t('nav.account')" />
        </template>
        <v-list density="compact">
          <v-list-item :subtitle="auth.isAdmin ? t('roles.admin') : t('roles.user')" :title="auth.user.login" />
          <v-divider />
          <v-list-item v-if="auth.isAdmin" to="/users" prepend-icon="fa-users" :title="t('users.title')" />
          <v-list-item v-if="auth.isAdmin" to="/logs" prepend-icon="fa-clock-rotate-left" :title="t('logs.title')" />
          <v-list-item v-if="auth.isAdmin" to="/import" prepend-icon="fa-file-import" :title="t('import.title')" />
          <v-list-item v-if="auth.isAdmin" to="/library-folders" prepend-icon="fa-folder-open" :title="t('library.title')" />
          <v-list-item v-if="auth.isAdmin" to="/admin" prepend-icon="fa-gear" :title="t('admin.title')" />
          <v-list-item to="/profile" prepend-icon="fa-user-gear" :title="t('nav.profile')" />
          <v-list-item :href="SOURCE_URL" target="_blank" rel="noopener" prepend-icon="fa-code" :title="t('common.sourceCode')" :subtitle="APP_VERSION" />
          <v-list-item prepend-icon="fa-right-from-bracket" :title="t('nav.logout')" @click="requestLogout" />
        </v-list>
      </v-menu>
    </v-app-bar>

    <v-navigation-drawer
      v-if="auth.user"
      :model-value="navOverlay ? navOpen : true"
      :permanent="!navOverlay"
      :temporary="navOverlay"
      :rail="!navOverlay && !navExpanded"
      @update:model-value="navOpen = $event"
    >
      <v-list nav density="compact">
        <v-list-item
          v-for="item in navItems"
          :key="item.to"
          :to="item.to"
          :exact="item.exact"
          :prepend-icon="item.icon"
          :title="item.title"
          :aria-label="item.title"
        >
          <v-tooltip activator="parent" location="end" :disabled="navShownInFull">{{ item.title }}</v-tooltip>
        </v-list-item>
      </v-list>
    </v-navigation-drawer>

    <v-main :class="{ settling }">
      <div v-if="auth.unavailable" class="page-panel d-flex flex-column">
        <EmptyState icon="fa-triangle-exclamation" :title="t('common.sessionUnavailable')" danger>
          <template #actions>
            <v-btn color="primary" :loading="retrying" @click="retrySession">{{ t('common.retry') }}</v-btn>
          </template>
        </EmptyState>
      </div>
      <div v-else-if="auth.user" class="page-panel">
        <router-view :key="$route.path" />
      </div>
      <router-view v-else :key="$route.path" />
    </v-main>

    <UploadPanel v-if="auth.user" />
    <UploadDialog v-if="auth.user" :key="auth.user.id" @pick="pick" />
    <ConfirmDialog
      v-model="confirmLogout"
      :title="t('nav.logout')"
      :text="t('uploads.logoutWarning')"
      :action="t('nav.logout')"
      @confirm="logout"
    />
    <AppToasts />
  </v-app>
</template>

<style>
html {
  overflow: hidden;
}

.brand {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  padding: 4px;
  border-radius: var(--radius-small);
  color: inherit;
  text-decoration: none;
}

/* The app bar title clips what sticks out of it, so the focus ring is drawn inside. */
.brand:focus-visible {
  outline-offset: -2px;
}

/* Beside the app bar's buttons a phone has no room for the whole name: only the
   logo shows, and the name still labels the link. */
@media (max-width: 479.98px) {
  .brand .brandName__text {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip-path: inset(50%);
    white-space: nowrap;
  }
}
</style>
