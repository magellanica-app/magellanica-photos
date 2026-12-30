<script setup lang="ts">
import { computed, inject, onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useDisplay } from 'vuetify'

import { api, type MediaKind, type NameCount } from '../api/client'
import AppAutocomplete from '../components/AppAutocomplete.vue'
import EmptyState from '../components/EmptyState.vue'
import MemoriesStrip from '../components/MemoriesStrip.vue'
import FilterChips, { type FilterGroup } from '../components/FilterChips.vue'
import PhotoBrowser from '../components/PhotoBrowser.vue'
import UploadDropZone from '../components/UploadDropZone.vue'
import { formatDate, t } from '../i18n'
import { apiError } from '../i18n/apiErrors'
import { useAppearanceStore } from '../stores/appearance'
import { useAuthStore } from '../stores/auth'
import { listFilters, usePhotosStore, type PhotoQuery } from '../stores/photos'
import { useTagsStore } from '../stores/tags'
import { pickUploadsKey, useUploadsStore } from '../stores/uploads'

const route = useRoute()
const router = useRouter()
const pickUploads = inject(pickUploadsKey, () => {})
const auth = useAuthStore()
const appearance = useAppearanceStore()
const photos = usePhotosStore()
const tags = useTagsStore()
const uploads = useUploadsStore()

const browser = ref<InstanceType<typeof PhotoBrowser> | null>(null)

// Whether the timeline shows other users' photos the user can see next to the
// user's own. It is a setting of the user rather than a filter in the address,
// so that it stays as chosen on every device.
const withShared = computed(() => auth.user?.timelineIncludesShared ?? true)
const savingScope = ref(false)

async function setWithShared(value: boolean) {
  if (value === withShared.value) {
    return
  }
  savingScope.value = true
  const { data, error } = await api.PATCH('/me', { body: { timelineIncludesShared: value } })
  savingScope.value = false
  if (data) {
    auth.user = data
  } else {
    browser.value?.say(apiError(error, t('profile.saveFailed')), 'error')
  }
}

// The toolbar is one row: all filters but the file name are in a panel behind a button. A phone
// keeps the order there too.
const { xs } = useDisplay()

// The types, cameras, lenses and library folders of the photos the other filters keep, with how many photos each would add.
const kindList = shallowRef<NameCount[]>([])
const cameraList = shallowRef<NameCount[]>([])
const lensList = shallowRef<NameCount[]>([])
const folderList = shallowRef<NameCount[]>([])

// The order the types are offered in, rather than the server's alphabetical one.
const kindOrder: MediaKind[] = ['photo', 'motion', 'video', 'raw']
function isKind(name: string): name is MediaKind {
  return (kindOrder as string[]).includes(name)
}

// The address holds the filters, so that they survive a reload and a tag page can link to them.
function queryList(key: string) {
  const value = route.query[key]
  const list = Array.isArray(value) ? value : value ? [value] : []
  return list.filter((item): item is string => typeof item === 'string')
}
const tagIds = computed(() => queryList('tag').map(Number).filter((id) => Number.isInteger(id)))
const cameras = computed(() => queryList('camera'))
const lenses = computed(() => queryList('lens'))
const folders = computed(() => queryList('folder'))
const kinds = computed(() => queryList('kind').filter(isKind))
const nameFilter = computed(() => (typeof route.query.name === 'string' ? route.query.name : ''))
const added = computed(() => route.query.sort === 'added')

// The name field is applied once typing pauses, rather than at every letter.
const nameText = ref(nameFilter.value)
let nameTimer = 0
// The name last put in the address from the field, whose arrival must not undo later typing.
let typed = nameFilter.value
watch(nameFilter, (value) => {
  if (value !== typed) {
    clearTimeout(nameTimer)
    nameText.value = typed = value
  }
})
function typeName(value: string | null) {
  nameText.value = value ?? ''
  clearTimeout(nameTimer)
  nameTimer = window.setTimeout(() => {
    typed = nameText.value
    setFilter({ name: typed })
  }, 400)
}
onBeforeUnmount(() => clearTimeout(nameTimer))

