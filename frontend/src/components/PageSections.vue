<script setup lang="ts">
// Navigation among the sections of a long page, as PatternFly's jump links: a
// list on the right of the content, which follows the scrolling. Where the page
// is too narrow for it, a "Sections" button that stays at the top opens the list.
import { nextTick, onBeforeUnmount, onMounted, ref, useTemplateRef, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'

import { t } from '../i18n'

export interface Section {
  // The id of the element the section starts with.
  id: string
  title: string
}

// Only the sections the page shows now.
const props = defineProps<{ sections: Section[] }>()

const route = useRoute()
const router = useRouter()
const root = useTemplateRef('root')
const bar = useTemplateRef('bar')
const active = ref('')
// The section last jumped to: near the end of the page it cannot reach the top,
// and stays marked while it is on the screen.
let picked = ''
let page: HTMLElement | null = null
let settle: ResizeObserver | null = null

const element = (id: string) => (id ? (root.value?.querySelector<HTMLElement>(`#${CSS.escape(id)}`) ?? null) : null)

// The room the sticky button takes over the content.
const covered = () => (bar.value && getComputedStyle(bar.value).display !== 'none' ? bar.value.offsetHeight : 0)

function update() {
  if (!page) return
  const box = page.getBoundingClientRect()
  const shown = props.sections.filter((section) => element(section.id))
  const atEnd = page.scrollTop > 0 && page.scrollTop + page.clientHeight >= page.scrollHeight - 2
  if (atEnd) {
    const target = element(picked)
    const targetTop = target?.getBoundingClientRect().top
    const visible = targetTop !== undefined && targetTop >= box.top && targetTop < box.bottom
    active.value = visible ? picked : (shown.at(-1)?.id ?? '')
    return
  }
  const line = box.top + covered() + 48
  const passed = shown.filter((section) => element(section.id)!.getBoundingClientRect().top <= line)
  active.value = (passed.at(-1) ?? shown[0])?.id ?? ''
}

function scrollTo(id: string) {
  const target = element(id)
  if (!page || !target) return false
  page.scrollTop += target.getBoundingClientRect().top - page.getBoundingClientRect().top - covered() - 16
  update()
  return true
}

function jump(id: string) {
  release()
  picked = id
  scrollTo(id)
  void router.replace({ query: route.query, hash: `#${id}` })
}

// The content of a page arrives in pieces: an address with a section keeps it in
// place until the user does something, or the page has had time to load.
function release() {
  settle?.disconnect()
  settle = null
}

let timer = 0

function hold(id: string) {
  picked = id
  settle = new ResizeObserver(() => scrollTo(id))
  settle.observe(root.value!)
  timer = window.setTimeout(release, 5000)
}

const userEvents = ['wheel', 'touchstart', 'pointerdown', 'keydown'] as const
// Scrolling by hand also forgets the section jumped to; a click on another one
// comes after its own pointerdown.
function takeOver() {
  release()
  picked = ''
}
let resize: ResizeObserver | null = null

onMounted(() => {
  page = root.value!.closest<HTMLElement>('.page')
  page?.addEventListener('scroll', update, { passive: true })
  for (const name of userEvents) page?.addEventListener(name, takeOver, { passive: true })
  resize = new ResizeObserver(update)
  resize.observe(root.value!)
  if (route.hash) hold(route.hash.slice(1))
})

watch(
  () => props.sections,
  () => void nextTick(update),
)

onBeforeUnmount(() => {
  window.clearTimeout(timer)
  release()
  resize?.disconnect()
  page?.removeEventListener('scroll', update)
  for (const name of userEvents) page?.removeEventListener(name, takeOver)
})
</script>

<template>
  <div ref="root" class="sections">
    <div class="sections__layout">
      <div ref="bar" class="sections__bar">
        <v-menu location="bottom end">
          <template #activator="{ props: menu }">
            <v-btn v-bind="menu" variant="elevated" color="surface-light" prepend-icon="fa-list-ul" :text="t('pageHeader.sections')" />
          </template>
          <v-list density="compact">
            <v-list-item v-for="section in sections" :key="section.id" :title="section.title" :active="active === section.id" @click="jump(section.id)" />
          </v-list>
        </v-menu>
      </div>
      <nav class="sections__nav" :aria-label="t('pageHeader.sections')">
        <v-list nav density="compact" bg-color="transparent">
          <v-list-item
            v-for="section in sections"
            :key="section.id"
            :href="`#${section.id}`"
            :title="section.title"
            :active="active === section.id"
            :aria-current="active === section.id ? 'location' : undefined"
            color="primary"
            @click.prevent="jump(section.id)"
          />
        </v-list>
      </nav>
      <div class="sections__content">
        <slot />
      </div>
    </div>
  </div>
</template>

<style scoped>
/* The layout follows the width of the page, which the menu on the left changes. */
.sections {
  container-type: inline-size;
}

.sections__content {
  max-width: var(--sections-width, 768px);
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
    flex: 0 1 var(--sections-width, 768px);
    min-width: 0;
  }

  .sections__nav {
    position: sticky;
    top: 16px;
    display: block;
    flex: none;
    order: 2;
    width: 220px;
    max-height: calc(100dvh - 120px);
    overflow-y: auto;
  }

  .sections__nav :deep(.v-list-item-title) {
    white-space: normal;
  }
}
</style>
