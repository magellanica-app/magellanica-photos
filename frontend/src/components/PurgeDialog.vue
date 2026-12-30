<script setup lang="ts">
// Asks before photos are deleted for good and does it. The dialog names every file in a library
// folder that goes with them, and the server deletes no other. Without ids it is the whole trash.
import { computed, ref, shallowRef, watch } from 'vue'

import { api, type PurgeFiles, type RefusedFile } from '../api/client'
import { t } from '../i18n'
import { apiError } from '../i18n/apiErrors'
import { usePhotosStore } from '../stores/photos'
import AppDialog from './AppDialog.vue'

const open = defineModel<boolean>({ required: true })
const props = defineProps<{ title: string; text: string; action: string; ids?: number[] }>()
// How many photos were deleted. A photo that was refused is told about here.
const emit = defineEmits<{ done: [deleted: number] }>()

const photos = usePhotosStore()

const listed = shallowRef<{ ids: number[]; photos: PurgeFiles[] } | null>(null)
const deleteEarlier = ref(false)
const refused = shallowRef<RefusedFile[]>([])
const busy = ref(false)
const error = ref('')

const files = computed(() => listed.value?.photos.filter((p) => !p.earlier).flatMap((p) => p.delete) ?? [])
const earlier = computed(() => listed.value?.photos.filter((p) => p.earlier).flatMap((p) => p.delete) ?? [])
const stay = computed(() => listed.value?.photos.flatMap((p) => p.stay) ?? [])
const wide = computed(() => files.value.length + earlier.value.length + stay.value.length + refused.value.length > 0)

let request = 0
watch(open, async (value) => {
  const current = ++request
  if (!value) {
    return
  }
  listed.value = null
  refused.value = []
  deleteEarlier.value = false
  error.value = ''
  const { data } = await api.POST('/photos/purge/files', { body: { ids: props.ids } }).catch(() => ({ data: undefined }))
  if (current !== request) {
    return
  }
  if (data) {
    listed.value = data
  } else {
    error.value = t('purge.listFailed')
  }
})

async function confirm() {
  const { ids, photos: withFiles } = listed.value!
  busy.value = true
  error.value = ''
  try {
    const kept = new Set(deleteEarlier.value ? [] : withFiles.filter((p) => p.earlier).map((p) => p.id))
    refused.value = await photos.purge(ids, new Map(withFiles.map((p) => [p.id, p.delete])), kept)
    open.value = refused.value.length > 0
    emit('done', ids.length - refused.value.length)
  } catch (failure) {
    error.value = apiError((failure as Error).message)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <AppDialog
    v-model="open"
    :title="title"
    :action="refused.length > 0 ? undefined : action"
    :cancel="refused.length > 0 ? t('common.close') : undefined"
    :error="error"
    :disabled="listed === null"
    :loading="busy || (listed === null && !error)"
    :max-width="wide ? 720 : 420"
    danger
    @submit="confirm"
  >
    <template v-if="refused.length > 0">
      <p class="mb-2">{{ t('purge.refused') }}</p>
      <ul class="files" data-testid="purge-refused">
        <li v-for="file in refused" :key="file.id">{{ file.path }}: {{ t(`purge.reasons.${file.reason}`) }}</li>
      </ul>
    </template>
    <template v-else>
      <!-- The usual text says that every original goes, which files in library folders may not. -->
      <p>{{ wide ? t('purge.text') : text }}</p>
      <template v-if="files.length > 0">
        <p class="mt-4 mb-2 font-weight-bold">{{ t('purge.files', { n: files.length }) }}</p>
        <ul class="files" tabindex="0" data-testid="purge-files">
          <li v-for="file in files" :key="file">{{ file }}</li>
        </ul>
      </template>
      <template v-if="earlier.length > 0">
        <v-checkbox v-model="deleteEarlier" :label="t('purge.earlier', { n: earlier.length })" :hint="t('purge.earlierHint')" persistent-hint class="mt-4 mb-2" />
        <ul class="files" tabindex="0" data-testid="purge-earlier">
          <li v-for="file in earlier" :key="file">{{ file }}</li>
        </ul>
      </template>
      <template v-if="stay.length > 0">
        <p class="mt-4 mb-2">{{ t('purge.stay', { n: stay.length }) }}</p>
        <ul class="files text-medium-emphasis" tabindex="0" data-testid="purge-stay">
          <li v-for="file in stay" :key="file">{{ file }}</li>
        </ul>
      </template>
    </template>
  </AppDialog>
</template>

<style scoped>
.files {
  max-height: 240px;
  overflow-y: auto;
  padding-left: 20px;
  word-break: break-all;
}
</style>
