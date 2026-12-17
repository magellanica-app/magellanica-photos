<script setup lang="ts">
// Two or three photos compared in a window of their own: side by side, with a slider that wipes
// one over the other, or by blinking between them. The zoom and the position are shared, so the
// same detail of every photo is in view. With resolvable, each photo has a "Keep" button that sets
// the keep model, for the page of similar photos; the window itself changes nothing.
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useDisplay } from 'vuetify'

import type { Photo } from '../api/client'
import { formatBytes, formatDate, formatDateTime, t } from '../i18n'
import { useCompareZoom } from '../lib/compareZoom'
import CompareImage from './CompareImage.vue'

type Mode = 'side' | 'slider' | 'blink'

const MAX_PANES = 3

const open = defineModel<boolean>({ required: true })
const keep = defineModel<number | undefined>('keep', { default: undefined })
const props = defineProps<{ photos: Photo[]; resolvable?: boolean }>()

const { xs } = useDisplay()
const zoom = useCompareZoom()

const mode = ref<Mode>('side')
const chosen = ref<number[]>([])
const split = ref(50)
const blinkIndex = ref(0)
const dragging = ref(false)
// Latched on the first zoom in: the originals are fetched once the zoom asks for detail.
const detail = ref(false)
const stage = ref<HTMLElement | null>(null)

const shown = computed(() => props.photos.filter((p) => chosen.value.includes(p.id)))
const pair = computed(() => shown.value.length === 2)
const mode_ = computed<Mode>(() => (pair.value ? mode.value : 'side'))
const letters = ['A', 'B', 'C']

watch(
  () => [open.value, props.photos] as const,
  ([isOpen]) => {
    if (isOpen && !chosen.value.some((id) => props.photos.some((p) => p.id === id))) {
      chosen.value = props.photos.slice(0, MAX_PANES).map((p) => p.id)
    }
    if (!isOpen) {
      chosen.value = []
      mode.value = 'side'
      split.value = 50
      blinkIndex.value = 0
      detail.value = false
      zoom.reset()
    }
  },
  { immediate: true },
)

// The keys work wherever the focus is in the window, as a click on a photo leaves it on the page.
watch(
  open,
  (isOpen) => {
    if (isOpen) {
      window.addEventListener('keydown', onKey)
    } else {
      window.removeEventListener('keydown', onKey)
    }
  },
  { immediate: true },
)
onBeforeUnmount(() => window.removeEventListener('keydown', onKey))

watch(zoom.scale, (value) => {
  if (value > 1.5) {
    detail.value = true
  }
})

// A group of more than three photos: the chips pick which ones to look at.
function toggleChosen(id: number) {
  const list = chosen.value
  if (list.includes(id)) {
    if (list.length > 2) {
      chosen.value = list.filter((x) => x !== id)
    }
  } else if (list.length < MAX_PANES) {
    chosen.value = [...list, id]
  } else {
    chosen.value = [...list.slice(0, -1), id]
  }
  blinkIndex.value = 0
}

function dimensions(photo: Photo) {
  return photo.width && photo.height ? `${photo.width} × ${photo.height}` : '–'
}

function when(photo: Photo) {
  return photo.takenAt ? formatDateTime(photo.takenAt) : formatDate(photo.createdAt)
}

// A value that is not the same on every photo is the reason to choose, so it is marked.
const differs = computed(() => {
  const list = shown.value
  const varies = (value: (p: Photo) => string | number) => new Set(list.map(value)).size > 1
  return { size: varies((p) => p.size), dimensions: varies(dimensions), when: varies((p) => p.takenAt ?? '') }
})

const framing = computed(() => {
  const ratios = shown.value.map((p) => (p.width && p.height ? p.width / p.height : 0))
  return Math.max(...ratios) - Math.min(...ratios) > 0.02 * Math.max(...ratios, 1)
})

function drag(event: PointerEvent) {
  if (!dragging.value || !stage.value) {
    return
  }
  const rect = stage.value.getBoundingClientRect()
  split.value = Math.min(100, Math.max(0, ((event.clientX - rect.left) / rect.width) * 100))
}

function startDrag(event: PointerEvent) {
  dragging.value = true
  ;(event.currentTarget as HTMLElement).setPointerCapture(event.pointerId)
}

function stopDrag() {
  dragging.value = false
}

function flip() {
  blinkIndex.value = (blinkIndex.value + 1) % shown.value.length
}

