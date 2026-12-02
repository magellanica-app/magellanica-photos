<script setup lang="ts">
// The header of a page as PatternFly lays it out: breadcrumbs to the pages
// above, the page title, a short description, and the page actions on the
// right. The title is the page's only h1.

import { computed } from 'vue'
import { useDisplay } from 'vuetify'

import { t } from '../i18n'

export interface Crumb {
  title: string
  to: string
}

const props = defineProps<{
  title: string
  description?: string
  // For a description that is a fact about the page, such as a count, and so
  // short enough to stay under the title on a phone.
  keepDescription?: boolean
  breadcrumbs?: Crumb[]
}>()

// On a phone an explanation takes much of the screen: it waits behind an "i"
// button beside the title.
const { xs } = useDisplay()
const folded = computed(() => xs.value && !props.keepDescription)
</script>

<template>
  <header class="page-header">
    <nav v-if="breadcrumbs?.length" :aria-label="t('pageHeader.breadcrumb')">
      <ol class="page-header__breadcrumbs">
        <li v-for="crumb in breadcrumbs" :key="crumb.to">
          <router-link :to="crumb.to">{{ crumb.title }}</router-link>
          <v-icon icon="fa-angle-right" size="x-small" class="page-header__divider" aria-hidden="true" />
        </li>
        <li aria-current="page">{{ title }}</li>
      </ol>
    </nav>
    <div class="page-header__main">
      <div class="page-header__text">
        <div class="page-header__title">
          <h1>{{ title }}</h1>
          <v-menu v-if="folded && (description || $slots.description)" location="bottom" :close-on-content-click="false">
            <template #activator="{ props: menu }">
              <v-btn v-bind="menu" icon="fa-circle-info" variant="text" density="comfortable" :aria-label="t('pageHeader.about')" />
            </template>
            <v-card class="page-header__info">
              <v-card-text>
                <slot name="description">{{ description }}</slot>
              </v-card-text>
            </v-card>
          </v-menu>
        </div>
        <p v-if="!folded && (description || $slots.description)" class="page-header__description">
          <slot name="description">{{ description }}</slot>
        </p>
      </div>
      <div v-if="$slots.actions" class="page-header__actions">
        <slot name="actions" />
      </div>
    </div>
  </header>
</template>

<style scoped>
@layer vuetify-overrides {
  /* PatternFly page sections: 16px above and below, 24px at the sides. */
  .page-header {
    padding: 16px 24px;
  }

  @media (max-width: 599.98px) {
    .page-header {
      padding: 16px;
    }
  }

  .page-header__breadcrumbs {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    margin: 0 0 16px;
    padding: 0;
    list-style: none;
    font-size: 0.875rem;
    line-height: 1.5;
  }

  .page-header__breadcrumbs li {
    display: inline-flex;
    align-items: center;
    min-width: 0;
    overflow-wrap: anywhere;
  }

  .page-header__divider {
    margin: 0 8px;
    color: rgba(var(--v-theme-on-surface), var(--v-medium-emphasis-opacity));
  }

  /* The row is as tall as a control, so that actions shown only some of the
     time do not change the height of the header. */
  .page-header__main {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 16px;
    min-height: 40px;
  }

  .page-header__text {
    flex: 1 1 240px;
    min-width: 0;
  }

  .page-header__text h1 {
    overflow-wrap: anywhere;
  }

  .page-header__title {
    display: flex;
    align-items: center;
    gap: 4px;
  }

  .page-header__info {
    max-width: min(360px, calc(100vw - 32px));
  }

  .page-header__description {
    margin: 8px 0 0;
  }

  .page-header__actions {
    display: flex;
    flex: none;
    align-items: center;
    gap: 8px;
  }
}
</style>
