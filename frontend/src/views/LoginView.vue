<template>
  <AuthShell :title="$t('common.signIn')" :sub="$t('auth.loginSub', { brand: branding.brandName })">
    <form class="space-y-5" @submit.prevent="doLogin">
      <div>
        <label class="auth-label">{{ $t('common.username') }}</label>
        <input
          v-model="form.username"
          class="auth-input"
          type="text"
          :placeholder="$t('auth.usernamePlaceholder')"
          autocomplete="username"
          required
        />
      </div>
      <div>
        <div class="mb-1.5 flex items-baseline justify-between">
          <label class="block text-sm font-semibold text-foreground">{{ $t('common.password') }}</label>
          <router-link to="/forgot-password" class="auth-link text-xs">{{ $t('auth.forgotPassword') }}</router-link>
        </div>
        <PasswordInput v-model="form.password" :placeholder="$t('auth.passwordPlaceholder')" autocomplete="current-password" required />
      </div>

      <div>
        <label class="auth-label">{{ $t('auth.totpLabel') }}</label>
        <input
          v-model="form.totpCode"
          class="auth-input"
          type="text"
          inputmode="numeric"
          maxlength="6"
          :placeholder="$t('auth.totpPlaceholder')"
          autocomplete="one-time-code"
        />
      </div>

      <TurnstileWidget
        v-if="branding.turnstileEnabled"
        ref="turnstile"
        v-model="turnstileToken"
        :site-key="branding.turnstileSiteKey"
      />

      <div v-if="error" class="auth-alert">{{ error }}</div>

      <button type="submit" :disabled="loading || !challengePassed" class="btn-cta btn-lg w-full">
        {{ loading ? $t('auth.signingIn') : $t('common.signIn') }}
      </button>
    </form>

    <div v-if="oauthProviders.length" class="auth-divider">{{ $t('common.or') }}</div>

    <OAuthButtons :providers="oauthProviders" :disabled="loading || !challengePassed" @select="loginOAuth" />

    <p v-if="branding.loaded && branding.registrationEnabled" class="mt-6 text-center text-sm text-muted-foreground">
      {{ $t('auth.noAccount') }}
      <router-link to="/register" class="auth-link">{{ $t('auth.registerNow') }}</router-link>
    </p>

    <template #footer>
      <p>{{ branding.brandName }} · {{ $t('common.tagline') }}</p>
      <p class="mt-2 flex items-center justify-center gap-2.5">
        <router-link to="/legal/terms" class="auth-link">{{ $t('common.terms') }}</router-link>
        <span class="text-border">|</span>
        <router-link to="/legal/privacy" class="auth-link">{{ $t('common.privacy') }}</router-link>
      </p>
    </template>
  </AuthShell>
</template>

<script setup>
import { translate as $t } from '@/i18n'
import { computed, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useUserStore } from '@/stores/user'
import { useBrandingStore } from '@/stores/branding'
import { authAPI } from '@/api'
import AuthShell from '@/components/AuthShell.vue'
import OAuthButtons from '@/components/OAuthButtons.vue'
import PasswordInput from '@/components/PasswordInput.vue'
import TurnstileWidget from '@/components/TurnstileWidget.vue'
import { beginOAuthLogin } from '@/utils/oauth'

const route = useRoute()
const router = useRouter()
const userStore = useUserStore()
const branding = useBrandingStore()

const form = ref({ username: '', password: '', totpCode: '' })
const loading = ref(false)
const error = ref('')
const oauthProviders = ref([])
const turnstile = ref(null)
const turnstileToken = ref('')

const challengePassed = computed(() => branding.loaded && (!branding.turnstileEnabled || !!turnstileToken.value))

function safeRedirectTarget(value) {
  if (typeof value !== 'string') return '/'
  if (!value.startsWith('/') || value.startsWith('//')) return '/'
  return value
}

async function doLogin() {
  loading.value = true
  error.value = ''
  try {
    await userStore.login(
      form.value.username.trim(),
      form.value.password,
      form.value.totpCode.trim(),
      turnstileToken.value
    )
    router.push(safeRedirectTarget(route.query.redirect))
  } catch (e) {
    error.value = e.response?.data?.error || $t('auth.loginFailed')
    // Cloudflare burns the token on the first check, so a retry with the same
    // one always fails; hand the user a fresh challenge instead.
    turnstile.value?.reset()
  } finally {
    loading.value = false
  }
}

async function loginOAuth(provider) {
  loading.value = true
  error.value = ''
  try {
    await beginOAuthLogin(provider, safeRedirectTarget(route.query.redirect), turnstileToken.value)
  } catch (e) {
    error.value = e.response?.data?.error || $t('auth.oauthInitFailed')
    turnstileToken.value = ''
    turnstile.value?.reset()
    loading.value = false
  }
}

onMounted(async () => {
  // Resolve branding here too (App.vue already kicks it off, and the call is
  // cached) so the challenge is rendered before the form can be submitted.
  branding.load(true)
  try {
    const { data } = await authAPI.listProviders()
    oauthProviders.value = Array.isArray(data) ? data : []
  } catch {
    oauthProviders.value = []
  }
})
</script>