const fromDate = computed(() => (typeof route.query.from === 'string' ? route.query.from : ''))
const toDate = computed(() => (typeof route.query.to === 'string' ? route.query.to : ''))
const dateFields = computed(() => [
  { key: 'from', label: t('timeline.from'), value: fromDate.value },
  { key: 'to', label: t('timeline.to'), value: toDate.value },
])
// How many choices the panel holds, for its button. A range of dates is one.
const panelCount = computed(
  () => tagIds.value.length + kinds.value.length + cameras.value.length + lenses.value.length + folders.value.length + (fromDate.value || toDate.value ? 1 : 0),
)
const filtered = computed(() => panelCount.value > 0 || Boolean(nameFilter.value))

const years = computed(() => {
  const year = new Date().getFullYear()
  return [
    { year, label: t('timeline.thisYear') },
    { year: year - 1, label: t('timeline.lastYear') },
  ]
})

function setYear(year: number) {
  setFilter({ from: `${year}-01-01`, to: `${year}-12-31` })
}

const orders = computed(() => [
  { value: 'taken' as const, title: t('timeline.byTaken') },
  { value: 'added' as const, title: t('timeline.byAdded') },
])

interface FilterChange {
  tag?: number[]
  camera?: string[]
  lens?: string[]
  folder?: string[]
  kind?: string[]
  from?: string | null
  to?: string | null
  name?: string
  sort?: 'taken' | 'added'
}

function setFilter(change: FilterChange) {
  const next = { tag: tagIds.value, kind: kinds.value as string[], camera: cameras.value, lens: lenses.value, folder: folders.value, from: fromDate.value, to: toDate.value, name: nameFilter.value, sort: added.value ? 'added' : 'taken', ...change }
  void router.replace({
    query: {
      ...(next.tag.length > 0 ? { tag: next.tag.map(String) } : {}),
      ...(next.kind.length > 0 ? { kind: next.kind } : {}),
      ...(next.camera.length > 0 ? { camera: next.camera } : {}),
      ...(next.lens.length > 0 ? { lens: next.lens } : {}),
      ...(next.folder.length > 0 ? { folder: next.folder } : {}),
      ...(next.from ? { from: next.from } : {}),
      ...(next.to ? { to: next.to } : {}),
      ...(next.name ? { name: next.name } : {}),
      ...(next.sort === 'added' ? { sort: next.sort } : {}),
    },
  })
}

// A chosen name the other filters leave no photos stays at the top of its list, so that it can be removed.
function withChosen(items: NameCount[], chosen: string[]) {
  const missing = chosen.filter((name) => !items.some((item) => item.name === name))
  if (missing.length === 0) {
    return items
  }
  return [...missing.map((name) => ({ name, count: 0 })), ...items]
}

function kindTitle(name: string) {
  return isKind(name) ? t(`timeline.kind.${name}`) : name
}

// The filters with a count for each choice. A camera, a lens or a folder is its own title; a type is translated.
const cameraFields = computed(() => [
  {
    key: 'kind',
    label: t('timeline.anyKind'),
    counted: t('timeline.kinds'),
    items: withChosen(kindList.value, kinds.value)
      .map((item) => ({ ...item, title: kindTitle(item.name) }))
      .sort((a, b) => kindOrder.indexOf(a.name as MediaKind) - kindOrder.indexOf(b.name as MediaKind)),
    value: kinds.value as string[],
  },
  {
    key: 'camera',
    label: t('timeline.anyCamera'),
    counted: t('timeline.cameras'),
    items: withChosen(cameraList.value, cameras.value).map((item) => ({ ...item, title: item.name })),
    value: cameras.value,
  },
  {
    key: 'lens',
    label: t('timeline.anyLens'),
    counted: t('timeline.lenses'),
    items: withChosen(lensList.value, lenses.value).map((item) => ({ ...item, title: item.name })),
    value: lenses.value,
  },
  // Most users have no library folders.
  ...(folderList.value.length > 0 || folders.value.length > 0
    ? [
        {
          key: 'folder',
          label: t('timeline.anyFolder'),
          counted: t('timeline.folders'),
          items: withChosen(folderList.value, folders.value).map((item) => ({ ...item, title: item.name })),
          value: folders.value,
        },
      ]
    : []),
])

// The address keeps a day as YYYY-MM-DD; the date fields work with Date.
function asDate(day: string) {
  const date = new Date(`${day}T00:00:00`)
  return Number.isNaN(date.getTime()) ? null : date
}

