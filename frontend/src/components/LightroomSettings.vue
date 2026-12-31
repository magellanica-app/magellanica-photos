<script setup lang="ts">
// The tokens of the Lightroom plugin, and how far the catalogs that use them have come.
import { onMounted, ref } from 'vue'

import { api, type LightroomToken } from '../api/client'
import { formatDate, t } from '../i18n'
import { apiError } from '../i18n/apiErrors'
import { vStackTable } from '../lib/stackTable'
import { useNoticesStore } from '../stores/notices'
import ConfirmDialog from './ConfirmDialog.vue'
import LightroomTokenDialog from './LightroomTokenDialog.vue'

const notices = useNoticesStore()
const tokens = ref<LightroomToken[]>([])
const loaded = ref(false)
const error = ref('')
const dialog = ref(false)
const revokeOpen = ref(false)
const revoking = ref<LightroomToken>()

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
    <v-btn prepend-icon="fa-plus" variant="tonal" :text="t('lightroom.new')" @click="dialog = true" />
    <LightroomTokenDialog v-model="dialog" @created="tokens.push($event)" />
    <ConfirmDialog
      v-model="revokeOpen"
      :title="t('lightroom.revokeTitle')"
      :text="t('lightroom.revokeText', { name: revoking?.name })"
      :action="t('profile.revokeAction')"
      @confirm="revoke"
    />
  </section>
</template>
