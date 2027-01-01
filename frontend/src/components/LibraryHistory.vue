<script setup lang="ts">
// What the scans found in a library folder, for a period, with the files the last scan left to a later one on top.
import { computed, onMounted, ref, shallowRef } from 'vue'
import { api, type LibraryFileEvent, type LibraryFolder } from '../api/client'
import { formatDateTime, t } from '../i18n'
import { apiError } from '../i18n/apiErrors'
import { asDate, asDay, dayStart } from '../lib/days'
import ConfirmDialog from './ConfirmDialog.vue'

const props = defineProps<{ folder: LibraryFolder }>()

const from = ref('')
const to = ref('')
const events = shallowRef<LibraryFileEvent[]>([])
const next = ref<number | null>(null)
const loading = ref(false)
const error = ref('')
const clearOpen = ref(false)
let request = 0

const waiting = computed(() => (from.value || to.value ? [] : (props.folder.lastResult?.waitingPaths ?? [])))

onMounted(() => void load())

async function load(before?: number) {
  const current = ++request
  loading.value = true
  const { data, error: failure } = await api.GET('/library-folders/{id}/history', {
    params: {
      path: { id: props.folder.id },
      query: { before, from: from.value ? dayStart(from.value) : undefined, to: to.value ? dayStart(to.value, 1) : undefined },
    },
  })
  if (current !== request) {
    return // Another period was chosen meanwhile.
  }
  loading.value = false
  error.value = failure ? apiError(failure) : ''
  if (data) {
    events.value = before === undefined ? data.events : [...events.value, ...data.events]
    next.value = data.next
  }
}

function setPeriod(field: 'from' | 'to', value: unknown) {
  ;(field === 'from' ? from : to).value = asDay(value) ?? ''
  void load()
}

async function clear() {
  const { error: failure } = await api.DELETE('/library-folders/{id}/history', { params: { path: { id: props.folder.id } } })
  if (failure) {
    error.value = apiError(failure)
    return
  }
  await load()
}

function eventText(event: LibraryFileEvent) {
  if (event.event === 'failed' || event.event === 'conflict') {
    return `${t(`library.problemKinds.${event.event}`)}${event.detail ? `: ${event.detail}` : ''}`
  }
  if (event.event === 'moved' && event.fromPath) {
    return t('library.movedFrom', { path: event.fromPath })
  }
  return t(`library.events.${event.event}`)
}
</script>

<template>
  <v-alert v-if="error" type="error" density="compact" class="mb-4" :title="error" />
  <div class="d-flex flex-wrap align-center ga-4 mb-4">
    <v-date-input
      v-for="field in [
        { key: 'from' as const, label: t('timeline.from'), value: from },
        { key: 'to' as const, label: t('timeline.to'), value: to },
      ]"
      :key="field.key"
      :model-value="asDate(field.value)"
      :prefix="field.label"
      :aria-label="field.label"
      :data-testid="`library-history-${field.key}`"
      class="day"
      variant="outlined"
      density="compact"
      hide-details
      clearable
      persistent-placeholder
      prepend-icon=""
      append-inner-icon="fa-regular-calendar-days"
      @update:model-value="setPeriod(field.key, $event)"
    />
    <v-btn
      variant="text"
      color="error"
      :text="t('library.clearHistory')"
      :disabled="events.length === 0"
      data-testid="library-history-clear"
      @click="clearOpen = true"
    />
  </div>
  <p v-if="!loading && events.length + waiting.length === 0" class="text-medium-emphasis">{{ t('library.noFiles') }}</p>
  <v-table v-else>
    <tbody>
      <tr v-for="path in waiting" :key="`waiting ${path}`" data-testid="library-file">
        <td class="path">{{ path }}</td>
        <td>{{ t('library.events.waiting') }}</td>
      </tr>
      <tr v-for="event in events" :key="event.id" data-testid="library-file">
        <td class="path">{{ event.path }}</td>
        <td class="path">
          {{ eventText(event) }}
          <div class="text-medium-emphasis">{{ formatDateTime(event.occurredAt) }}</div>
        </td>
      </tr>
    </tbody>
  </v-table>
  <v-btn v-if="next !== null" variant="text" class="mt-4" :text="t('activity.older')" :loading="loading" @click="load(next!)" />
  <ConfirmDialog
    v-model="clearOpen"
    :title="t('library.clearHistoryTitle', { path: folder.path })"
    :text="t('library.clearHistoryText')"
    :action="t('library.clearHistory')"
    @confirm="clear"
  />
</template>

<style scoped>
.day {
  flex: 1 1 200px;
  max-width: 260px;
}

.path {
  overflow-wrap: anywhere;
}
</style>
