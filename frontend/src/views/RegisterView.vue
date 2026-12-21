<template>
  <AuthShell
    :title="$t('auth.createAccount')"
    :sub="step === 'form' ? $t('auth.registerSubForm') : $t('auth.registerSubVerify')"
  >
    <div v-if="!branding.loaded" class="auth-notice">{{ $t('common.loading') }}</div>

    <div v-else-if="!branding.registrationEnabled" class="auth-alert">
      {{ $t('auth.registrationClosed') }}
    </div>

    <form v-else-if="step === 'form'" class="space-y-5" @submit.prevent="submitForm">
      <div>
        <label class="auth-label">{{ $t('common.username') }}</label>
        <input
          v-model="form.username"
          class="auth-input"
          type="text"
          :placeholder="$t('auth.usernameHint')"
          autocomplete="username"
          required
        />
      </div>
      <div>
        <label class="auth-label">
          {{ $t('common.email') }}
          <span class="text-muted-foreground">
            {{ $t(branding.emailVerificationEnabled ? 'auth.emailRequired' : 'auth.emailOptional') }}
          </span>
        </label>
        <input
          v-model="form.email"
          class="auth-input"
          type="email"
          :placeholder="$t(branding.emailVerificationEnabled ? 'auth.emailRequiredHint' : 'auth.emailHint')"
          autocomplete="email"
          :required="branding.emailVerificationEnabled"
        />
      </div>
      <div>
        <label class="auth-label">{{ $t('common.password') }}</label>
        <PasswordInput v-model="form.password" :placeholder="$t('auth.passwordHint')" autocomplete="new-password" required />
      </div>
      <div>
        <label class="auth-label">{{ $t('auth.confirmPassword') }}</label>
        <PasswordInput v-model="form.passwordConfirm" :placeholder="$t('auth.passwordConfirmHint')" autocomplete="new-password" required />
      </div>

      <TurnstileWidget
        v-if="branding.turnstileEnabled"
        ref="turnstile"
        v-model="turnstileToken"
        :site-key="branding.turnstileSiteKey"
      />

      <div v-if="error" class="auth-alert">{{ error }}</div>

      <button type="submit" :disabled="loading || !challengePassed" class="btn-cta btn-lg w-full">
        {{ loading ? $t('auth.sendingCode') : $t('auth.register') }}
      </button>
    </form>

    <form v-else class="space-y-5" @submit.prevent="submitCode">
      <p class="text-sm leading-relaxed text-muted-foreground">
        {{ $t('auth.codeSentPrefix') }}<span class="font-semibold text-foreground">{{ form.email }}</span>{{ $t('auth.codeSentSuffix') }}
      </p>
      <div>
        <label class="auth-label">{{ $t('common.verifyCode') }}</label>
        <input
          v-model="code"
          class="auth-input text-center text-lg tracking-[0.5em]"
          type="text"
          inputmode="numeric"
          maxlength="6"
          :placeholder="$t('auth.codeHint')"
          autocomplete="one-time-code"
          required
        />
      </div>

      <div v-if="error" class="auth-alert">{{ error }}</div>
      <div v-if="notice" class="auth-notice">{{ notice }}</div>

      <button type="submit" :disabled="loading" class="btn-cta btn-lg w-full">
        {{ loading ? $t('auth.verifying') : $t('auth.finishRegister') }}
      </button>

      <!-- Gates the resend button only: submitting a code that was already
           emailed sends no mail and must not require a fresh challenge. -->
      <TurnstileWidget
        v-if="branding.turnstileEnabled"
        ref="turnstile"
        v-model="turnstileToken"
        :site-key="branding.turnstileSiteKey"
      />

      <div class="flex items-center justify-between text-xs">
        <button type="button" class="text-muted-foreground transition-colors hover:text-foreground" @click="backToForm">
          {{ $t('auth.editRegistration') }}
        </button>
        <button
          type="button"
          class="auth-link disabled:cursor-not-allowed disabled:text-muted-foreground disabled:no-underline"
          :disabled="cooldown > 0 || loading || !challengePassed"
          @click="resend"
        >
          {{ cooldown > 0 ? $t('auth.resendIn', { n: cooldown }) : $t('auth.resendCode') }}
        </button>
      </div>
    </form>

    <template v-if="branding.loaded && branding.registrationEnabled && step === 'form'">
      <div v-if="oauthProviders.length" class="auth-divider">{{ $t('common.or') }}</div>
      <OAuthButtons :providers="oauthProviders" :disabled="loading || !challengePassed" @select="registerOAuth" />
    </template>

    <p class="mt-6 text-center text-sm text-muted-foreground">
      {{ $t('auth.haveAccount') }}
      <router-link to="/login" class="auth-link">{{ $t('auth.goToLogin') }}</router-link>
    </p>

    <template #footer>
      <p>
        {{ $t('auth.agreePrefix') }}
        <router-link to="/legal/terms" class="auth-link">{{ $t('common.terms') }}</router-link>
        {{ $t('common.and') }}
        <router-link to="/legal/privacy" class="auth-link">{{ $t('common.privacy') }}</router-link>
      </p>
    </template>
  </AuthShell>
