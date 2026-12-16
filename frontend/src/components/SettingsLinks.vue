<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRoute } from 'vue-router'

import { t } from '../i18n'
import { adminSections, profileSections, useSettingsSection } from '../lib/settings'
import { useAuthStore } from '../stores/auth'

const emit = defineEmits<{ select: [] }>()
const route = useRoute()
const auth = useAuthStore()
const current = useSettingsSection()
const query = ref<string | null>('')

function normalize(text: string) {
  return text.toLowerCase().replaceAll('ё', 'е')
}

const groups = computed(() => {
  const words = normalize((query.value ?? '').trim()).split(/\s+/).filter(Boolean)
  const pages = [{ path: '/profile', title: t('nav.profile'), sections: profileSections.value }]
  if (auth.isAdmin) pages.push({ path: '/admin', title: t('admin.title'), sections: adminSections.value })
  const results = new Map<string, { id: string; icon: string; title: string; path: string }[]>()
  for (const page of pages) {
    if (!words.length && page.path !== route.path) continue
    for (const section of page.sections) {
      const label = words.length ? page.title : section.group
      const text = normalize([page.title, section.title, section.group, ...section.terms].join(' '))
      if (!words.every((word) => text.includes(word))) continue
      const links = results.get(label) ?? []
      links.push({ ...section, path: page.path })
      results.set(label, links)
    }
  }
  return [...results.entries()]
})

function select() {
  query.value = ''
  emit('select')
}
</script>

<template>
  <nav :aria-label="t('pageHeader.sections')" class="settings-links">
    <v-text-field
      v-model="query"
      :aria-label="t('settings.search')"
      :placeholder="t('settings.search')"
      prepend-inner-icon="fa-magnifying-glass"
      density="compact"
      variant="outlined"
      hide-details
      clearable
    />
    <div v-if="!groups.length" class="mt-4 text-medium-emphasis">{{ t('settings.empty') }}</div>
    <v-list v-for="[label, links] in groups" :key="label" nav density="compact" bg-color="transparent" class="px-0 pb-0">
      <v-list-subheader>{{ label }}</v-list-subheader>
      <v-list-item
        v-for="link in links"
        :key="link.id"
        :to="{ path: link.path, hash: '#' + link.id }"
        :title="link.title"
        :prepend-icon="link.icon"
        :active="current.id === link.id"
        :aria-current="current.id === link.id ? 'page' : undefined"
        color="primary"
        @click="select"
      />
    </v-list>
  </nav>
</template>

<style scoped>
.settings-links :deep(.v-list-item-title) {
  white-space: normal;
}

.settings-links :deep(.v-list-item__prepend .v-list-item__spacer) {
  width: 12px;
}

.settings-links :deep(.v-list-subheader) {
  font-weight: 600;
}
</style>
