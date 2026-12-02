<script setup lang="ts">
import { nextTick, onBeforeUnmount, onMounted, ref, shallowRef, useTemplateRef, watch } from 'vue'

import AppPageHeader from '../components/AppPageHeader.vue'
import EmptyState from '../components/EmptyState.vue'
import PersonCard from '../components/PersonCard.vue'
import { t } from '../i18n'
import { api } from '../api/client'
import { peoplePage, type Person } from '../lib/people'

// The next page of people is asked for when the end of the list comes this close to the screen, in pixels.
const LOAD_MARGIN = 800

const people = shallowRef<Person[]>([])
const more = ref(true)
const loading = ref(false)
const failed = ref(false)
// The user chose to find faces in albums only, and named none.
const noAlbums = ref(false)

async function loadScope() {
  const { data } = await api.GET('/people/scope')
  noAlbums.value = Boolean(data?.albumsOnly && !data.albums.length)
}

const page = useTemplateRef('page')
const end = useTemplateRef('end')
let observer: IntersectionObserver | undefined

async function loadMore() {
  if (loading.value || !more.value) return
  loading.value = true
  failed.value = false
  try {
    const next = await peoplePage(people.value.at(-1)?.id)
    people.value = [...people.value, ...next.people]
    more.value = next.more
  } catch {
    failed.value = true
  } finally {
    loading.value = false
  }
  // The observer reports only changes: watching anew asks again if the end is still near.
  await nextTick()
  if (!failed.value) watchEnd(end.value)
}

function watchEnd(element: Element | null) {
  observer?.disconnect()
  if (element) observer?.observe(element)
}

watch(end, watchEnd)

onMounted(() => {
  observer = new IntersectionObserver(
    (entries) => {
      if (entries.at(-1)!.isIntersecting) void loadMore()
    },
    { root: page.value, rootMargin: `${LOAD_MARGIN}px` },
  )
  void loadMore()
  void loadScope()
})

onBeforeUnmount(() => observer?.disconnect())
</script>

<template>
  <div ref="page" class="page">
    <AppPageHeader :title="t('people.title')">
      <template #actions>
        <v-btn :text="t('faceScope.where')" variant="text" color="primary" to="/profile#profile-faces" />
      </template>
    </AppPageHeader>
    <div class="page-section">
      <template v-if="people.length">
        <div class="people">
          <PersonCard v-for="person in people" :key="person.id" :person="person" />
        </div>
        <div v-if="failed" class="text-center py-4">
          <p class="mb-2">{{ t('people.loadFailed') }}</p>
          <v-btn :text="t('common.retry')" variant="text" color="primary" @click="loadMore" />
        </div>
        <template v-else-if="more">
          <div ref="end" />
          <v-progress-linear v-if="loading" indeterminate class="mt-4" />
        </template>
      </template>
      <EmptyState v-else-if="failed" icon="fa-circle-exclamation" :title="t('people.loadFailed')" danger>
        <template #actions>
          <v-btn :text="t('common.retry')" color="primary" @click="loadMore" />
        </template>
      </EmptyState>
      <v-progress-linear v-else-if="more" indeterminate />
      <EmptyState v-else icon="fa-users" :title="t('people.empty')" :text="noAlbums ? t('faceScope.noAlbums') : undefined" />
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
