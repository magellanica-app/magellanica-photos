<script setup lang="ts">
import { computed, ref, useTemplateRef, watch } from 'vue'
import { useRoute } from 'vue-router'

import { t } from '../i18n'
import { useSettingsSection } from '../lib/settings'
import { useAuthStore } from '../stores/auth'
import AppPageHeader from './AppPageHeader.vue'
import SettingsLinks from './SettingsLinks.vue'

const section = useSettingsSection()
const route = useRoute()
const auth = useAuthStore()
const page = useTemplateRef('page')
const menu = ref(false)
const admin = computed(() => route.path === '/admin')
const breadcrumbs = computed(() => [
  admin.value ? { title: t('admin.title'), to: '/admin' } : { title: t('nav.profile'), to: '/profile' },
])
const account = computed(() => auth.user && !admin.value
  ? auth.user.login + ' · ' + (auth.isAdmin ? t('roles.admin') : t('roles.user'))
  : undefined)
// An administration section may say something of its own; the profile says who is signed in.
const description = computed(() => admin.value ? (section.value as { description?: string }).description : account.value)

watch(() => section.value.id, () => {
  if (page.value) page.value.scrollTop = 0
}, { flush: 'post' })
</script>

<template>
  <div class="settings-page">
    <div ref="page" class="page">
      <div class="page-section">
        <div class="sections">
          <div class="sections__layout">
            <div class="sections__bar">
              <v-menu v-model="menu" location="bottom end" :close-on-content-click="false" max-width="calc(100vw - 32px)" max-height="75dvh">
                <template #activator="{ props: activator }">
                  <v-btn v-bind="activator" variant="elevated" color="surface-light" prepend-icon="fa-list-ul" :text="t('pageHeader.sections')" />
                </template>
                <v-card class="menu-links">
                  <SettingsLinks @select="menu = false" />
                </v-card>
              </v-menu>
            </div>
            <SettingsLinks class="sections__nav" />
            <div class="sections__content">
              <AppPageHeader :title="section.title" :breadcrumbs="breadcrumbs" :description="description" :keep-description="!admin" class="px-0" />
              <slot />
            </div>
          </div>
        </div>
      </div>
    </div>
    <footer v-if="$slots.footer"><slot name="footer" /></footer>
  </div>
</template>

<style scoped>
.settings-page {
  display: flex;
  flex-direction: column;
  height: 100%;
}

.page {
  flex: 1;
  min-height: 0;
}

@media (min-width: 600px) {
  .page {
    scrollbar-gutter: stable;
  }
}

footer:not(:empty) {
  padding: 12px 24px calc(12px + env(safe-area-inset-bottom));
  background: rgb(var(--v-theme-surface));
  border-top: 1px solid rgb(var(--v-border-color));
}

@media (max-width: 599.98px) {
  footer:not(:empty) {
    padding-inline: 16px;
  }
}

.menu-links {
  overflow-y: auto;
  width: min(320px, calc(100vw - 32px));
  padding: 16px;
}

.settings-page :deep(.settings-card) {
  min-width: 0;
  padding: clamp(16px, 3cqi, 24px);
  border: 1px solid rgb(var(--v-border-color));
  background: rgb(var(--v-theme-surface));
  border-radius: var(--radius-medium);
  margin-bottom: 16px;
}

@container (max-width: 440px) {
  .settings-page :deep(.v-btn-toggle) {
    max-width: 100%;
    height: auto;
  }

  .settings-page :deep(.v-btn-toggle .v-btn) {
    min-width: 0;
    min-height: 36px;
    padding: 4px 6px;
    white-space: normal;
    overflow-wrap: anywhere;
  }
}

/* The layout follows the width of the page, which the menu on the left changes. */
.sections {
  container-type: inline-size;
}

.sections__content {
  max-width: 800px;
}

/* The bar is as wide as the page, but only its button takes clicks. */
.sections__bar {
  position: sticky;
  z-index: 2;
  top: 0;
  display: flex;
  justify-content: flex-end;
  padding: 8px 0;
  pointer-events: none;
}

.sections__bar > * {
  pointer-events: auto;
}

.sections__nav {
  display: none;
}

@container (min-width: 840px) {
  .sections__layout {
    display: flex;
    align-items: flex-start;
    gap: 32px;
  }

  .sections__bar {
    display: none;
  }

  .sections__content {
    flex: 0 1 800px;
    min-width: 0;
  }

  /* The margin equals the sticky offset: sticking alone cannot push down a
     list that has grown as tall as the page, as search results can. */
  .sections__nav {
    position: sticky;
    top: 16px;
    margin-top: 16px;
    display: block;
    flex: none;
    order: 2;
    width: 244px;
    max-height: calc(100dvh - 186px);
    padding: 4px;
    overflow-y: auto;
  }
}
</style>