function asDay(value: unknown) {
  if (!(value instanceof Date) || Number.isNaN(value.getTime())) {
    return null
  }
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${value.getFullYear()}-${pad(value.getMonth() + 1)}-${pad(value.getDate())}`
}

function dayTitle(date: string) {
  const day = new Date(`${date}T00:00:00`)
  // Written as the date fields write it, with two-digit days and months.
  return Number.isNaN(day.getTime()) ? date : formatDate(day)
}

// Clearing the filters keeps the order.
function clearFilters() {
  clearTimeout(nameTimer)
  nameText.value = typed = ''
  void router.replace({ query: added.value ? { sort: 'added' } : {} })
}

// A range of dates as one chip, a whole year by its number.
function dateTitle(from: string, to: string) {
  if (from && to) {
    const year = from.slice(0, 4)
    return from === `${year}-01-01` && to === `${year}-12-31` ? year : `${dayTitle(from)} – ${dayTitle(to)}`
  }
  return from ? t('timeline.fromDay', { day: dayTitle(from) }) : t('timeline.toDay', { day: dayTitle(to) })
}

// The filters in use, as chip groups under the toolbar.
const filterGroups = computed<FilterGroup[]>(() => [
  { key: 'name', label: t('timeline.fileName'), chips: nameFilter.value ? [{ value: 'name', title: nameFilter.value }] : [] },
  {
    key: 'tag',
    label: t('browser.tags'),
    chips: tagIds.value.map((id) => ({ value: String(id), title: tags.tags.find((tag) => tag.id === id)?.name ?? `#${id}` })),
  },
  { key: 'kind', label: t('timeline.kinds'), chips: kinds.value.map((name) => ({ value: name, title: kindTitle(name) })) },
  { key: 'camera', label: t('timeline.cameras'), chips: cameras.value.map((name) => ({ value: name, title: name })) },
  { key: 'lens', label: t('timeline.lenses'), chips: lenses.value.map((name) => ({ value: name, title: name })) },
  { key: 'folder', label: t('timeline.folders'), chips: folders.value.map((name) => ({ value: name, title: name })) },
  {
    key: 'date',
    label: t('timeline.date'),
    chips: fromDate.value || toDate.value ? [{ value: 'date', title: dateTitle(fromDate.value, toDate.value) }] : [],
  },
])

function removeChip(key: string, value: string) {
  if (key === 'name') {
    setFilter({ name: '' })
  } else if (key === 'tag') {
    setFilter({ tag: tagIds.value.filter((id) => String(id) !== value) })
  } else if (key === 'kind') {
    setFilter({ kind: kinds.value.filter((name) => name !== value) })
  } else if (key === 'camera') {
    setFilter({ camera: cameras.value.filter((name) => name !== value) })
  } else if (key === 'lens') {
    setFilter({ lens: lenses.value.filter((name) => name !== value) })
  } else if (key === 'folder') {
    setFilter({ folder: folders.value.filter((name) => name !== value) })
  } else {
    setFilter({ from: null, to: null })
  }
}

function clearGroup(key: string) {
  setFilter(key === 'date' ? { from: null, to: null } : key === 'name' ? { name: '' } : { [key]: [] })
}

function photoCount(item: NameCount) {
  return { subtitle: t('common.photos', item.count) }
}

// Counts the request of the latest filters, so that an earlier answer arriving late is dropped.
let camerasRequest = 0

async function loadCameras(query: PhotoQuery) {
  const request = ++camerasRequest
  const { data } = await api.GET('/photos/cameras', { params: { query: { ...listFilters(query), from: query.from, to: query.to } } })
  if (data && request === camerasRequest) {
    kindList.value = data.kinds
    cameraList.value = data.cameras
    lensList.value = data.lenses
    folderList.value = data.folders
  }
}

// Uploads and processing change the counts after the lists were loaded, so a list opened again asks anew.
function onFieldMenu(open: boolean) {
  if (open) {
    void loadCameras(currentQuery())
  }
}

// The start of a day in the browser's time zone. The end of a range is exclusive, so it takes the next day.
function dayStart(date: string, addDays = 0) {
  const day = new Date(`${date}T00:00:00`)
  if (Number.isNaN(day.getTime())) {
    return undefined
  }
  day.setDate(day.getDate() + addDays)
  return day.toISOString()
}

