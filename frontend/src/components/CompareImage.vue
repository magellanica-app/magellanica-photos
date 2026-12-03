<script setup lang="ts">
// One photo of the comparison, fitted into its pane and moved by the shared zoom. The viewer
// preview shows at once; once the zoom asks for detail, the original is laid over it when the
// browser can draw it as it is (not a RAW or a HEIC, and not a photo the owner turned, as the
// original is not turned), and only for the owner, as others do not get originals.
import { computed, ref, watch } from 'vue'

import { originalUrl, previewUrl, type Photo } from '../api/client'
import { useAuthStore } from '../stores/auth'

const props = defineProps<{
  photo: Photo
  scale: number
  fx: number
  fy: number
  detail: boolean
}>()

const BROWSER_TYPES = ['image/jpeg', 'image/png', 'image/webp']

const auth = useAuthStore()
const loaded = ref(false)
const showOriginal = computed(
  () => props.detail && props.photo.ownerId === auth.user?.id && props.photo.rotation === 0 && BROWSER_TYPES.includes(props.photo.mime),
)
const layer = computed(() => ({ transform: `translate(${props.fx * 100}%, ${props.fy * 100}%) scale(${props.scale})` }))

watch(
  () => props.photo.id,
  () => (loaded.value = false),
)
</script>

<template>
  <div class="layer" :style="layer">
    <img :src="previewUrl(photo.id, 'viewer', photo.previewVersion)" :alt="photo.name" draggable="false" />
    <img
      v-if="showOriginal"
      class="original"
      :class="{ ready: loaded }"
      :src="originalUrl(photo.id)"
      alt=""
      draggable="false"
      @load="loaded = true"
    />
  </div>
</template>

<style scoped>
.layer {
  position: absolute;
  inset: 0;
  will-change: transform;
}

.layer img {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  object-fit: contain;
  user-select: none;
  -webkit-user-drag: none;
}

.original {
  opacity: 0;
}

.original.ready {
  opacity: 1;
}
</style>
