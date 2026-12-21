<template>
  <AuthShell
    :title="$t('auth.forgotTitle')"
    :sub="step === 'email' ? $t('auth.forgotSubEmail') : step === 'reset' ? $t('auth.forgotSubReset') : ''"
  >
    <form v-if="step === 'email'" class="space-y-5" @submit.prevent="requestCode">
      <div>
        <label class="auth-label">{{ $t('common.username') }}</label>
        <input v-model="username" class="auth-input" type="text" :placeholder="$t('auth.usernameForLogin')" autocomplete="username" required />
      </div>
      <div>
        <label class="auth-label">{{ $t('auth.recoveryEmail') }}</label>
        <input v-model="email" class="auth-input" type="email" :placeholder="$t('auth.recoveryEmailHint')" autocomplete="email" required />
      </div>

      <TurnstileWidget
        v-if="branding.turnstileEnabled"
        ref="turnstile"
        v-model="turnstileToken"
        :site-key="branding.turnstileSiteKey"
      />

      <div v-if="error" class="auth-alert">{{ error }}</div>

      <button type="submit" :disabled="loading || !challengePassed" class="btn-cta btn-lg w-full">
        {{ loading ? $t('auth.sending') : $t('auth.sendCode') }}
      </button>
      <p class="text-xs text-muted-foreground">{{ $t('auth.noRecoveryEmail') }}</p>
    </form>

    <form v-else-if="step === 'reset'" class="space-y-5" @submit.prevent="resetPassword">
      <p class="text-sm leading-relaxed text-muted-foreground">
        {{ $t('auth.resetSentPrefix') }}<span class="font-semibold text-foreground">{{ email }}</span>{{ $t('auth.resetSentSuffix') }}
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
      <div>
        <label class="auth-label">{{ $t('common.newPassword') }}</label>
        <PasswordInput v-model="password" :placeholder="$t('auth.passwordHint')" autocomplete="new-password" required />
      </div>

      <div v-if="error" class="auth-alert">{{ error }}</div>
      <div v-if="notice" class="auth-notice">{{ notice }}</div>

      <button type="submit" :disabled="loading" class="btn-cta btn-lg w-full">
        {{ loading ? $t('auth.submitting') : $t('auth.resetPassword') }}
      </button>

      <!-- Only the resend action re-sends mail, so the challenge gates that
           button alone; resetting the password with an already-emailed code
           must stay available even before the widget is solved. -->
      <TurnstileWidget
        v-if="branding.turnstileEnabled"
        ref="turnstile"
        v-model="turnstileToken"
        :site-key="branding.turnstileSiteKey"
      />

      <div class="flex items-center justify-between text-xs">
        <button type="button" class="text-muted-foreground transition-colors hover:text-foreground" @click="backToEmail">{{ $t('auth.useAnotherEmail') }}</button>
        <button
          type="button"
          class="auth-link disabled:cursor-not-allowed disabled:text-muted-foreground disabled:no-underline"
          :disabled="cooldown > 0 || loading || !challengePassed"
          @click="requestCode"
        >
          {{ cooldown > 0 ? $t('auth.resendIn', { n: cooldown }) : $t('auth.resendCode') }}
        </button>
      </div>
    </form>

    <div v-else class="space-y-5 text-center">
      <div class="mx-auto flex h-14 w-14 items-center justify-center rounded-full bg-primary/10">
        <svg class="h-7 w-7 text-primary" fill="none" viewBox="0 0 24 24" stroke="currentColor">
          <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M5 13l4 4L19 7" />
        </svg>
      </div>
      <p class="text-sm text-foreground">{{ $t('auth.resetDone') }}</p>
      <router-link to="/login" class="btn-cta btn-lg w-full">{{ $t('auth.goToLogin') }}</router-link>
    </div>

    <p v-if="step !== 'done'" class="mt-6 text-center text-sm text-muted-foreground">
      {{ $t('auth.rememberedPassword') }}
      <router-link to="/login" class="auth-link">{{ $t('common.backToLogin') }}</router-link>
    </p>

    <template #footer>
      <p>{{ branding.brandName }} · {{ $t('common.tagline') }}</p>
    </template>
  </AuthShell>
</template>

<script setup>
import { translate as $t } from '@/i18n'
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { authAPI } from '@/api'
import AuthShell from '@/components/AuthShell.vue'
import PasswordInput from '@/components/PasswordInput.vue'
import TurnstileWidget from '@/components/TurnstileWidget.vue'
import { useBrandingStore } from '@/stores/branding'

const branding = useBrandingStore()
const step = ref('email')
const username = ref('')
const email = ref('')
const code = ref('')
const password = ref('')
const loading = ref(false)
const error = ref('')
const notice = ref('')
const cooldown = ref(0)
const turnstile = ref(null)
const turnstileToken = ref('')
let cooldownTimer = null

const challengePassed = computed(() => branding.loaded && (!branding.turnstileEnabled || !!turnstileToken.value))

// Switching steps swaps in a freshly mounted widget, so the token from the
// previous one must not linger and make the new form look already solved.
function backToEmail() {
  step.value = 'email'
  turnstileToken.value = ''
}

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

async function requestCode() {
  error.value = ''
  notice.value = ''
  loading.value = true
  try {
    await authAPI.forgotPassword(username.value.trim(), email.value.trim(), turnstileToken.value)
    // The response is deliberately identical for unknown addresses, so the
    // page always advances to the code step.
    if (step.value === 'reset') notice.value = $t('auth.codeResent')
    step.value = 'reset'
    startCooldown()
    turnstileToken.value = ''
    turnstile.value?.reset()
  } catch (e) {
    error.value = readError(e, $t('auth.sendFailed'))
    if (e.response?.status === 429) startCooldown(60)
    turnstile.value?.reset()
  } finally {
    loading.value = false
  }
}

async function resetPassword() {
  error.value = ''
  notice.value = ''
  if (password.value.length < 8) {
    error.value = $t('auth.passwordTooShort')
    return
  }
  loading.value = true
  try {
    await authAPI.resetPassword(email.value.trim(), code.value.trim(), password.value)
    step.value = 'done'
  } catch (e) {
    error.value = readError(e, $t('auth.resetFailed'))
  } finally {
    loading.value = false
  }
}

onMounted(() => branding.load(true))
onUnmounted(() => clearInterval(cooldownTimer))
</script>