function onKey(event: KeyboardEvent) {
  const target = event.target as HTMLElement
  const typing = target.tagName === 'INPUT' || target.tagName === 'BUTTON'
  if (event.key === 'b' || (event.key === ' ' && !typing)) {
    if (mode_.value === 'blink') {
      flip()
      event.preventDefault()
    }
  } else if (event.key === '+' || event.key === '=') {
    zoom.zoomBy(1.5)
  } else if (event.key === '-') {
    zoom.zoomBy(1 / 1.5)
  } else if (event.key === '0') {
    zoom.reset()
  } else if (props.resolvable && event.key >= '1' && event.key <= String(shown.value.length)) {
    keep.value = shown.value[Number(event.key) - 1]!.id
  }
}

const paneStyle = computed(() => (xs.value ? { gridTemplateRows: `repeat(${shown.value.length}, 1fr)` } : { gridTemplateColumns: `repeat(${shown.value.length}, 1fr)` }))
const zoomed = computed(() => zoom.scale.value > 1)
</script>

<template>
  <v-dialog v-model="open" fullscreen :scrim="false" transition="dialog-bottom-transition">
    <v-card class="compare" data-testid="compare">
      <v-toolbar density="compact" class="flex-grow-0 compare-bar">
        <v-btn icon="fa-xmark" :aria-label="t('common.close')" @click="open = false" />
        <v-toolbar-title v-if="!xs">{{ t('compare.title') }}</v-toolbar-title>
        <v-spacer v-else />
        <v-btn-toggle v-model="mode" mandatory class="mr-2">
          <v-btn value="side" :size="xs ? 'small' : undefined" :text="t('compare.side')" />
          <v-btn value="slider" :size="xs ? 'small' : undefined" :text="t('compare.slider')" :disabled="!pair" />
          <v-btn value="blink" :size="xs ? 'small' : undefined" :text="t('compare.blink')" :disabled="!pair" />
        </v-btn-toggle>
        <v-btn v-if="!xs" icon="fa-minus" size="small" :aria-label="t('compare.zoomOut')" :disabled="!zoomed" @click="zoom.zoomBy(1 / 1.5)" />
        <v-btn v-if="!xs" icon="fa-plus" size="small" :aria-label="t('compare.zoomIn')" @click="zoom.zoomBy(1.5)" />
        <v-btn v-if="zoomed" size="small" :text="t('compare.fit')" @click="zoom.reset()" />
      </v-toolbar>

      <div v-if="photos.length > MAX_PANES" class="chips px-4 pt-2">
        <v-chip
          v-for="photo in photos"
          :key="photo.id"
          size="small"
          :variant="chosen.includes(photo.id) ? 'flat' : 'outlined'"
          :color="chosen.includes(photo.id) ? 'primary' : undefined"
          :text="photo.name"
          @click="toggleChosen(photo.id)"
        />
      </div>
      <p v-if="pair && framing && mode_ !== 'side'" class="note px-4 pt-2 text-medium-emphasis">{{ t('compare.framing') }}</p>

      <div v-if="mode_ === 'side'" class="side" :style="paneStyle">
        <div
          v-for="(photo, index) in shown"
          :key="photo.id"
          class="pane"
          @wheel.prevent="zoom.onWheel"
          @pointerdown="zoom.onPointerDown"
          @pointermove="zoom.onPointerMove"
          @pointerup="zoom.onPointerUp"
          @pointercancel="zoom.onPointerUp"
          @dblclick="zoom.onDoubleClick"
        >
          <CompareImage :photo="photo" :scale="zoom.scale.value" :fx="zoom.fx.value" :fy="zoom.fy.value" :detail="detail" />
          <span class="letter">{{ letters[index] }}</span>
        </div>
      </div>

      <div
        v-else
        ref="stage"
        class="pane single"
        @wheel.prevent="zoom.onWheel"
        @pointerdown="zoom.onPointerDown"
        @pointermove="zoom.onPointerMove"
        @pointerup="zoom.onPointerUp"
        @pointercancel="zoom.onPointerUp"
        @dblclick="zoom.onDoubleClick"
      >
        <template v-if="mode_ === 'slider'">
          <CompareImage :photo="shown[0]!" :scale="zoom.scale.value" :fx="zoom.fx.value" :fy="zoom.fy.value" :detail="detail" />
          <div class="over" :style="{ clipPath: `inset(0 0 0 ${split}%)` }">
            <CompareImage :photo="shown[1]!" :scale="zoom.scale.value" :fx="zoom.fx.value" :fy="zoom.fy.value" :detail="detail" />
          </div>
          <span class="letter">A</span>
          <span class="letter right">B</span>
          <input v-model.number="split" type="range" min="0" max="100" step="1" class="range" :aria-label="t('compare.position')" @pointerdown.stop />
          <div
            class="handle"
            :style="{ left: `${split}%` }"
            @pointerdown.stop="startDrag"
            @pointermove.stop="drag"
            @pointerup.stop="stopDrag"
            @pointercancel.stop="stopDrag"
            @dblclick.stop
          >
            <span class="grip" />
          </div>
        </template>
        <template v-else>
          <CompareImage :photo="shown[blinkIndex]!" :scale="zoom.scale.value" :fx="zoom.fx.value" :fy="zoom.fy.value" :detail="detail" />
          <span class="letter">{{ letters[blinkIndex] }}</span>
          <v-btn class="flip" color="primary" :text="t('compare.switch')" @pointerdown.stop @dblclick.stop @click="flip" />
        </template>
      </div>

      <div class="captions" :class="{ stacked: xs }">
        <div v-for="(photo, index) in shown" :key="photo.id" class="caption" :class="{ active: mode_ === 'blink' && index === blinkIndex }">
          <div class="name" :title="photo.name">
            <b>{{ letters[index] }}</b> · {{ photo.name }}
          </div>
          <div class="meta text-medium-emphasis">
            <span :class="{ diff: differs.dimensions }">{{ dimensions(photo) }}</span> ·
            <span :class="{ diff: differs.size }">{{ formatBytes(photo.size) }}</span> ·
            <span :class="{ diff: differs.when }">{{ when(photo) }}</span>
          </div>
          <v-btn
            v-if="resolvable"
            size="small"
            class="mt-1"
            color="primary"
            :variant="keep === photo.id ? 'flat' : 'outlined'"
            :prepend-icon="keep === photo.id ? 'fa-check' : undefined"
            :text="t('compare.keep')"
            @click="keep = photo.id"
          />
        </div>
      </div>
    </v-card>
  </v-dialog>
