<script setup lang="ts">
import LoadFailed from '../components/LoadFailed.vue'
import { computed, onMounted, ref, shallowRef } from 'vue'

import { api, type Role, type User } from '../api/client'
import { apiError } from '../i18n/apiErrors'
import { useAuthStore } from '../stores/auth'
import AppDialog from '../components/AppDialog.vue'
import AppFormGroup from '../components/AppFormGroup.vue'
import AppPageHeader from '../components/AppPageHeader.vue'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import { t } from '../i18n'

const auth = useAuthStore()

const users = shallowRef<User[]>([])
const error = ref('')

const roles = computed<{ title: string; value: Role }[]>(() => [
  { title: t('roles.user'), value: 'user' },
  { title: t('roles.admin'), value: 'admin' },
])

const createOpen = ref(false)
const form = ref<{ login: string; password: string; role: Role }>({ login: '', password: '', role: 'user' })
const formError = ref('')
const failed = ref(false)

const passwordFor = shallowRef<User | null>(null)
const newPassword = ref('')
const disconnectApps = ref(true)
const passwordError = ref('')

onMounted(load)

async function load() {
  const { data } = await api.GET('/users')
  failed.value = !data
  users.value = data ?? []
}

function openCreate() {
  form.value = { login: '', password: '', role: 'user' }
  formError.value = ''
  createOpen.value = true
}

async function create() {
  const { error: failure } = await api.POST('/users', { body: form.value })
  if (failure) {
    formError.value = apiError(failure)
    return
  }
  createOpen.value = false
  await load()
}

const resetFor = shallowRef<User | null>(null)
const resetOpen = ref(false)

function startReset(user: User) {
  resetFor.value = user
  resetOpen.value = true
}

const purgeFor = shallowRef<User | null>(null)
const purgeLogin = ref('')
const purgeError = ref('')
const purging = ref(false)

function startPurge(user: User) {
  purgeFor.value = user
  purgeLogin.value = ''
  purgeError.value = ''
}

async function purge() {
  if (purging.value) return
  purging.value = true
  const { error: failure } = await api.POST('/users/{id}/purge-photos', {
    params: { path: { id: purgeFor.value!.id } },
    body: { login: purgeLogin.value },
  })
  purging.value = false
  if (failure) {
    purgeError.value = apiError(failure)
    return
  }
  purgeFor.value = null
}

async function update(user: User, body: { role?: Role; disabled?: boolean; resetTwoFactor?: boolean }) {
  const { error: failure } = await api.PATCH('/users/{id}', { params: { path: { id: user.id } }, body })
  error.value = failure ? apiError(failure) : ''
  await load()
}

function openPassword(user: User) {
  passwordFor.value = user
  newPassword.value = ''
  disconnectApps.value = true
  passwordError.value = ''
}

async function savePassword() {
  const { error: failure } = await api.PATCH('/users/{id}', {
    params: { path: { id: passwordFor.value!.id } },
    body: { password: newPassword.value, disconnectApps: disconnectApps.value },
  })
  if (failure) {
    passwordError.value = apiError(failure)
    return
  }
  passwordFor.value = null
}
</script>

