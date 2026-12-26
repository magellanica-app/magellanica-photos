import { defineStore } from 'pinia'
import { computed, shallowRef } from 'vue'

import { api, type UserRef } from '../api/client'
import { t } from '../i18n'
import { useAuthStore } from './auth'

export const useUsersStore = defineStore('users', () => {
  const auth = useAuthStore()

  const everyone = shallowRef<UserRef[]>([])
  // Active users, whom photos can be shared with. Disabled ones still own photos.
  const active = computed(() => everyone.value.filter((u) => !u.disabled))
  const byId = computed(() => new Map(everyone.value.map((u) => [u.id, u])))
  // Whom the current user can share with.
  const recipients = computed(() => active.value.filter((u) => u.id !== auth.user?.id))

  async function load(signal?: AbortSignal) {
    const { data } = await api.GET('/users/directory', { signal })
    if (!signal?.aborted) everyone.value = data ?? []
  }

  function login(id: number) {
    return byId.value.get(id)?.login ?? null
  }

  // The login as the author of a photo or an album, saying when the account is disabled.
  function author(id: number) {
    const user = byId.value.get(id)
    if (!user) {
      return null
    }
    return user.disabled ? t('users.disabledAuthor', { login: user.login }) : user.login
  }

  return { active, everyone, recipients, load, login, author }
})
