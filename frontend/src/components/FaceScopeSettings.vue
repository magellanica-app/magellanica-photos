<script setup lang="ts">
import { onMounted, ref, shallowRef } from 'vue'

import { api, type Album } from '../api/client'
import type { components } from '../api/schema'
import { t } from '../i18n'
import { apiError } from '../i18n/apiErrors'
import AppAutocomplete from './AppAutocomplete.vue'
import AppFormGroup from './AppFormGroup.vue'

// Where the user wants faces found. Each change is saved at once, as in the rest of the profile.
const scope = ref<components['schemas']['FaceScope']>()
const albums = shallowRef<Album[]>([])
const saving = ref(false)
const error = ref('')

onMounted(async () => {
  const [chosen, own] = await Promise.all([api.GET('/people/scope'), api.GET('/albums')]).catch(() => [])
  if (!chosen?.data || !own?.data) {
    error.value = t('faceScope.loadFailed')
    return
  }
  albums.value = own.data
  scope.value = chosen.data
})

async function save(body: components['schemas']['FaceScope']) {
  const before = scope.value
  scope.value = body
  saving.value = true
  error.value = ''
  try {
    const { data, error: failure } = await api.PUT('/people/scope', { body })
    if (!data) {
      scope.value = before
      error.value = apiError(failure, t('profile.saveFailed'))
    }
  } catch {
    scope.value = before
    error.value = t('profile.saveFailed')
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <div>
    <v-alert v-if="error" type="error" density="compact" class="mb-4" :title="error" />
    <template v-if="scope">
      <AppFormGroup v-slot="field" :label="t('faceScope.where')">
        <div>
          <v-btn-toggle
            v-bind="field"
            :model-value="scope.albumsOnly"
            :disabled="saving"
            mandatory
            variant="outlined"
            color="primary"
            role="group"
            :aria-label="t('faceScope.where')"
            @update:model-value="save({ albumsOnly: $event, albums: scope!.albums })"
          >
            <v-btn :value="false" :text="t('faceScope.everywhere')" />
            <v-btn :value="true" :text="t('faceScope.albumsOnly')" />
          </v-btn-toggle>
        </div>
      </AppFormGroup>
      <template v-if="scope.albumsOnly">
        <AppFormGroup v-slot="field" :label="t('faceScope.albums')">
          <AppAutocomplete
            v-bind="field"
            :model-value="scope.albums"
            :items="albums"
            item-title="name"
            item-value="id"
            :disabled="saving"
            multiple
            hide-details
            class="chosen"
            @update:model-value="save({ albumsOnly: true, albums: $event as number[] })"
          />
        </AppFormGroup>
        <div v-if="!scope.albums.length" class="mb-2">{{ t('faceScope.noAlbums') }}</div>
        <div class="text-medium-emphasis">{{ t('faceScope.hint') }}</div>
      </template>
    </template>
  </div>
</template>

<style scoped>
.chosen {
  max-width: 480px;
}
</style>
