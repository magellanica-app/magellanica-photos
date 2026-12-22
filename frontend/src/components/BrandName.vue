<script setup lang="ts">
import logo from '../assets/logo.png'

defineProps<{ size?: number }>()
</script>

<template>
  <span class="brandName">
    <img :src="logo" alt="" class="brandName__logo" :width="size ?? 32" :height="size ?? 32" />
    <span class="brandName__text"><span class="brandName__accent">Magellanica</span> <span>Photos</span></span>
  </span>
</template>

<style scoped>
.brandName {
  display: inline-flex;
  align-items: center;
  gap: 10px;
  vertical-align: middle;
}

.brandName__logo {
  flex: none;
  border-radius: 50%;
  box-shadow: 0 0 0 2px rgba(var(--v-theme-brand), 0.35);
}

.brandName__text {
  font-family: var(--v-font-heading);
  font-weight: 600;
  white-space: nowrap;
}

.brandName__accent {
  color: rgb(var(--v-theme-brand));
}
</style>