</template>

<style scoped>
.compare {
  display: flex;
  flex-direction: column;
  height: 100%;
  background: rgb(var(--v-theme-background));
}

.chips {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.side {
  display: grid;
  flex: 1;
  gap: 6px;
  min-height: 0;
  padding: 6px;
}

.pane {
  position: relative;
  min-width: 0;
  min-height: 0;
  overflow: hidden;
  border-radius: var(--radius-small, 6px);
  background: rgba(var(--v-theme-on-surface), 0.08);
  touch-action: none;
  cursor: grab;
}

.pane.single {
  flex: 1;
  margin: 6px;
}

.over {
  position: absolute;
  inset: 0;
}

.letter {
  position: absolute;
  top: 8px;
  left: 8px;
  padding: 0 8px;
  border-radius: 10px;
  background: rgba(0, 0, 0, 0.6);
  color: #fff;
  font-size: 12px;
  font-weight: 700;
  pointer-events: none;
}

.letter.right {
  right: 8px;
  left: auto;
}

.range {
  position: absolute;
  bottom: 0;
  left: 0;
  width: 100%;
  height: 1px;
  opacity: 0;
}

.handle {
  position: absolute;
  top: 0;
  bottom: 0;
  width: 44px;
  margin-left: -22px;
  cursor: ew-resize;
  touch-action: none;
}

.handle::before {
  position: absolute;
  top: 0;
  bottom: 0;
  left: 21px;
  width: 2px;
  background: #fff;
  box-shadow: 0 0 3px rgba(0, 0, 0, 0.7);
  content: '';
}

.range:focus-visible + .handle::before {
  background: rgb(var(--v-theme-primary));
}

.grip {
  position: absolute;
  top: 50%;
  left: 50%;
  width: 28px;
  height: 28px;
  margin: -14px 0 0 -14px;
  border: 2px solid #fff;
  border-radius: 50%;
  background: rgba(0, 0, 0, 0.55);
  box-shadow: 0 0 3px rgba(0, 0, 0, 0.7);
}

.flip {
  position: absolute;
  right: 12px;
  bottom: 12px;
}

.captions {
  display: grid;
  grid-auto-flow: column;
  grid-auto-columns: 1fr;
  gap: 6px;
  padding: 4px 6px 10px;
}

.captions.stacked {
  grid-auto-flow: row;
}

.caption {
  min-width: 0;
  padding: 4px 8px;
  border-radius: var(--radius-small, 6px);
}

.caption.active {
  background: rgba(var(--v-theme-primary), 0.18);
}

.name {
  overflow: hidden;
  font-weight: 600;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.meta {
  font-size: 12px;
}

.diff {
  color: rgb(var(--v-theme-on-surface));
  font-weight: 700;
}
</style>
