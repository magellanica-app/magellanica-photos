import { computed } from 'vue'
import { useRoute } from 'vue-router'

import { t } from '../i18n'
import { useAuthStore } from '../stores/auth'
import { viewerFields } from './viewerFields'

// Keep links to the old headings working when several now share one panel.
const aliases: Record<string, string> = {
  'profile-grid': 'profile-language',
  'profile-menu': 'profile-language',
  'profile-providers': 'profile-password',
  'profile-two-factor': 'profile-password',
}

export const profileSections = computed(() => [
  {
    id: 'profile-language', group: t('settings.personal'), icon: 'fa-user-gear', title: t('settings.interface'),
    terms: [t('profile.interfaceLanguage'), t('profile.grid'), t('profile.gridSize'), t('profile.squares'), t('profile.hideMenu')],
  },
  {
    id: 'profile-viewer', group: t('settings.personal'), icon: 'fa-expand', title: t('profile.viewer'),
    terms: [t('profile.originals'), t('profile.details'), ...viewerFields.map((key) => t(`viewerFields.${key}`))],
  },
  {
    id: 'profile-faces', group: t('settings.personal'), icon: 'fa-users', title: t('faceScope.title'),
    terms: [t('faceScope.where'), t('faceScope.albums'), t('people.title')],
  },
  {
    id: 'profile-password', group: t('nav.account'), icon: 'fa-user-shield', title: t('settings.security'),
    terms: [t('profile.password'), t('twoFactor.title'), t('profile.providers'), t('profile.sessions'), '2FA', 'OIDC'],
  },
  {
    id: 'profile-phones', group: t('settings.connections'), icon: 'fa-mobile-screen', title: t('profile.phones'),
    terms: [t('profile.connectPhone'), 'Magellanica Sync', 'QR'],
  },
  {
    id: 'profile-webdav', group: t('settings.connections'), icon: 'fa-folder-open', title: 'WebDAV',
    terms: [t('profile.webdav'), t('profile.appPasswords'), t('profile.folderAlbums'), 'PhotoSync', 'FolderSync'],
  },
  // The plugin takes over edits of photos in library folders only. A token left from one can still be revoked.
  ...(useAuthStore().user?.lightroom ? [{
    id: 'profile-lightroom', group: t('settings.connections'), icon: 'fa-camera', title: 'Lightroom',
    terms: [t('lightroom.token'), t('lightroom.catalogs'), 'Lightroom Classic'],
  }] : []),
])

export const adminSections = computed(() => [
  {
    id: 'admin-previews', group: t('settings.processing'), icon: 'fa-images', title: t('admin.previews'),
    description: t('admin.newPhotos'),
    terms: [t('admin.format'), t('admin.gridEdge'), t('admin.viewerEdge'), t('admin.webpQuality'), t('admin.jpegQuality'), t('admin.webpEffort')],
  },
  {
    id: 'admin-video', group: t('settings.processing'), icon: 'fa-play', title: t('admin.video'),
    terms: [t('admin.transcodeLabel'), t('admin.transcodeHint')],
  },
  {
    id: 'admin-media', group: t('settings.processing'), icon: 'fa-gear', title: t('admin.media'),
    terms: [t('admin.warm'), t('admin.warmHint')],
  },
  {
    id: 'admin-storage', group: t('settings.processing'), icon: 'fa-database', title: t('admin.storage'),
    terms: [t('admin.reserve'), t('admin.reserveHint')],
  },
  {
    id: 'admin-faces', group: t('settings.processing'), icon: 'fa-users', title: t('admin.faces'),
    terms: [t('admin.retryMinScore'), t('faceScope.title')],
  },
  {
    id: 'admin-sign-in', group: t('settings.access'), icon: 'fa-key', title: t('settings.signIn'),
    terms: [t('admin.createUsers'), t('admin.allowed'), t('admin.passwordAdminsOnly'), 'OIDC'],
  },
  {
    id: 'admin-details', group: t('settings.access'), icon: 'fa-map-location-dot', title: t('viewerFields.location'),
    terms: [t('admin.showLocation'), t('places.title'), 'GeoNames', t('nav.map'), 'GPS'],
  },
  {
    id: 'admin-ml', group: t('settings.status'), icon: 'fa-microchip', title: t('ml.title'),
    terms: [t('ml.description'), t('ml.model'), 'ML'],
  },
  {
    id: 'admin-queue', group: t('settings.status'), icon: 'fa-list-ul', title: t('queue.title'),
    terms: [t('queue.description'), t('queue.errors')],
  },
])

export function adminSection(hash: string) {
  return adminSections.value.find((section) => section.id === hash.slice(1)) ?? adminSections.value[0]
}

export function useSettingsSection() {
  const route = useRoute()
  return computed(() => {
    if (route.path === '/admin') return adminSection(route.hash)
    const id = route.hash.slice(1)
    return profileSections.value.find((section) => section.id === (aliases[id] ?? id)) ?? profileSections.value[0]
  })
}