function currentQuery(): PhotoQuery {
  return {
    withShared: withShared.value,
    tags: tagIds.value,
    cameras: cameras.value,
    lenses: lenses.value,
    folders: folders.value,
    kinds: kinds.value,
    name: nameFilter.value,
    added: added.value,
    from: fromDate.value ? dayStart(fromDate.value) : undefined,
    to: toDate.value ? dayStart(toDate.value, 1) : undefined,
  }
}

onMounted(() => {
  void tags.load()
  const query = currentQuery()
  void loadCameras(query)
  void photos.open(query)
})

watch(
  [() => route.query, withShared],
  () => {
    const query = currentQuery()
    void loadCameras(query)
    void photos.open(query)
  },
)

function onTagged() {
  if (tagIds.value.length > 0) {
    void loadCameras(currentQuery())
    void photos.reload()
  }
}

</script>

<template>
  <UploadDropZone :hint="t('timeline.drop')" @files="(chosen) => uploads.add(chosen.files, null, chosen.skipped)">
    <PhotoBrowser ref="browser" mode="library" :view="appearance.timelineView" @tagged="onTagged">
      <template #header>
        <MemoriesStrip v-if="!filtered && !added" />
      </template>
      <template #toolbar>
        <div class="filters">
          <v-btn-toggle
            :model-value="withShared ? 'all' : 'mine'"
            mandatory
            :disabled="savingScope"
            class="scope"
            @update:model-value="setWithShared($event === 'all')"
          >
            <v-btn v-if="xs" value="mine" icon="fa-user" :aria-label="t('timeline.mine')" />
            <v-btn v-else value="mine" :text="t('timeline.mine')" />
            <v-btn v-if="xs" value="all" icon="fa-users" :aria-label="t('timeline.all')" />
            <v-btn v-else value="all" :text="t('timeline.all')" />
          </v-btn-toggle>
          <v-text-field
            :model-value="nameText"
            :placeholder="t('timeline.fileName')"
            :aria-label="t('timeline.fileName')"
            prepend-inner-icon="fa-magnifying-glass"
            density="compact"
            hide-details
            clearable
            class="name-filter"
            @update:model-value="typeName"
          />
          <v-menu :close-on-content-click="false">
            <template #activator="{ props: menu }">
              <v-btn
                v-if="xs"
                v-bind="menu"
                icon="fa-filter"
                :color="panelCount > 0 || added ? 'primary' : undefined"
                variant="text"
                :aria-label="t('timeline.filtersButton')"
              />
              <v-btn v-else v-bind="menu" variant="outlined" prepend-icon="fa-filter" append-icon="fa-caret-down" class="tool">
                {{ t('timeline.filtersButton') }}
                <span v-if="panelCount > 0" class="count">{{ panelCount }}</span>
              </v-btn>
            </template>
            <v-card class="filter-menu">
              <v-btn-toggle
                v-if="xs"
                :model-value="added ? 'added' : 'taken'"
                mandatory
                class="wide"
                :aria-label="t('timeline.order')"
                @update:model-value="setFilter({ sort: $event === 'added' ? 'added' : 'taken' })"
              >
                <v-btn v-for="order in orders" :key="order.value" :value="order.value" :text="order.title" />
              </v-btn-toggle>
              <AppAutocomplete
                :model-value="tagIds"
                :items="tags.tags"
                item-title="name"
                item-value="id"
                :placeholder="t('timeline.anyTag')"
                :aria-label="t('timeline.anyTag')"
                :counted="t('browser.tags')"
                density="compact"
                hide-details
                multiple
                @update:model-value="setFilter({ tag: $event })"
              />
              <AppAutocomplete
                v-for="field in cameraFields"
                :key="field.key"
                :model-value="field.value"
                :items="field.items"
                item-title="title"
                item-value="name"
                :item-props="photoCount"
                :placeholder="field.label"
                :aria-label="field.label"
                :counted="field.counted"
                density="compact"
                hide-details
                multiple
                @update:menu="onFieldMenu"
                @update:model-value="setFilter({ [field.key]: $event })"
              />
              <v-date-input
                v-for="field in dateFields"
                :key="field.key"
                :model-value="asDate(field.value)"
                :prefix="field.label"
                :aria-label="field.label"
                persistent-placeholder
                prepend-icon=""
                append-inner-icon="fa-regular-calendar-days"
                density="compact"
                hide-details
                @update:model-value="setFilter({ [field.key]: asDay($event) })"
              />
              <div class="wide years">
                <v-btn v-for="item in years" :key="item.year" :text="item.label" variant="text" color="primary" @click="setYear(item.year)" />
              </div>
            </v-card>
          </v-menu>
          <v-menu v-if="!xs">
            <template #activator="{ props: menu }">
              <v-btn v-bind="menu" variant="outlined" append-icon="fa-caret-down" class="tool order" :aria-label="t('timeline.order')">
                {{ added ? t('timeline.byAdded') : t('timeline.byTaken') }}
              </v-btn>
            </template>
            <v-list density="compact">
              <v-list-item
                v-for="order in orders"
                :key="order.value"
                :title="order.title"
                :active="(order.value === 'added') === added"
                @click="setFilter({ sort: order.value })"
              />
            </v-list>
          </v-menu>
          <!-- A phone has room for one button, which switches to the other view. -->
          <v-btn
            v-if="xs"
            :icon="appearance.timelineView === 'grid' ? 'fa-list-ul' : 'fa-table-cells-large'"
            variant="text"
            :aria-label="appearance.timelineView === 'grid' ? t('list.showList') : t('list.showGrid')"
            @click="appearance.timelineView = appearance.timelineView === 'grid' ? 'list' : 'grid'"
          />
          <v-btn-toggle v-else v-model="appearance.timelineView" mandatory class="view" :aria-label="t('list.view')">
            <v-btn value="grid" icon="fa-table-cells-large" :aria-label="t('list.grid')" :title="t('list.grid')" />
            <v-btn value="list" icon="fa-list-ul" :aria-label="t('list.list')" :title="t('list.list')" />
          </v-btn-toggle>
        </div>
      </template>
      <template #below-toolbar>
        <FilterChips :groups="filterGroups" @remove="removeChip" @clear="clearGroup" @clear-all="clearFilters()" />
      </template>
      <template #empty>
        <EmptyState v-if="filtered" icon="fa-magnifying-glass" :title="t('timeline.noMatch')" :text="t('timeline.noMatchText')">
          <template #actions>
            <v-btn :text="t('filters.clearAll')" variant="text" color="primary" @click="clearFilters()" />
          </template>
        </EmptyState>
        <EmptyState v-else icon="fa-images" :title="t('timeline.none')" :text="t('timeline.noneText')">
          <template #actions>
            <v-btn :text="t('timeline.upload')" color="primary" prepend-icon="fa-upload" @click="pickUploads" />
          </template>
        </EmptyState>
      </template>
    </PhotoBrowser>
  </UploadDropZone>
