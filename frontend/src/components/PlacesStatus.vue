<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'

import { api, type PlacesState } from '../api/client'
import { formatDateTime, t } from '../i18n'

const state = ref<PlacesState | null>(null)
const starting = ref(false)
let timer: ReturnType<typeof setInterval> | undefined

const loaded = computed(() => (state.value?.loadedAt ? t('places.loaded', { date: formatDateTime(state.value.loadedAt) }) : t('places.none')))

async function refresh() {
  const { data } = await api.GET('/settings/places')
  if (data) {
    state.value = data
  }
}

async function load() {
  starting.value = true
  await api.POST('/settings/places/load')
  await refresh()
  starting.value = false
}

onMounted(() => {
  void refresh()
  timer = setInterval(() => void refresh(), 5000)
})
onUnmounted(() => clearInterval(timer))
</script>

<template>
  <div v-if="state" data-testid="places">
    <h3 class="mb-2">{{ t('places.title') }}</h3>
    <p class="text-medium-emphasis mb-4">{{ t('places.description') }}</p>
    <v-alert v-if="state.error" type="error" density="compact" class="mb-4" :title="t('places.failed')" :text="state.error" />
    <p class="mb-4" role="status">{{ state.loading ? t('places.loading') : loaded }}</p>
    <v-progress-linear v-if="state.loading" indeterminate color="primary" class="mb-4" />
    <v-btn
      variant="outlined"
      color="primary"
      :loading="starting"
      :disabled="state.loading"
      :text="t(state.loadedAt ? 'places.update' : 'places.load')"
      @click="load"
    />
  </div>
</template>