</template>

<script setup>
import { translate as $t } from '@/i18n'
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { authAPI } from '@/api'
import { useUserStore } from '@/stores/user'
import { useBrandingStore } from '@/stores/branding'
import AuthShell from '@/components/AuthShell.vue'
import OAuthButtons from '@/components/OAuthButtons.vue'
import PasswordInput from '@/components/PasswordInput.vue'
import TurnstileWidget from '@/components/TurnstileWidget.vue'
import { beginOAuthLogin } from '@/utils/oauth'

const router = useRouter()
const userStore = useUserStore()
const branding = useBrandingStore()

const step = ref('form')
const form = ref({ username: '', email: '', password: '', passwordConfirm: '' })
const code = ref('')
const loading = ref(false)
const error = ref('')
const notice = ref('')
const oauthProviders = ref([])
const cooldown = ref(0)
const turnstile = ref(null)
const turnstileToken = ref('')
let cooldownTimer = null

const challengePassed = computed(() => branding.loaded && (!branding.turnstileEnabled || !!turnstileToken.value))

function startCooldown(seconds = 60) {
  cooldown.value = seconds
  clearInterval(cooldownTimer)
  cooldownTimer = setInterval(() => {
    cooldown.value -= 1
    if (cooldown.value <= 0) clearInterval(cooldownTimer)
  }, 1000)
}

function readError(e, fallback) {
  return e.response?.data?.error || e.message || fallback
}

async function submitForm() {
  error.value = ''
  if (!branding.loaded || !branding.registrationEnabled) {
    error.value = $t('auth.registrationClosed')
    return
  }
  const email = form.value.email.trim()
  if (branding.emailVerificationEnabled && !email) {
    error.value = $t('auth.emailRequiredError')
    return
  }
  if (form.value.password.length < 8) {
    error.value = $t('auth.passwordTooShort')
    return
  }
  if (form.value.password !== form.value.passwordConfirm) {
    error.value = $t('auth.passwordMismatch')
    return
  }
  loading.value = true
  try {
    const { data } = await authAPI.register(
      form.value.username.trim(),
      form.value.password,
      email,
      turnstileToken.value
    )
    // Verification can be switched off by an administrator, in which case the
    // account is created immediately and the response carries the session.
    if (data?.verification_required) {
      form.value.email = data.email || form.value.email
      step.value = 'code'
      startCooldown()
      // The code step mounts its own widget for resending; the token that got
      // us here is already spent.
      turnstileToken.value = ''
    } else {
      await userStore.fetchMe()
      router.push(userStore.isLoggedIn ? '/onboarding' : '/login')
    }
  } catch (e) {
    error.value = readError(e, $t('auth.registerFailed'))
    // The token was consumed by the rejected attempt; reissue the challenge.
    turnstile.value?.reset()
  } finally {
    loading.value = false
  }
}

async function submitCode() {
  error.value = ''
  notice.value = ''
  if (!branding.loaded || !branding.registrationEnabled) {
    error.value = $t('auth.registrationClosed')
    return
  }
  loading.value = true
  try {
    await authAPI.verifyRegistration(form.value.email.trim(), code.value.trim())
    await userStore.fetchMe()
    if (!userStore.isLoggedIn) {
      // Account exists, only the session did not stick; sending the user to the
      // login page is better than dropping them on a guarded route.
      router.push('/login')
      return
    }
    router.push('/onboarding')
  } catch (e) {
    error.value = readError(e, $t('auth.verifyFailed'))
  } finally {
    loading.value = false
  }
}

async function resend() {
  error.value = ''
  notice.value = ''
  if (!branding.loaded || !branding.registrationEnabled) {
    error.value = $t('auth.registrationClosed')
    return
  }
  loading.value = true
  try {
    await authAPI.resendRegistrationCode(form.value.email.trim(), turnstileToken.value)
    notice.value = $t('auth.codeResent')
    startCooldown()
  } catch (e) {
    error.value = readError(e, $t('auth.resendFailed'))
    if (e.response?.status === 429) startCooldown(60)
  } finally {
    turnstileToken.value = ''
    turnstile.value?.reset()
    loading.value = false
  }
}

function backToForm() {
  step.value = 'form'
  code.value = ''
  error.value = ''
  notice.value = ''
  turnstileToken.value = ''
}

async function registerOAuth(provider) {
  if (!branding.loaded || !branding.registrationEnabled) {
    error.value = $t('auth.registrationClosed')
    return
  }
  loading.value = true
  error.value = ''
  try {
    await beginOAuthLogin(provider, '/', turnstileToken.value)
  } catch (e) {
    error.value = e.response?.data?.error || $t('auth.oauthInitFailed')
    turnstileToken.value = ''
    turnstile.value?.reset()
    loading.value = false
  }
}

onMounted(async () => {
  await branding.load(true)
  if (!branding.registrationEnabled) return
  try {
    const { data } = await authAPI.listProviders()
    oauthProviders.value = Array.isArray(data) ? data : []
  } catch {
    oauthProviders.value = []
  }
})

onUnmounted(() => clearInterval(cooldownTimer))
</script>
