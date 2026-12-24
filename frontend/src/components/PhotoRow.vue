<script setup lang="ts">
import { computed } from 'vue'

import { isVideo, type Photo } from '../api/client'
import { formatBytes, intlLocale, t } from '../i18n'
import { formatDuration } from '../lib/duration'
import { aperture, cameraName, exposureTime, placeText } from '../lib/photoText'

// The details of a photo in a row of the list: a cell for each column, or on a
// phone, lines beside the thumbnail.
const props = defineProps<{ photo: Photo; compact: boolean; shared?: boolean; withYear: boolean; openable: boolean }>()
const emit = defineEmits<{ open: [event: MouseEvent] }>()

const taken = computed(() => {
  if (!props.photo.takenAt) {
    return ''
  }
  // Under a month of taking, the day is enough; a list by date added needs the
  // whole date, written short to fit the column.
  return new Date(props.photo.takenAt).toLocaleString(intlLocale.value, {
    day: 'numeric',
    month: props.withYear ? '2-digit' : 'short',
    year: props.withYear ? '2-digit' : undefined,
    hour: '2-digit',
    minute: '2-digit',
  })
})
const camera = computed(() => (props.photo.camera && cameraName(props.photo.camera)) || '')
const lens = computed(() => props.photo.camera?.lens ?? '')
// A video's length takes the place of the exposure.
const settings = computed(() => {
  if (isVideo(props.photo)) {
    return props.photo.duration === null ? '' : formatDuration(props.photo.duration)
  }
  const c = props.photo.camera
  return [c?.fNumber && aperture(c.fNumber), c?.exposureTime && exposureTime(c.exposureTime), c?.iso && `ISO ${c.iso}`]
    .filter(Boolean)
    .join(' · ')
})
const dimensions = computed(() => (props.photo.width && props.photo.height ? `${props.photo.width}×${props.photo.height}` : ''))
const size = computed(() => formatBytes(props.photo.size))
const place = computed(() => {
  const l = props.photo.location
  if (!l) {
    return { short: '', full: '' }
  }
  const full = placeText(l)
  return { short: l.place ? [l.place.district, l.place.city].filter(Boolean).join(', ') : full, full }
})

const badges = computed(() => {
  const video = isVideo(props.photo)
  return [
    // An icon alone, as on a tile of the grid.
    props.shared && { key: 'shared', testid: 'tile-shared', icon: 'fa-users', title: t('albums.shared') },
    video && { key: 'video', testid: 'tile-video', text: t('list.video') },
    !video && props.photo.hasRaw && { key: 'raw', testid: 'tile-raw', text: 'RAW', title: t('grid.raw') },
    !video && props.photo.hasMotion && { key: 'motion', testid: 'tile-motion', text: 'Live', title: t('grid.motion') },
  ].filter((badge) => badge !== false)
})

const columns = computed(() => [
  { key: 'taken', text: taken.value },
  { key: 'camera', text: camera.value },
  { key: 'lens', text: lens.value },
  { key: 'settings', text: settings.value },
  { key: 'dimensions', text: dimensions.value, end: true },
  { key: 'size', text: size.value, end: true },
  { key: 'place', text: place.value.short, title: place.value.full },
])
</script>

<template>
  <div class="name" role="cell">
    <div class="title">
      <button type="button" class="link" :disabled="!openable" :title="photo.name" @click.stop="emit('open', $event)">{{ photo.name }}</button>
      <v-chip v-for="badge in badges" :key="badge.key" :data-testid="badge.testid" :title="badge.title" size="x-small" variant="outlined" class="flex-0-0">
        <v-icon v-if="badge.icon" :icon="badge.icon" :aria-label="badge.title" />
        <template v-else>{{ badge.text }}</template>
      </v-chip>
    </div>
    <template v-if="compact">
      <div class="line">{{ [taken, size].filter(Boolean).join(' · ') }}</div>
      <div class="line">{{ [camera, settings].filter(Boolean).join(' · ') }}</div>
    </template>
  </div>
  <template v-if="!compact">
    <div v-for="column in columns" :key="column.key" role="cell" class="value" :class="{ end: column.end }" :title="column.title || column.text || undefined">
      {{ column.text || '—' }}
    </div>
  </template>
</template>

<style scoped>
.name {
  min-width: 0;
}

.title {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}

.line,
.value,
.link {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.line {
  color: rgba(var(--v-theme-on-surface), var(--v-medium-emphasis-opacity));
  font-size: 0.75rem;
  line-height: 18px;
}

.value.end {
  text-align: end;
}

/* The name looks like a link of the application, as it opens the photo. */
.link {
  padding: 0;
  border: 0;
  background: none;
  color: rgb(var(--v-theme-primary));
  font: inherit;
  cursor: pointer;
}

.link:hover {
  text-decoration: underline;
}

.link:disabled {
  color: inherit;
  cursor: default;
  text-decoration: none;
}

.link:focus-visible {
  outline: 2px solid rgb(var(--v-theme-primary));
  outline-offset: -2px;
}
</style>
