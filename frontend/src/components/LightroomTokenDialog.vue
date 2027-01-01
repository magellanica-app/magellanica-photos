<script setup lang="ts">
// Creates a token for the Lightroom plugin in two steps: a name for the computer, then the token,
// which the server returns only once, with the server's key when the application serves HTTPS itself.
import { ref, watch } from 'vue'

import { api, type LightroomToken } from '../api/client'
import { t } from '../i18n'
import { apiError } from '../i18n/apiErrors'
import AppDialog from './AppDialog.vue'
import AppFormGroup from './AppFormGroup.vue'
import CopyField from './CopyField.vue'

const open = defineModel<boolean>({ required: true })
const emit = defineEmits<{ created: [LightroomToken] }>()

const name = ref('')
const token = ref('')
const serverKey = ref('')
const error = ref('')
const saving = ref(false)

// Cleared on opening rather than closing, so the token stays while the dialog fades out.
watch(open, (value) => {
  if (value) {
    name.value = ''
    token.value = ''
    serverKey.value = ''
    error.value = ''
  }
})

async function create() {
  saving.value = true
  error.value = ''
  const { data, error: failure } = await api.POST('/me/lightroom-tokens', { body: { name: name.value } })
  saving.value = false
  if (!data) {
    error.value = apiError(failure, t('lightroom.createFailed'))
    return
  }
  token.value = data.token
  serverKey.value = data.serverKey ?? ''
  emit('created', data)
}
</script>

<template>
  <AppDialog
    v-model="open"
    :title="token ? t('lightroom.created') : t('lightroom.new')"
    :action="token ? undefined : t('common.create')"
    :cancel="token ? t('common.done') : t('common.cancel')"
    :error="error"
    :loading="saving"
    max-width="480"
    @submit="create"
  >
    <AppFormGroup v-if="!token" v-slot="field" :label="t('lightroom.computer')" required>
      <v-text-field v-bind="field" v-model="name" autofocus :hint="t('lightroom.computerHint')" />
    </AppFormGroup>
    <template v-else>
      <v-alert type="info" density="compact" class="mb-4" :title="t('lightroom.copyNow')" />
      <AppFormGroup v-slot="field" :label="t('lightroom.token')">
        <CopyField v-bind="field" :value="token" :label="t('lightroom.tokenLower')" />
      </AppFormGroup>
      <AppFormGroup v-if="serverKey" v-slot="field" :label="t('lightroom.serverKey')">
        <CopyField v-bind="field" :value="serverKey" :label="t('lightroom.serverKeyLower')" :hint="t('lightroom.serverKeyHint')" />
      </AppFormGroup>
    </template>
  </AppDialog>
</template>
