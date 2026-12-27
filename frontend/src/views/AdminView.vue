<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { onBeforeRouteLeave, onBeforeRouteUpdate } from 'vue-router'

import { api, type FaceSettings, type MediaSettings, type MetadataSettings, type PreviewSettings, type SignInOptions, type SignInSettings, type StorageSettings, type VideoSettings } from '../api/client'
import { apiError } from '../i18n/apiErrors'
import AppFormGroup from '../components/AppFormGroup.vue'
import AppDialog from '../components/AppDialog.vue'
import MLStatus from '../components/MLStatus.vue'
import PageSections from '../components/PageSections.vue'
import PlacesStatus from '../components/PlacesStatus.vue'
import QueueStatus from '../components/QueueStatus.vue'
import { adminSection, useSettingsSection } from '../lib/settings'
import { useAuthStore } from '../stores/auth'
import { useNoticesStore } from '../stores/notices'
import { formatBytes, formatDate, formatDateTime, t } from '../i18n'

const formats = [
  { title: 'WebP', value: 'webp' },
  { title: 'JPEG', value: 'jpeg' },
]

const notices = useNoticesStore()

const transcodeModes = computed(() =>
  (['view', 'upload', 'off'] as const).map((value) => ({ value, title: t(`admin.transcode.${value}`) })),
)
const error = ref('')
const saving = ref(false)

function range(min: number, max: number) {
  return (value: unknown) => {
    const n = Number(value)
    return (value !== '' && value != null && Number.isInteger(n) && n >= min && n <= max) || t('admin.range', { min, max })
  }
}

const rules = {
  quality: [range(1, 100)],
  effort: [range(0, 6)],
  gridEdge: [range(200, 800)],
  viewerEdge: [range(1024, 4096)],
}

const retryScoreRule = (value: unknown) => {
  const n = Number(value)
  const min = draft.value.faces?.retryFloor ?? 0.01
  return (value !== '' && n >= min && n < 1) || t('admin.range', { min, max: 0.99 })
}

// Every panel owns a single request body. In particular, saving the face
// threshold starts a regrouping job and must only happen after a real edit.
type Draft = {
  previews?: PreviewSettings
  video?: VideoSettings
  media?: MediaSettings
  // The reserve is typed in gigabytes, of 1024 megabytes as the server counts them.
  storage?: StorageSettings & { reserveGB: number | string }
  faces?: FaceSettings
  metadata?: MetadataSettings
  signIn?: SignInSettings
}

const auth = useAuthStore()
const section = useSettingsSection()
const draft = ref<Draft>({})
const saved = ref('{}')
const loadError = ref('')
const dirty = computed(() => JSON.stringify(draft.value) !== saved.value)
const signInOptions = ref<SignInOptions>()
const loading = ref(false)

function reset(data: Draft) {
  draft.value = data
  saved.value = JSON.stringify(data)
  error.value = ''
}

async function load(id: string, signal: AbortSignal): Promise<Draft> {
  const request = { signal }
  switch (id) {
    case 'admin-previews':
      return { previews: unwrap(await api.GET('/settings/previews', request)) }
    case 'admin-details':
      return { metadata: unwrap(await api.GET('/settings/metadata', request)) }
    case 'admin-video':
      return { video: unwrap(await api.GET('/settings/video', request)) }
    case 'admin-media':
      return { media: unwrap(await api.GET('/settings/media', request)) }
    case 'admin-storage':
      return { storage: storageDraft(unwrap(await api.GET('/settings/storage', request))) }
    case 'admin-faces':
      return { faces: unwrap(await api.GET('/settings/faces', request)) }
    case 'admin-sign-in': {
      const [signIn, options] = await Promise.all([api.GET('/settings/sign-in', request), api.GET('/auth/options', request)])
      if (!signal.aborted) signInOptions.value = unwrap(options)
      return { signIn: unwrap(signIn) }
    }
    default:
      return {}
  }
}

const GB = 2 ** 30

function storageDraft(data: StorageSettings) {
  return { ...data, reserveGB: Math.round((data.reserveBytes / GB) * 100) / 100 }
}

const reserveRule = (value: unknown) => {
  const min = Math.ceil(((draft.value.storage?.minReserveBytes ?? 0) / GB) * 100) / 100
  return (value !== '' && Number(value) >= min && Number(value) <= 2 ** 20) || t('admin.range', { min, max: 2 ** 20 })
}

