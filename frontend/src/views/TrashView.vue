<script setup lang="ts">
import { onMounted, ref, useTemplateRef } from 'vue'

import AppPageHeader from '../components/AppPageHeader.vue'
import EmptyState from '../components/EmptyState.vue'
import PhotoBrowser from '../components/PhotoBrowser.vue'
import PurgeDialog from '../components/PurgeDialog.vue'
import { usePhotosStore } from '../stores/photos'
import { t } from '../i18n'

const photos = usePhotosStore()
const browser = useTemplateRef('browser')

const confirmOpen = ref(false)

onMounted(() => void photos.open({ trash: true }))

async function emptied() {
  await photos.reload()
  browser.value?.clearSelection()
  const empty = photos.photos.length === 0
  browser.value?.say(empty ? t('trash.emptied') : t('trash.emptyFailed'), empty ? 'success' : 'error')
}
</script>

<template>
  <PhotoBrowser ref="browser" mode="trash">
    <template #header>
      <AppPageHeader :title="t('nav.trash')" :description="t('trash.description')">
        <template #actions>
          <v-btn
            prepend-icon="fa-trash-can"
            :text="t('trash.empty')"
            color="error"
            variant="outlined"
            :disabled="photos.photos.length === 0"
            @click="confirmOpen = true"
          />
        </template>
      </AppPageHeader>
    </template>
    <template #empty>
      <EmptyState icon="fa-trash-can" :title="t('trash.emptied')" />
    </template>
  </PhotoBrowser>
  <PurgeDialog
    v-model="confirmOpen"
    :title="t('trash.confirmTitle')"
    :text="t('trash.confirmText')"
    :action="t('trash.empty')"
    @done="emptied"
  />
</template>
