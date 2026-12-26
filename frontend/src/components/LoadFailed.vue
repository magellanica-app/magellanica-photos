<script setup lang="ts">
// A list that could not be read, so that it does not look empty.
import { t } from '../i18n'
import EmptyState from './EmptyState.vue'

defineEmits<{ retry: [] }>()
</script>

<template>
  <EmptyState icon="fa-circle-exclamation" :title="t('common.loadFailed')" :text="t('browser.loadFailedText')" danger>
    <template #actions>
      <v-btn :text="t('common.retry')" color="primary" @click="$emit('retry')" />
    </template>
  </EmptyState>
</template>