</template>

<style scoped>
.filters {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  /* The sides match the page sections and the photo grid below. */
  padding: 16px 24px 8px;
}

.scope,
.view {
  flex: none;
}

/* The buttons are as tall as the compact fields beside them. */
.filters .scope,
.filters .view,
.filters .tool {
  height: 40px;
}

.view .v-btn {
  min-width: 44px;
}

/* Wide enough for a camera's file name, and narrower before the row wraps: a
   wrapping row places items by their basis, so the basis is the least width. */
.name-filter {
  flex: 1 1 160px;
  max-width: 320px;
  min-width: 0;
}

.order {
  margin-inline-start: auto;
}

/* The PatternFly badge: a pill with the number. */
.count {
  min-width: 2em;
  margin-inline-start: 8px;
  padding: 0 8px;
  border-radius: 999px;
  background: rgb(var(--v-theme-primary));
  color: rgb(var(--v-theme-on-primary));
  font-size: 0.75rem;
  line-height: 1.5;
}

.filter-menu {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 8px;
  width: min(560px, calc(100vw - 24px));
  padding: 12px;
}

.wide {
  grid-column: 1 / -1;
}

.years {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

@media (max-width: 599.98px) {
  .filters {
    flex-wrap: nowrap;
    gap: 4px;
    padding-inline: 16px;
  }

  .name-filter {
    flex: 1 1 0;
  }

  .filter-menu {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