const volumeColors = { ok: 'success', low: 'warning', full: 'error', unknown: undefined, readonly: undefined } as const

class SettingsError extends Error {}

function unwrap<T>(result: { data?: T; error?: { error: string } }) {
  if (!result.data) throw new SettingsError(apiError(result.error))
  return result.data
}

const retry = ref(0)
watch([() => section.value.id, retry], async ([id], _, onCleanup) => {
  const controller = new AbortController()
  onCleanup(() => controller.abort())
  reset({})
  loadError.value = ''
  loading.value = true
  try {
    const data = await load(id, controller.signal)
    if (!controller.signal.aborted) reset(data)
  } catch (e) {
    if (!controller.signal.aborted) loadError.value = e instanceof SettingsError ? e.message : t('uploads.network')
  } finally {
    if (!controller.signal.aborted) loading.value = false
  }
}, { immediate: true })

const qualityKey = computed(() => draft.value.previews?.format === 'jpeg' ? 'jpegQuality' : 'webpQuality')
// All three compression values are sent even when their controls are hidden.
const compressionValid = computed(() => {
  const s = draft.value.previews
  return !s || (rules.quality[0](s.webpQuality) === true && rules.quality[0](s.jpegQuality) === true && rules.effort[0](s.webpEffort) === true)
})
const valid = computed(() => {
  const { previews, faces, storage } = draft.value
  if (storage) return reserveRule(storage.reserveGB) === true
  if (faces) return retryScoreRule(faces.retryMinScore) === true
  return !previews || (compressionValid.value && rules.gridEdge[0](previews.gridEdge) === true && rules.viewerEdge[0](previews.viewerEdge) === true)
})

const lastDump = computed(() => {
  const backup = draft.value.storage?.backup
  if (!backup?.lastDumpAt) return ''
  return t('admin.lastDump', { date: formatDateTime(backup.lastDumpAt), size: formatBytes(backup.lastDumpBytes ?? 0) })
})

// A dump is made every day, so two days without one mean that something is wrong.
const backupWarning = computed(() => {
  const backup = draft.value.storage?.backup
  if (!backup) return t('admin.backupNone')
  if (!backup.running) return [t('admin.backupStopped', { date: formatDateTime(backup.reportedAt) }), lastDump.value].join(' ')
  if (!backup.reportsDumps) return t('admin.backupOld')
  if (!backup.lastDumpAt) return t('admin.backupNone')
  return Date.now() - Date.parse(backup.lastDumpAt) > 2 * 24 * 60 * 60 * 1000 ? lastDump.value : ''
})

async function put({ previews, metadata, video, media, storage, faces, signIn }: Draft): Promise<Draft> {
  if (storage) return { storage: storageDraft(unwrap(await api.PUT('/settings/storage', { body: { reserveBytes: Math.round(Number(storage.reserveGB) * GB) } }))) }
  if (previews) return { previews: unwrap(await api.PUT('/settings/previews', { body: previews })) }
  if (metadata) return { metadata: unwrap(await api.PUT('/settings/metadata', { body: metadata })) }
  if (video) return { video: unwrap(await api.PUT('/settings/video', { body: { transcode: video.transcode } })) }
  if (media) return { media: unwrap(await api.PUT('/settings/media', { body: { warm: media.warm } })) }
  if (faces) return { faces: unwrap(await api.PUT('/settings/faces', { body: { retryMinScore: Number(faces.retryMinScore) } })) }
  if (signIn) return { signIn: unwrap(await api.PUT('/settings/sign-in', { body: signIn })) }
  return {}
}

async function save() {
  if (!dirty.value || !valid.value || saving.value) return false
  saving.value = true
  error.value = ''
  try {
    reset(await put(draft.value))
    notices.notify(t('admin.saved'))
    return true
  } catch (e) {
    error.value = e instanceof SettingsError ? e.message : t('uploads.network')
    return false
  } finally {
    saving.value = false
  }
}

// Kept apart from the value's validity, or the block would close under the cursor
// as soon as a retyped value became valid.
const advancedOpen = ref(false)

const leaveOpen = ref(false)
let finish: ((allow: boolean) => void) | undefined

function decide(allow: boolean) {
  finish?.(allow)
  finish = undefined
  leaveOpen.value = false
}

