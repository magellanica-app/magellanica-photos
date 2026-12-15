import { defineStore } from 'pinia'
import { computed, ref, watch } from 'vue'

import { api, type User } from '../api/client'
import { setLanguage } from '../i18n'
import { apiError } from '../i18n/apiErrors'

export const useAuthStore = defineStore('auth', () => {
  const user = ref<User | null>(null)
  const loaded = ref(false)
  const isAdmin = computed(() => user.value?.role === 'admin')

  // The user's language applies as soon as the user is known, and the
  // browser's language before login and after logout.
  watch(() => user.value?.language, setLanguage, { immediate: true })

  // Set when the server could not say who the user is (a 5xx or no connection), as opposed to saying
  // nobody is signed in (401): the session may be fine, so the user is not sent to the login page.
  const unavailable = ref(false)

  async function load() {
    if (loaded.value) {
      return
    }
    try {
      const { data, response } = await api.GET('/me')
      if (data) {
        user.value = data
      } else if (response.status === 401) {
        user.value = null
      } else {
        unavailable.value = true
        return
      }
    } catch {
      unavailable.value = true
      return
    }
    unavailable.value = false
    loaded.value = true
  }

  // The password step. Returns an error message, or null on success; with two-factor sign-in on, success
  // is not a session yet, and the token it returns goes to loginTotp with a code.
  async function login(login: string, password: string): Promise<{ error: string | null; token?: string }> {
    const { data, error } = await api.POST('/login', { body: { login, password } })
    if (error) {
      return { error: apiError(error) }
    }
    if ('token' in data) {
      return { error: null, token: data.token }
    }
    user.value = data
    return { error: null }
  }

  // The code step. Returns an error message, or null on success.
  async function loginTotp(token: string, code: string): Promise<string | null> {
    const { data, error } = await api.POST('/login/totp', { body: { token, code } })
    if (error) {
      return apiError(error)
    }
    user.value = data
    return null
  }

  // False when the server did not confirm: the session is still there, so the user stays signed in.
  async function logout(): Promise<boolean> {
    try {
      const { response } = await api.POST('/logout')
      if (!response.ok && response.status !== 401) {
        return false
      }
    } catch {
      return false
    }
    user.value = null
    return true
  }

  function clear() {
    user.value = null
  }

  return { user, unavailable, isAdmin, load, login, loginTotp, logout, clear }
})
