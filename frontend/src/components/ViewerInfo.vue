<script setup lang="ts">
import { computed } from 'vue'

import type { AlbumRef, Photo, TagRef, ViewerField } from '../api/client'
import { formatBytes, formatLongDate, t } from '../i18n'
import { formatDuration } from '../lib/duration'
import { aperture, cameraName, exposureTime, round } from '../lib/photoText'
import { rawFormats } from '../lib/rawFormats'

// Everything about a photo but the picture: the viewer shows it beside the
// photo, or over its lower part on a narrow screen.
const props = defineProps<{
  photo: Photo
  description: string
  canEditDescription: boolean
  // The user's own tags, shown where they can be changed.
  canTag: boolean
  tags: TagRef[]
  // The albums that hold the photo, shown where they can be changed.
  canAddToAlbum: boolean
  albums: AlbumRef[]
  place: { text: string; to: { path: string; query: Record<string, string> } } | null
  hidden: Set<ViewerField>
  owner: string | null
  folder: string | null
}>()
const emit = defineEmits<{ close: []; editDescription: []; editTags: []; addToAlbum: []; openAlbum: []; leaveAlbum: [album: AlbumRef] }>()

const date = computed(() => formatLongDate(props.photo.takenAt ?? props.photo.createdAt))

function shown(field: ViewerField) {
  return !props.hidden.has(field)
}

const cameraText = computed(() => (props.photo.camera && shown('camera') ? cameraName(props.photo.camera) : null))
const lens = computed(() => (props.photo.camera && shown('lens') ? props.photo.camera.lens : null))

// The exposure in full, such as the 35 mm equivalent of the focal length, which
// the line over the photo leaves out.
const exposure = computed(() => {
  const c = props.photo.camera
  if (!c) {
    return ''
  }
  const mm35 = c.focalLength35mm
  const focal = c.focalLength && t('viewer.mm', { value: round(c.focalLength) })
  return [
    shown('focalLength') && focal && (mm35 && Math.abs(mm35 - c.focalLength!) >= 1 ? t('viewer.equivalent', { focal, value: Math.round(mm35) }) : focal),
    shown('aperture') && c.fNumber && aperture(c.fNumber),
    shown('exposureTime') && c.exposureTime && exposureTime(c.exposureTime),
    shown('iso') && c.iso && `ISO ${c.iso}`,
    shown('exposureCompensation') && c.exposureCompensation && `${c.exposureCompensation > 0 ? '+' : '−'}${round(Math.abs(c.exposureCompensation))} EV`,
    shown('flash') && c.flash && t('viewer.flash'),
  ]
    .filter(Boolean)
    .join(' · ')
})

const file = computed(() =>
  [
    rawFormats.get(props.photo.mime),
    props.photo.width && `${props.photo.width} × ${props.photo.height}`,
    formatBytes(props.photo.size),
    props.photo.duration !== null && formatDuration(props.photo.duration),
  ]
    .filter(Boolean)
    .join(' · '),
)
</script>

<template>
  <aside class="info-panel" data-testid="viewer-info-panel" :aria-label="t('viewer.info')">
    <div class="heading">
      <h2>{{ t('viewer.info') }}</h2>
      <v-btn icon="fa-xmark" variant="text" size="small" :aria-label="t('viewer.closeInfo')" @click="emit('close')" />
    </div>

    <button v-if="canEditDescription" type="button" class="describe" data-testid="viewer-description-button" :title="t('viewer.editDescription')" @click="emit('editDescription')">
      <span v-if="description" class="description" data-testid="viewer-description">{{ description }}</span>
      <span v-else class="muted">{{ t('viewer.addDescription') }}</span>
      <v-icon icon="fa-pen" size="small" />
    </button>
    <div v-else-if="description" class="description" data-testid="viewer-description">{{ description }}</div>

    <div class="fact">
      <v-icon icon="fa-regular-calendar-days" />
      <div>
        <div>{{ date }}</div>
        <div v-if="owner" class="muted">{{ t('viewer.sharedBy', { owner }) }}</div>
      </div>
    </div>

    <div v-if="place" class="fact">
      <v-icon icon="fa-location-dot" />
      <router-link :to="place.to" class="location" :title="t('viewer.showOnMap')">{{ place.text }}</router-link>
    </div>

    <div v-if="cameraText || lens || exposure" class="fact" data-testid="camera">
      <v-icon icon="fa-camera" />
      <div>
        <div v-if="cameraText">{{ cameraText }}</div>
        <div v-if="lens" class="muted">{{ lens }}</div>
        <div v-if="exposure" class="muted">{{ exposure }}</div>
      </div>
    </div>

    <section v-if="canAddToAlbum" data-testid="viewer-albums">
      <div class="heading">
        <h3>{{ t('nav.albums') }}</h3>
        <v-btn icon="fa-plus" variant="text" size="small" data-testid="viewer-add-album" :aria-label="t('browser.addToAlbum')" :title="t('browser.addToAlbum')" @click="emit('addToAlbum')" />
      </div>
      <div class="chips">
        <!-- Kept shown by model-value: a chip would hide itself on its close button, also when the removal fails. -->
        <v-chip
          v-for="album in albums"
          :key="album.id"
          size="small"
          :to="`/albums/${album.id}`"
          :active="false"
          :model-value="true"
          closable
          :close-label="t('filters.remove', { name: album.name })"
          @click="emit('openAlbum')"
          @click:close="emit('leaveAlbum', album)"
        >
          {{ album.name }}
        </v-chip>
      </div>
    </section>

    <section v-if="canTag">
      <div class="heading">
        <h3>{{ t('browser.tags') }}</h3>
        <v-btn icon="fa-pen" variant="text" size="small" data-testid="viewer-tags-button" :aria-label="t('browser.tags')" :title="t('browser.tags')" @click="emit('editTags')" />
      </div>
      <div class="chips">
        <v-chip v-for="tag in tags" :key="tag.id" size="small">{{ tag.name }}</v-chip>
      </div>
    </section>

    <div class="fact">
      <v-icon icon="fa-file-image" />
      <div>
        <div>{{ photo.name }}</div>
        <div class="muted">{{ file }}</div>
        <div v-if="folder" class="muted">{{ t('viewer.inFolder', { path: folder }) }}</div>
      </div>
    </div>
  </aside>
</template>

<style scoped>
.info-panel {
  display: flex;
  flex-direction: column;
  gap: 20px;
  box-sizing: border-box;
  padding: 16px 24px 24px;
  overflow-y: auto;
  overflow-wrap: anywhere;
  background: #1f1f1f;
  color: #fff;
}

.info-panel > * {
  flex: none;
}

.heading {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

/* The buttons' glyphs end on the panel's right edge. */
.heading .v-btn {
  margin-right: -8px;
}

.describe {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 10px 12px;
  font: inherit;
  color: inherit;
  background: none;
  cursor: pointer;
  border: 1px solid #555;
  border-radius: 6px;
  text-align: left;
}

.describe:hover {
  border-color: #999;
}

.describe:focus-visible {
  outline: 2px solid #e879f9;
  outline-offset: 2px;
}

.description {
  white-space: pre-line;
}

.fact {
  display: flex;
  gap: 14px;
}

.fact > .v-icon {
  flex: none;
  margin-top: 2px;
  opacity: 0.6;
}

.muted {
  font-size: 0.8125rem;
  opacity: 0.7;
}

.location {
  color: #e879f9;
}

.chips {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
</style>
