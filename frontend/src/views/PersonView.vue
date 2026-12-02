<script setup lang="ts">
import { computed, onMounted, ref, shallowRef, useTemplateRef } from 'vue'
import { useRoute, useRouter } from 'vue-router'

import { api } from '../api/client'
import type { components } from '../api/schema'
import AppDialog from '../components/AppDialog.vue'
import AppFormGroup from '../components/AppFormGroup.vue'
import AppPageHeader from '../components/AppPageHeader.vue'
import EmptyState from '../components/EmptyState.vue'
import NameDialog from '../components/NameDialog.vue'
import PhotoBrowser, { type ExtraAction } from '../components/PhotoBrowser.vue'
import { t } from '../i18n'
import { apiError } from '../i18n/apiErrors'
import { findPerson, listPeople, personName, type Person } from '../lib/people'
import { usePhotosStore } from '../stores/photos'

type Edit = components['schemas']['PersonEdit']

const route = useRoute()
const router = useRouter()
const photos = usePhotosStore()
const browser = useTemplateRef('browser')

// The router makes the page anew for each address.
const id = Number(route.params.id)
const person = shallowRef<Person>()
// Everyone, loaded when a merge or a move first needs a target.
const people = shallowRef<Person[]>([])
const loadingPeople = ref(false)
const others = computed(() => people.value.filter((item) => item.id !== id).map((item) => ({ title: personName(item), value: item.id })))
const failed = ref(false)

const renameOpen = ref(false)
const mergeOpen = ref(false)
const moveOpen = ref(false)
// The target of a merge or a move; 0 moves to a new person.
const target = ref<number | null>(null)
const moving = shallowRef<number[]>([])
const saving = ref(false)
const error = ref('')

// Leaves for the list once the person is gone, as after the last face left.
async function loadPerson() {
  person.value = await findPerson(id)
  // A move may have made a new person.
  people.value = []
  if (!person.value) await router.replace('/people')
  return Boolean(person.value)
}

async function load() {
  failed.value = false
  try {
    if (await loadPerson()) await photos.open({ person: id })
  } catch {
    failed.value = true
  }
}

onMounted(load)

async function edit(body: Omit<Edit, 'person'>) {
  const { error: failure, response } = await api.POST('/people', { body: { ...body, person: id } })
  return response.ok ? null : apiError(failure)
}

async function rename(name: string) {
  const failure = await edit({ action: 'rename', name })
  if (!failure) await loadPerson()
  return failure
}

// Takes the faces of the person off these photos: to another person, or ignored.
async function remove(ids: number[], action: 'move' | 'ignore', to?: number) {
  const failure = await edit({ action, photos: ids, target: to })
  if (failure) return failure
  photos.remove(ids)
  await loadPerson()
  return null
}

async function loadPeople() {
  if (people.value.length || loadingPeople.value) return
  loadingPeople.value = true
  try {
    people.value = await listPeople()
  } catch {
    error.value = t('people.loadFailed')
  } finally {
    loadingPeople.value = false
  }
}

function openMerge() {
  target.value = null
  error.value = ''
  mergeOpen.value = true
  void loadPeople()
}

async function merge() {
  const to = target.value!
  saving.value = true
  const failure = await edit({ action: 'merge', target: to })
  saving.value = false
  if (failure) {
    error.value = failure
    return
  }
  mergeOpen.value = false
  await router.replace(`/people/${to}`)
}

async function move() {
  const ids = moving.value
  saving.value = true
  const failure = await remove(ids, 'move', target.value!)
  saving.value = false
  if (failure) {
    error.value = failure
    return
  }
  moveOpen.value = false
  browser.value?.clearSelection()
  browser.value?.say(t('people.moved', ids.length))
}

function selectionActions(ids: number[]): ExtraAction[] {
  return [
    {
      key: 'move',
      icon: 'fa-user-plus',
      text: t('people.move'),
      action: async () => {
        moving.value = ids
        target.value = 0
        error.value = ''
        moveOpen.value = true
        void loadPeople()
      },
    },
    {
      key: 'ignore',
      icon: 'fa-circle-minus',
      text: t('people.ignore'),
      action: async () => {
        const failure = await remove(ids, 'ignore')
        if (failure) throw new Error(failure)
      },
      done: t('people.ignored', ids.length),
    },
  ]
}
</script>

<template>
  <div v-if="failed" class="page">
    <AppPageHeader :title="t('people.title')" />
    <EmptyState icon="fa-circle-exclamation" :title="t('people.loadFailed')" danger>
      <template #actions>
        <v-btn :text="t('common.retry')" color="primary" @click="load" />
      </template>
    </EmptyState>
  </div>
  <PhotoBrowser v-else-if="person" ref="browser" mode="library" :extra-actions="selectionActions">
    <template #header>
      <AppPageHeader
        :title="personName(person)"
        :description="t('common.photos', person.photoCount)"
        keep-description
        :breadcrumbs="[{ title: t('people.title'), to: '/people' }]"
      >
        <template #actions>
          <v-menu>
            <template #activator="{ props }">
              <v-btn v-bind="props" icon="fa-ellipsis-vertical" variant="text" :aria-label="t('people.actions')" />
            </template>
            <v-list density="compact">
              <v-list-item :title="t('common.rename')" prepend-icon="fa-pen" @click="renameOpen = true" />
              <v-list-item :title="t('people.merge')" prepend-icon="fa-users" @click="openMerge" />
            </v-list>
          </v-menu>
        </template>
      </AppPageHeader>
    </template>
    <template #empty>
      <EmptyState icon="fa-users" :title="t('people.noPhotos')" />
    </template>
  </PhotoBrowser>

  <NameDialog v-model="renameOpen" :title="t('people.rename')" :label="t('common.name')" :action="t('common.rename')" :initial="person?.name" :save="rename" />
  <AppDialog v-model="mergeOpen" :title="t('people.merge')" :action="t('people.mergeAction')" :error="error" :loading="saving" :disabled="!target" @submit="merge">
    <AppFormGroup v-slot="field" :label="t('people.target')" required>
      <v-select v-bind="field" v-model="target" :items="others" :loading="loadingPeople" variant="outlined" />
    </AppFormGroup>
  </AppDialog>
  <AppDialog v-model="moveOpen" :title="t('people.move')" :action="t('people.moveAction')" :error="error" :loading="saving" @submit="move">
    <AppFormGroup v-slot="field" :label="t('people.target')" required>
      <v-select v-bind="field" v-model="target" :items="[{ title: t('people.new'), value: 0 }, ...others]" :loading="loadingPeople" variant="outlined" />
    </AppFormGroup>
  </AppDialog>
</template>
