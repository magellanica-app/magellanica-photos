<script setup lang="ts">
import { onMounted, ref, shallowRef } from 'vue'

import AppPageHeader from '../components/AppPageHeader.vue'
import EmptyState from '../components/EmptyState.vue'
import PersonCard from '../components/PersonCard.vue'
import { t } from '../i18n'
import { listPeople, type Person } from '../lib/people'

const people = shallowRef<Person[]>([])
const loading = ref(true)
const failed = ref(false)

async function load() {
  loading.value = true
  failed.value = false
  try {
    people.value = await listPeople()
  } catch {
    failed.value = true
  } finally {
    loading.value = false
  }
}

onMounted(load)
</script>

<template>
  <div class="page">
    <AppPageHeader :title="t('people.title')" />
    <div class="page-section">
      <v-progress-linear v-if="loading" indeterminate />
      <EmptyState v-else-if="failed" icon="fa-circle-exclamation" :title="t('people.loadFailed')" danger>
        <template #actions>
          <v-btn :text="t('common.retry')" color="primary" @click="load" />
        </template>
      </EmptyState>
      <EmptyState v-else-if="!people.length" icon="fa-users" :title="t('people.empty')" />
      <div v-else class="people">
        <PersonCard v-for="person in people" :key="person.id" :person="person" />
      </div>
    </div>
  </div>
</template>

<style scoped>
.people {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(220px, 1fr));
  gap: 16px;
}

/* Two faces fit side by side on a phone. */
@media (max-width: 599.98px) {
  .people {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}
</style>