async function saveAndLeave() {
  leaveOpen.value = false
  decide(await save())
}

function confirmLeave(): boolean | Promise<boolean> {
  if (!auth.isAdmin || !dirty.value) return true
  // Leave once the save is over, or ask if it has failed.
  if (saving.value) {
    return new Promise<boolean>((resolve) => {
      const stop = watch(saving, (busy) => {
        if (busy) return
        stop()
        resolve(confirmLeave())
      })
    })
  }
  finish?.(false)
  leaveOpen.value = true
  return new Promise<boolean>((resolve) => { finish = resolve })
}

onBeforeRouteUpdate((to) => adminSection(to.hash).id === section.value.id || confirmLeave())
onBeforeRouteLeave(confirmLeave)

function beforeUnload(event: BeforeUnloadEvent) {
  event.preventDefault()
  event.returnValue = true
}

watch(dirty, (changed, _, onCleanup) => {
  error.value = ''
  if (!changed) return
  window.addEventListener('beforeunload', beforeUnload)
  onCleanup(() => window.removeEventListener('beforeunload', beforeUnload))
})
onBeforeUnmount(() => finish?.(false))
</script>

<template>
  <PageSections>
    <MLStatus v-if="section.id === 'admin-ml'" class="settings-card" />
    <QueueStatus v-else-if="section.id === 'admin-queue'" class="settings-card" />
    <v-progress-linear v-else-if="loading" indeterminate />
    <v-alert v-else-if="loadError" type="error" :title="loadError">
      <v-btn variant="text" :text="t('common.retry')" @click="retry++" />
    </v-alert>
    <v-form v-else id="admin-form" :disabled="saving" @submit.prevent="save">
      <template v-if="draft.previews">
        <section class="settings-card">
          <h2 class="mb-4">{{ t('settings.sizes') }}</h2>
          <div class="dimensions">
            <AppFormGroup v-slot="field" :label="t('admin.gridEdge')" class="mb-0" required>
              <v-text-field
                v-bind="field"
                v-model.number="draft.previews.gridEdge"
                :rules="rules.gridEdge"
                data-testid="grid-edge"
                type="number"
                suffix="px"
                prepend-inner-icon="fa-images"
                :hint="t('settings.shortEdge')"
              />
            </AppFormGroup>
            <AppFormGroup v-slot="field" :label="t('admin.viewerEdge')" class="mb-0" required>
              <v-text-field
                v-bind="field"
                v-model.number="draft.previews.viewerEdge"
                :rules="rules.viewerEdge"
                type="number"
                suffix="px"
                prepend-inner-icon="fa-expand"
                :hint="t('admin.viewerEdgeHint')"
              />
            </AppFormGroup>
          </div>
          <details class="mt-4">
            <summary>{{ t('settings.sharpness') }}</summary>
            <p class="mt-2 text-medium-emphasis">{{ t('admin.gridEdgeHint') }} {{ t('admin.newPhotosText') }}</p>
          </details>
        </section>

        <section class="settings-card">
          <h2 class="mb-4">{{ t('settings.compression') }}</h2>
          <div class="compression">
            <AppFormGroup v-slot="field" :label="t('admin.format')" class="mb-0" required>
              <div>
                <v-btn-toggle
                  v-bind="field"
                  v-model="draft.previews.format"
                  :disabled="saving || !compressionValid"
                  :aria-label="t('admin.format')"
                  role="group"
                  mandatory
                >
                  <v-btn v-for="format in formats" :key="format.value" :value="format.value" :text="format.title" />
                </v-btn-toggle>
              </div>
            </AppFormGroup>
            <AppFormGroup v-slot="field" :label="t('settings.quality')" class="mb-0" required>
              <div class="quality">
                <v-slider
                  v-model="draft.previews[qualityKey]"
                  :aria-label="t(`admin.${qualityKey}`)"
                  :min="1"
                  :max="100"
                  :step="1"
                  color="primary"
                  hide-details
                />
                <v-text-field
                  v-bind="field"
                  :key="qualityKey"
                  v-model.number="draft.previews[qualityKey]"
                  :rules="rules.quality"
                  type="number"
                />
              </div>
            </AppFormGroup>
          </div>
          <p class="text-medium-emphasis mt-2">{{ t('admin.qualityHint') }}</p>
          <details v-if="draft.previews.format === 'webp'" class="mt-4" :open="advancedOpen || rules.effort[0](draft.previews.webpEffort) !== true" @toggle="advancedOpen = ($event.target as HTMLDetailsElement).open">
            <summary>{{ t('settings.advanced') }}</summary>
            <AppFormGroup v-slot="field" :label="t('admin.webpEffort')" class="mt-4" required>
              <v-text-field
                v-bind="field"
                v-model.number="draft.previews.webpEffort"
                :rules="rules.effort"
                type="number"
                :hint="t('admin.effortHint')"
              />
            </AppFormGroup>
          </details>
        </section>
      </template>
      <section v-else-if="draft.metadata" class="settings-card">
        <v-switch
          v-model="draft.metadata.showLocation"
          data-testid="show-location"
          :label="t('admin.showLocation')"
          :hint="t('admin.showLocationHint')"
          persistent-hint
          color="primary"
          density="compact"
        />
        <PlacesStatus class="mt-6" />
      </section>
      <section v-else-if="draft.video" class="settings-card">
        <v-alert
          v-if="draft.video.hardware"
          type="info"
          density="compact"
          class="mb-6"
          data-testid="video-hardware"
          :title="t('admin.videoHardware', { device: draft.video.hardware.device })"
          :text="draft.video.hardware.driver + (draft.video.hardware.lowPower ? ` · ${t('admin.videoLowPower')}` : '')"
        />
        <v-alert
          v-else
          type="warning"
          density="compact"
          class="mb-6"
          data-testid="video-hardware"
          :title="t('admin.videoNoHardware')"
          :text="draft.video.unavailable"
        />
        <AppFormGroup v-slot="field" :label="t('admin.transcodeLabel')" required>
          <v-select
            v-bind="field"
            v-model="draft.video.transcode"
            variant="outlined"
            :items="transcodeModes"
            :hint="t('admin.transcodeHint')"
            persistent-hint
            density="compact"
            data-testid="transcode"
          />
        </AppFormGroup>
      </section>
      <section v-else-if="draft.media" class="settings-card">
        <v-alert
          v-if="draft.media.available && !draft.media.connected"
          type="warning"
          density="compact"
          class="mb-6"
          data-testid="media-disconnected"
          :title="t('admin.mediaDisconnected')"
          :text="t('admin.mediaDisconnectedHint')"
        />
        <v-switch
          v-model="draft.media.warm"
          data-testid="warm-media"
          :label="t('admin.warm')"
          :hint="draft.media.available ? t('admin.warmHint') : t('admin.warmUnavailable')"
          :disabled="saving || !draft.media.available"
          persistent-hint
          color="primary"
          density="compact"
        />
      </section>
      <template v-else-if="draft.storage">
        <section class="settings-card">
          <AppFormGroup v-slot="field" :label="t('admin.reserve')" class="mb-0" required>
            <v-text-field
              v-bind="field"
              v-model="draft.storage.reserveGB"
              :rules="[reserveRule]"
              data-testid="disk-reserve"
              type="number"
              step="any"
              suffix="GB"
              :hint="t('admin.reserveHint')"
              persistent-hint
            />
          </AppFormGroup>
        </section>
        <section class="settings-card" data-testid="backup-status">
          <v-alert v-if="backupWarning" type="warning" variant="tonal" density="compact">{{ backupWarning }}</v-alert>
          <div v-else>{{ lastDump }}</div>
        </section>
        <section class="settings-card">
          <div v-for="volume in draft.storage.volumes" :key="volume.components.join()" class="volume" data-testid="volume">
            <div class="d-flex flex-wrap align-center justify-space-between ga-2">
              <strong>{{ volume.components.map((c) => t(`admin.volume.${c}`)).join(', ') }}</strong>
              <v-chip size="small" :color="volumeColors[volume.state]" :text="t(`admin.volumeState.${volume.state}`)" />
            </div>
            <template v-if="volume.freeBytes !== null && volume.totalBytes !== null">
              <v-progress-linear class="my-2" rounded :color="volumeColors[volume.state]" :model-value="100 - (volume.freeBytes / volume.totalBytes) * 100" />
              <div class="text-medium-emphasis">{{ t('admin.freeOf', { free: formatBytes(volume.freeBytes), total: formatBytes(volume.totalBytes) }) }}</div>
            </template>
            <v-alert v-if="volume.backupSkippedAt" type="warning" variant="tonal" density="compact" class="mt-2">
              {{ t('admin.backupSkipped', { date: formatDate(volume.backupSkippedAt) }) }}
            </v-alert>
          </div>
        </section>
      </template>
      <section v-else-if="draft.faces" class="settings-card">
        <AppFormGroup v-slot="field" :label="t('admin.retryMinScore')" required>
          <v-text-field
            v-bind="field"
            v-model.number="draft.faces.retryMinScore"
            :rules="[retryScoreRule]"
            type="number"
            step="0.05"
            data-testid="retry-min-score"
            :hint="t('admin.retryMinScoreHint') + (draft.faces.retryFloor ? ' ' + t('admin.retryFloor', { floor: draft.faces.retryFloor }) : '')"
            persistent-hint
            density="compact"
          />
        </AppFormGroup>
      </section>
      <section v-else-if="draft.signIn && signInOptions" class="settings-card">
        <v-alert
          v-if="signInOptions.providers.length === 0"
          type="info"
          density="compact"
          class="mb-6"
          :title="t('admin.noProviders')"
          :text="t('admin.noProvidersText')"
        />
        <v-switch
          v-model="draft.signIn.createUsers"
          data-testid="create-users"
          :label="t('admin.createUsers')"
          :hint="t('admin.createUsersHint')"
          persistent-hint
          color="primary"
          density="compact"
          class="mb-4"
        />
        <template v-if="draft.signIn.createUsers">
          <AppFormGroup v-slot="field" :label="t('admin.allowed')">
            <v-combobox
              v-bind="field"
              v-model="draft.signIn.allowed"
              multiple
              chips
              closable-chips
              hide-no-data
              variant="outlined"
              density="compact"
              :hint="t('admin.allowedHint')"
              persistent-hint
              data-testid="allowed"
            />
          </AppFormGroup>
          <v-alert
            v-if="draft.signIn.allowed.length === 0"
            type="warning"
            density="compact"
            class="mb-4"
            :title="t('admin.openRegistration')"
            :text="t('admin.openRegistrationText')"
          />
        </template>
      </section>
      <section v-if="draft.signIn" class="settings-card">
        <v-switch
          v-model="draft.signIn.passwordAdminsOnly"
          data-testid="password-admins-only"
          :label="t('admin.passwordAdminsOnly')"
          :hint="t('admin.passwordAdminsOnlyHint')"
          persistent-hint
          color="primary"
          density="compact"
        />
      </section>
    </v-form>

    <template v-if="dirty" #footer>
      <v-alert v-if="error" type="error" density="compact" class="mb-2" :title="error" />
      <div class="save-bar">
        <span>{{ t('settings.unsaved', { section: section.title }) }}</span>
        <v-btn form="admin-form" type="submit" color="primary" :text="t('common.save')" :disabled="!valid" :loading="saving" />
        <v-btn variant="text" :text="t('common.cancel')" :disabled="saving" @click="reset(JSON.parse(saved))" />
      </div>
    </template>

    <AppDialog
      :model-value="leaveOpen"
      :title="t('settings.leaveTitle')"
      :action="t('common.save')"
      :cancel="t('settings.stay')"
      :disabled="!valid"
      :form="false"
      :max-width="530"
      @update:model-value="decide(false)"
      @submit="saveAndLeave"
    >
      {{ t('settings.unsaved', { section: section.title }) }}
      <template #actions>
        <v-btn variant="text" :text="t('settings.discard')" @click="decide(true)" />
      </template>
    </AppDialog>
  </PageSections>
</template>

<style scoped>
.dimensions {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(230px, 100%), 1fr));
  gap: 16px;
}

.quality {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 100px;
  align-items: start;
  gap: 16px;
}

.compression {
  display: grid;
  grid-template-columns: minmax(155px, 1fr) 2fr;
  gap: 20px;
}

@container (max-width: 560px) {
  .compression {
    grid-template-columns: minmax(0, 1fr);
  }
}

summary {
  color: rgb(var(--v-theme-primary));
  cursor: pointer;
}

.save-bar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  max-width: 1076px;
}

.save-bar span {
  flex: 1 1 220px;
  font-weight: 600;
}

.volume + .volume {
  margin-top: 20px;
}

@media (max-width: 599.98px) {
  .save-bar span {
    flex-basis: 100%;
  }
}
</style>