<template>
  <div class="page">
    <AppPageHeader :title="t('users.title')">
      <template #actions>
        <v-btn color="primary" prepend-icon="fa-user-plus" :text="t('users.add')" @click="openCreate" />
      </template>
    </AppPageHeader>
    <div class="page-section users">

      <v-alert v-if="error" type="error" density="compact" class="mb-4" :title="error" />

      <LoadFailed v-if="failed" @retry="load" />
      <v-table v-else>
        <thead>
          <tr>
            <th>{{ t('users.login') }}</th>
            <th>{{ t('users.role') }}</th>
            <th>{{ t('users.active') }}</th>
            <th :aria-label="t('users.actions')" />
          </tr>
        </thead>
        <tbody>
          <tr v-for="user in users" :key="user.id">
            <td>{{ user.login }}</td>
            <td class="role">
              <v-select
                :model-value="user.role"
                :items="roles"
                :disabled="user.id === auth.user?.id"
                density="compact"
                variant="plain"
                hide-details
                :aria-label="t('users.roleOf', { login: user.login })"
                @update:model-value="update(user, { role: $event })"
              />
            </td>
            <td>
              <v-switch
                :model-value="!user.disabled"
                :disabled="user.id === auth.user?.id"
                color="primary"
                density="compact"
                hide-details
                :aria-label="t('users.isActive', { login: user.login })"
                @update:model-value="update(user, { disabled: !$event })"
              />
            </td>
            <td class="text-right">
              <v-btn v-if="user.twoFactor && user.id !== auth.user?.id" variant="text" size="small" :text="t('users.resetTwoFactor')" @click="startReset(user)" />
              <v-btn variant="text" size="small" :text="t('users.resetPassword')" @click="openPassword(user)" />
              <v-btn v-if="user.disabled" variant="text" size="small" color="error" :text="t('users.purge')" @click="startPurge(user)" />
            </td>
          </tr>
        </tbody>
      </v-table>

      <ConfirmDialog
        v-model="resetOpen"
        :title="t('users.resetTwoFactorTitle', { login: resetFor?.login })"
        :text="t('users.resetTwoFactorText', { login: resetFor?.login })"
        :action="t('users.resetTwoFactor')"
        @confirm="update(resetFor!, { resetTwoFactor: true })"
      />

      <AppDialog v-model="createOpen" :title="t('users.add')" :action="t('users.add')" :error="formError" @submit="create">
        <AppFormGroup v-slot="field" :label="t('users.login')" required>
          <v-text-field v-bind="field" v-model="form.login" autocomplete="off" />
        </AppFormGroup>
        <AppFormGroup v-slot="field" :label="t('login.password')" required>
          <v-text-field v-bind="field" v-model="form.password" type="password" autocomplete="new-password" />
        </AppFormGroup>
        <AppFormGroup v-slot="field" :label="t('users.role')" required>
          <v-select v-bind="field" v-model="form.role" variant="outlined" :items="roles" />
        </AppFormGroup>
      </AppDialog>

      <AppDialog
        :model-value="purgeFor !== null"
        :title="t('users.purgeTitle', { login: purgeFor?.login })"
        :action="purging ? t('users.purging') : t('users.purge')"
        :error="purgeError"
        @update:model-value="purgeFor = null"
        @submit="purge"
      >
        <p class="mb-4">{{ t('users.purgeText') }}</p>
        <AppFormGroup v-slot="field" :label="t('users.purgeConfirm', { login: purgeFor?.login })" required>
          <v-text-field v-bind="field" v-model="purgeLogin" autocomplete="off" />
        </AppFormGroup>
      </AppDialog>
      <AppDialog
        :model-value="passwordFor !== null"
        :title="t('users.resetPasswordOf', { login: passwordFor?.login })"
        :action="t('users.resetPassword')"
        :error="passwordError"
        @update:model-value="passwordFor = null"
        @submit="savePassword"
      >
        <AppFormGroup v-slot="field" :label="t('changePassword.new')" required>
          <v-text-field
            v-bind="field"
            v-model="newPassword"
            type="password"
            autocomplete="new-password"
            :hint="disconnectApps ? t('users.resetHintAll') : t('users.resetHint')"
            persistent-hint
          />
        </AppFormGroup>
        <v-checkbox v-model="disconnectApps" :label="t('changePassword.disconnect')" hide-details data-testid="disconnect-apps" />
      </AppDialog>
    </div>
  </div>
</template>

<style scoped>
.users {
  max-width: 948px;
}

.role {
  width: 200px;
}

/* A plain field keeps room for a label above its text, which this one does
   not have, so its value would sit lower than the rest of the row. */
.role :deep(.v-field__input) {
  padding-top: 4px;
  padding-bottom: 4px;
}
</style>
