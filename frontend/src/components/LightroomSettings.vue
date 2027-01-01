<script setup lang="ts">
// The tokens of the Lightroom plugin, and how far the catalogs that use them have come.
import { onMounted, ref } from 'vue'

import { api, type LightroomToken } from '../api/client'
import { formatDate, t } from '../i18n'
import { apiError } from '../i18n/apiErrors'
import { vStackTable } from '../lib/stackTable'
import { useNoticesStore } from '../stores/notices'
import AppDialog from './AppDialog.vue'
import ConfirmDialog from './ConfirmDialog.vue'
import LightroomTokenDialog from './LightroomTokenDialog.vue'

const notices = useNoticesStore()
const tokens = ref<LightroomToken[]>([])
const loaded = ref(false)
const error = ref('')
const dialog = ref(false)
const revokeOpen = ref(false)
const revoking = ref<LightroomToken>()
const existingOpen = ref(false)
const existing = ref(0)
const existingError = ref('')
const busy = ref(false)

async function load() {
  try {
    const { data } = await api.GET('/me/lightroom-tokens')
    if (data) {
      tokens.value = data
      loaded.value = true
      return
    }
  } catch {
    // Told below, as an answer without data is.
  }
  error.value = t('lightroom.loadFailed')
}

function startRevoke(token: LightroomToken) {
  revoking.value = token
  revokeOpen.value = true
}

async function revoke() {
  const token = revoking.value
  if (!token) return
  const { error: failure } = await api.DELETE('/me/lightroom-tokens/{id}', { params: { path: { id: token.id } } })
  if (failure) {
    error.value = apiError(failure)
    return
  }
  tokens.value = tokens.value.filter((other) => other.id !== token.id)
  notices.notify(t('lightroom.revoked', { name: token.name }))
}

// Shows how many photos it concerns before anything is recorded.
async function countExisting() {
  busy.value = true
  error.value = ''
  const { data, error: failure } = await api.GET('/me/lightroom-existing')
  busy.value = false
  if (!data) {
    error.value = apiError(failure)
    return
  }
  if (data.photos === 0) {
    notices.notify(t('lightroom.existingNone'), 'info')
    return
  }
  existing.value = data.photos
  existingError.value = ''
  existingOpen.value = true
}

async function recordExisting() {
  busy.value = true
  const { data, error: failure } = await api.POST('/me/lightroom-existing')
  busy.value = false
  if (!data) {
    existingError.value = apiError(failure)
    return
  }
  existingOpen.value = false
  notices.notify(t('lightroom.existingDone', data.photos))
  await load()
}

onMounted(load)
</script>

<template>
  <section class="settings-card">
    <h2 id="profile-lightroom" class="mb-2">Lightroom Classic</h2>
    <div class="text-medium-emphasis mb-4">{{ t('lightroom.hint') }}</div>
    <v-alert v-if="error" type="error" density="compact" class="mb-4" :title="error" />
    <v-table v-if="tokens.length > 0" v-stack-table class="mb-4">
      <thead>
        <tr>
          <th>{{ t('lightroom.computer') }}</th>
          <th>{{ t('profile.created') }}</th>
          <th>{{ t('lightroom.catalogs') }}</th>
          <th />
        </tr>
      </thead>
      <tbody>
        <tr v-for="token in tokens" :key="token.id">
          <td>{{ token.name }}</td>
          <td>{{ formatDate(token.createdAt) }}</td>
          <td>
            <div v-for="(catalog, index) in token.catalogs" :key="index">
              {{ catalog.name }}
              <div class="text-medium-emphasis">
                {{ t('lightroom.seen', { date: formatDate(catalog.seenAt) }) }}
                {{ catalog.waiting > 0 ? t('lightroom.waiting', catalog.waiting) : t('lightroom.upToDate') }}
              </div>
            </div>
            <span v-if="token.catalogs.length === 0" class="text-medium-emphasis">{{ t('lightroom.noCatalogs') }}</span>
          </td>
          <td class="text-right">
            <v-btn icon="fa-trash-can" size="small" variant="text" :aria-label="t('profile.revoke', { name: token.name })" @click="startRevoke(token)" />
          </td>
        </tr>
      </tbody>
    </v-table>
    <div v-else-if="loaded" class="text-medium-emphasis mb-4">{{ t('lightroom.none') }}</div>
    <div class="d-flex flex-wrap ga-2">
      <v-btn prepend-icon="fa-plus" variant="tonal" :text="t('lightroom.new')" @click="dialog = true" />
      <v-btn v-if="tokens.length > 0" variant="outlined" :loading="busy && !existingOpen" :text="t('lightroom.existing')" @click="countExisting" />
    </div>
    <LightroomTokenDialog v-model="dialog" @created="tokens.push($event)" />
    <ConfirmDialog
      v-model="revokeOpen"
      :title="t('lightroom.revokeTitle')"
      :text="t('lightroom.revokeText', { name: revoking?.name })"
      :action="t('profile.revokeAction')"
      @confirm="revoke"
    />
    <AppDialog
      v-model="existingOpen"
      :title="t('lightroom.existingTitle')"
      :action="t('lightroom.existingAction')"
      :error="existingError"
      :loading="busy"
      @submit="recordExisting"
    >
      <p class="mb-2">{{ t('lightroom.existingText', existing) }}</p>
      <p class="text-medium-emphasis">{{ t('lightroom.existingHint') }}</p>
    </AppDialog>
  </section>
</template>
