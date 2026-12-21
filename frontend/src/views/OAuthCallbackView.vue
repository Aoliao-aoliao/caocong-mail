<template>
  <div class="min-h-screen flex items-center justify-center bg-background px-4">
    <div class="w-full max-w-md rounded-xl border border-border bg-card p-8 text-center">
      <div v-if="loading" class="space-y-4">
        <div class="mx-auto h-10 w-10 animate-spin rounded-full border-2 border-border border-t-primary"></div>
        <p class="text-sm text-muted-foreground">{{ mode === 'bind' ? $t('auth.oauthBinding') : $t('auth.oauthProcessing') }}</p>
      </div>

      <form v-else-if="requiresTOTP" class="space-y-4 text-left" @submit.prevent="verifyTOTP">
        <label for="oauth-totp" class="auth-label">{{ $t('auth.totpLabel') }}</label>
        <input id="oauth-totp" v-model="totpCode" class="auth-input" type="text" inputmode="numeric"
          autocomplete="one-time-code" maxlength="6" pattern="[0-9]{6}" required autofocus
          :placeholder="$t('auth.totpPlaceholder')" />
        <p v-if="error" class="text-sm text-destructive" role="alert">{{ error }}</p>
        <button class="btn btn-primary w-full" type="submit" :disabled="verifyingTOTP">{{ $t('common.signIn') }}</button>
        <router-link to="/login" class="auth-link">{{ $t('common.backToLogin') }}</router-link>
      </form>

      <div v-else-if="error" class="space-y-4">
        <p class="text-base text-destructive break-words">{{ error }}</p>
        <router-link :to="mode === 'bind' ? '/settings' : '/login'" class="btn btn-outline btn-sm">
          {{ mode === 'bind' ? $t('auth.backToSettings') : $t('common.backToLogin') }}
        </router-link>
      </div>
    </div>
  </div>
</template>

<script setup>
import { translate as $t } from '@/i18n'
import { onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { authAPI, mailboxAPI } from '@/api'
import { useUserStore } from '@/stores/user'
import { oauthCallbackUrl } from '@/utils/appUrl'

const OAUTH_LOGIN_STATE_STORAGE_KEY = 'oauth_login_state'
const OAUTH_LOGIN_REDIRECT_STORAGE_KEY = 'oauth_login_redirect'
const OAUTH_BIND_STATE_PREFIX = 'oauth_bind_state:'

const route = useRoute()
const router = useRouter()
const userStore = useUserStore()

const loading = ref(true)
const error = ref('')
const mode = ref('login')
const requiresTOTP = ref(false)
const totpCode = ref('')
const verifyingTOTP = ref(false)
const pendingRedirect = ref('/')

async function verifyTOTP() {
  if (verifyingTOTP.value) return
  verifyingTOTP.value = true
  error.value = ''
  try {
    await userStore.completeOAuthTOTP(totpCode.value.trim())
    requiresTOTP.value = false
    router.replace(pendingRedirect.value)
  } catch (e) {
    error.value = e?.response?.data?.error || $t('auth.oauthFailed')
    totpCode.value = ''
  } finally {
    verifyingTOTP.value = false
  }
}

function safeRedirectTarget(value) {
  if (typeof value !== 'string') return '/'
  if (!value.startsWith('/') || value.startsWith('//')) return '/'
  return value
}

onMounted(async () => {
  const provider = String(route.params.provider || '')
  const code = String(route.query.code || '')
  const state = String(route.query.state || '')
  const redirectURI = oauthCallbackUrl(provider)
  const bindStateKey = `${OAUTH_BIND_STATE_PREFIX}${provider}`
  const bindState = sessionStorage.getItem(bindStateKey)
  const loginState = sessionStorage.getItem(OAUTH_LOGIN_STATE_STORAGE_KEY)
  const loginRedirect = safeRedirectTarget(sessionStorage.getItem(OAUTH_LOGIN_REDIRECT_STORAGE_KEY) || '/')
  const providerError = String(route.query.error_description || route.query.error || '').trim()

  // Determine the flow before handling a provider-side cancellation. OAuth
  // providers commonly return `error` + `state` without a code when the user
  // cancels, and that must lead back to settings for an account-link flow.
  if (bindState && state && bindState === state) {
    mode.value = 'bind'
  }

  if (providerError || !code || !state) {
    sessionStorage.removeItem(bindStateKey)
    sessionStorage.removeItem(OAUTH_LOGIN_STATE_STORAGE_KEY)
    sessionStorage.removeItem(OAUTH_LOGIN_REDIRECT_STORAGE_KEY)
    error.value = mode.value === 'bind'
      ? $t('auth.oauthBindFailed')
      : (providerError || $t('auth.oauthInvalidCallback'))
    loading.value = false
    return
  }

  try {
    if (mode.value === 'bind') {
      await authAPI.oauthBindExchange(provider, code, redirectURI, state)
      sessionStorage.removeItem(bindStateKey)
      await userStore.fetchMe()
      router.replace('/settings')
      return
    }

    if (!loginState || loginState !== state) {
      sessionStorage.removeItem(bindStateKey)
      sessionStorage.removeItem(OAUTH_LOGIN_STATE_STORAGE_KEY)
      sessionStorage.removeItem(OAUTH_LOGIN_REDIRECT_STORAGE_KEY)
      error.value = $t('auth.oauthStateFailed')
      return
    }

    const loginResult = await userStore.loginOAuth(provider, code, redirectURI, state)
    sessionStorage.removeItem(OAUTH_LOGIN_STATE_STORAGE_KEY)
    sessionStorage.removeItem(OAUTH_LOGIN_REDIRECT_STORAGE_KEY)
    if (loginResult?.requires_totp) {
      pendingRedirect.value = loginRedirect
      requiresTOTP.value = true
      return
    }
    if (loginResult?.is_new_user) {
      try {
        const res = await mailboxAPI.list()
        const items = Array.isArray(res.data) ? res.data : (res.data?.items || [])
        if (items.length === 0) {
          router.replace('/onboarding')
          return
        }
      } catch {
        // Fall back to the inbox if mailbox probing fails.
      }
    }
    router.replace(loginRedirect)
  } catch (e) {
    sessionStorage.removeItem(bindStateKey)
    sessionStorage.removeItem(OAUTH_LOGIN_STATE_STORAGE_KEY)
    sessionStorage.removeItem(OAUTH_LOGIN_REDIRECT_STORAGE_KEY)
    error.value = e?.response?.data?.error || e?.message || (mode.value === 'bind' ? $t('auth.oauthBindFailed') : $t('auth.oauthFailed'))
  } finally {
    loading.value = false
  }
})
</script>
