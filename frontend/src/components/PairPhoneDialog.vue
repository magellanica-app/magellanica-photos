<script setup lang="ts">
// Shows the QR code and the code a phone pairs with. The code works once and for five minutes, so
// the dialog counts down and offers a new one. A new code replaces the earlier one on the server.
import { computed, onBeforeUnmount, ref, watch } from 'vue'

import { api, type DevicePairing } from '../api/client'
import { apiError } from '../i18n/apiErrors'
import AppDialog from './AppDialog.vue'
import AppFormGroup from './AppFormGroup.vue'
import CopyField from './CopyField.vue'
import { t } from '../i18n'

const open = defineModel<boolean>({ required: true })
// The phone pairs with the dialog closed or open; either way the list of phones is worth reading again.
const emit = defineEmits<{ closed: [] }>()

const pairing = ref<DevicePairing | null>(null)
const error = ref('')
const loading = ref(false)
const now = ref(Date.now())
let timer: ReturnType<typeof setInterval> | undefined

const left = computed(() => (pairing.value ? Math.max(0, Math.round((Date.parse(pairing.value.expiresAt) - now.value) / 1000)) : 0))
const expired = computed(() => pairing.value !== null && left.value === 0)
const countdown = computed(() => `${Math.floor(left.value / 60)}:${String(left.value % 60).padStart(2, '0')}`)

async function start() {
  loading.value = true
  error.value = ''
  const { data, error: failure } = await api.POST('/me/devices/pairing', { body: { address: window.location.origin } })
  loading.value = false
  if (!data) {
    error.value = apiError(failure, t('phone.failed'))
    return
  }
  pairing.value = data
  now.value = Date.now()
}

function stop() {
  clearInterval(timer)
  timer = undefined
}

watch(open, (value) => {
  if (value) {
    pairing.value = null
    void start()
    timer = setInterval(() => (now.value = Date.now()), 1000)
  } else {
    stop()
    emit('closed')
  }
})
onBeforeUnmount(stop)
</script>

<template>
  <AppDialog
    v-model="open"
    :title="t('phone.title')"
    :action="expired ? t('phone.newCode') : undefined"
    :cancel="t('common.done')"
    :error="error"
    :loading="loading"
    max-width="440"
    @submit="start"
  >
    <p class="mb-4">{{ t('phone.scan') }}</p>
    <div v-if="pairing" class="d-flex justify-center mb-4">
      <img :src="pairing.qr" width="224" height="224" alt="" class="pairQr" :class="{ expired }" data-testid="pairing-qr" />
    </div>
    <template v-if="pairing">
      <AppFormGroup v-slot="field" :label="t('phone.code')">
        <CopyField :id="field.id" :value="pairing.code" :label="t('phone.codeLower')" />
      </AppFormGroup>
      <div class="text-medium-emphasis">
        {{ expired ? t('phone.expired') : t('phone.expires', { time: countdown }) }}
      </div>
      <div v-if="pairing.addresses.length > 0" class="text-medium-emphasis mt-2">
        {{ t('phone.addresses', { list: pairing.addresses.join(', ') }) }}
      </div>
    </template>
  </AppDialog>
</template>

<style scoped>
.pairQr {
  /* Black on white whatever the theme: dark mode would make the code unreadable. */
  background: #fff;
  border-radius: 4px;
  padding: 8px;
  box-sizing: content-box;
}
.pairQr.expired {
  opacity: 0.25;
}
</style>
