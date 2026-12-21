import { defineStore } from 'pinia'
import { ref, computed } from 'vue'
import { authAPI } from '@/api'

function normalizeUser(data) {
  if (!data) return data
  const safeData = { ...data }
  // Older releases cached the personal image-host credential in localStorage.
  // New APIs expose only a configured flag, so remove any legacy copy as soon
  // as the user object is read.
  delete safeData.imageHostApiKey
  return {
    ...safeData,
    totpEnabled: data.totpEnabled ?? data.totp_enabled ?? false,
    isAdmin: data.isAdmin ?? data.is_admin ?? false,
    avatarUrl: data.avatarUrl ?? data.avatar_url ?? ''
  }
}

function loadStoredUser() {
  const raw = localStorage.getItem('user')
  if (!raw) return null
  try {
    const normalized = normalizeUser(JSON.parse(raw))
    localStorage.setItem('user', JSON.stringify(normalized))
    return normalized
  } catch {
    localStorage.removeItem('user')
    return null
  }
}

export const useUserStore = defineStore('user', () => {
  const user = ref(loadStoredUser())
  const token = ref('')

  const isLoggedIn = computed(() => !!user.value)

  async function login(username, password, totpCode, turnstileToken) {
    const { data } = await authAPI.login(username, password, totpCode, turnstileToken)
    token.value = data.access_token || ''
    user.value = normalizeUser(data.user)
    localStorage.removeItem('access_token')
    localStorage.setItem('user', JSON.stringify(user.value))
    return data
  }

  async function loginOAuth(provider, code, redirectURI, state) {
    const { data } = await authAPI.oauthExchange(provider, code, redirectURI, state)
    if (data.requires_totp) return data
    return acceptOAuthLogin(data)
  }

  async function completeOAuthTOTP(code) {
    const { data } = await authAPI.oauthVerifyTOTP(code)
    return acceptOAuthLogin(data)
  }

  function acceptOAuthLogin(data) {
    token.value = data.access_token || ''
    user.value = normalizeUser(data.user)
    localStorage.removeItem('access_token')
    localStorage.setItem('user', JSON.stringify(user.value))
    return data
  }

  async function logout() {
    try { await authAPI.logout() } catch {}
    token.value = ''
    user.value = null
    localStorage.removeItem('access_token')
    localStorage.removeItem('user')
  }

  async function fetchMe() {
    try {
      const { data } = await authAPI.me()
      token.value = ''
      user.value = normalizeUser(data.user || data)
      localStorage.setItem('user', JSON.stringify(user.value))
    } catch {
      token.value = ''
      user.value = null
      localStorage.removeItem('access_token')
      localStorage.removeItem('user')
    }
  }

  return { user, token, isLoggedIn, login, loginOAuth, completeOAuthTOTP, logout, fetchMe }
})
