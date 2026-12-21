<script setup>
import { onMounted, ref } from 'vue'
import BaseIcon from '@/components/BaseIcon.vue'
import PageHero from '@/components/PageHero.vue'
import { useI18n } from '@/i18n/index.js'
import { API_BASE, APP_URL, LOGIN_URL, REGISTER_URL } from '@/config.js'
import { loadSession, sessionUser } from '@/data/session.js'

const { t } = useI18n()

const code = ref('')
const busy = ref(false)
const error = ref('')
const result = ref(null)

onMounted(loadSession)

async function redeem() {
  const value = code.value.trim()
  if (!value || busy.value) return
  busy.value = true
  error.value = ''
  try {
    const res = await fetch(`${API_BASE}/api/v1/voucher/redeem`, {
      method: 'POST',
      credentials: 'same-origin',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ code: value }),
    })
    const data = await res.json().catch(() => ({}))
    if (!res.ok) throw new Error(data.error || t('voucher.form.genericError'))
    result.value = { planName: data.plan_name || '', periodDays: data.period_days || 0 }
    code.value = ''
  } catch (e) {
    error.value = e.message || t('voucher.form.genericError')
  } finally {
    busy.value = false
  }
}

function successBody() {
  return t('voucher.success.body')
    .replace('{plan}', result.value.planName)
    .replace('{days}', result.value.periodDays)
}
</script>

<template>
  <PageHero
    :eyebrow="t('voucher.hero.eyebrow')"
    :title="t('voucher.hero.title')"
    :sub="t('voucher.hero.sub')"
    :with-cta="false"
  />

  <section class="section">
    <div class="shell">
      <div class="mx-auto max-w-lg">
        <div v-if="sessionUser" class="card">
          <template v-if="!result">
            <label for="voucher-code" class="text-sm font-semibold text-ink-900 dark:text-ink-100">{{ t('voucher.form.label') }}</label>
            <div class="mt-3 flex flex-col gap-3 sm:flex-row">
              <input
                id="voucher-code"
                v-model="code"
                type="text"
                autocomplete="off"
                autocapitalize="off"
                spellcheck="false"
                :placeholder="t('voucher.form.placeholder')"
                class="w-full rounded-2xl border border-ink-200/70 bg-white px-4 py-3 text-[0.9375rem] text-ink-900 outline-none transition focus:border-brand-400 focus:ring-2 focus:ring-brand-200 dark:border-white/10 dark:bg-white/[0.04] dark:text-ink-100"
                @keyup.enter="redeem"
              />
              <button
                type="button"
                class="btn-primary shrink-0 whitespace-nowrap disabled:pointer-events-none disabled:opacity-60"
                :disabled="busy || !code.trim()"
                @click="redeem"
              >{{ busy ? t('voucher.form.submitting') : t('voucher.form.submit') }}</button>
            </div>
            <p v-if="error" class="mt-3 text-sm font-medium text-red-600 dark:text-red-400">{{ error }}</p>
            <p class="mt-4 text-xs leading-relaxed text-ink-400">{{ t('voucher.form.note') }}</p>
          </template>

          <template v-else>
            <div class="flex items-start gap-4">
              <span class="icon-tile shrink-0"><BaseIcon name="shieldCheck" :size="21" /></span>
              <div>
                <h2 class="text-lg font-semibold text-ink-900 dark:text-ink-100">{{ t('voucher.success.title') }}</h2>
                <p class="mt-2 text-[0.9375rem] leading-relaxed text-ink-600 dark:text-ink-300">{{ successBody() }}</p>
              </div>
            </div>
            <a :href="`${APP_URL}/`" class="btn-primary btn-lg mt-8 w-full">{{ t('actions.openMailbox') }}</a>
          </template>
        </div>

        <div v-else class="card text-center">
          <span class="icon-tile-soft mx-auto"><BaseIcon name="key" :size="21" /></span>
          <h2 class="mt-5 text-lg font-semibold text-ink-900 dark:text-ink-100">{{ t('voucher.guest.title') }}</h2>
          <p class="mt-2.5 text-[0.9375rem] leading-relaxed text-ink-600 dark:text-ink-300">{{ t('voucher.guest.body') }}</p>
          <div class="mt-7 flex flex-col gap-3 sm:flex-row sm:justify-center">
            <a :href="LOGIN_URL" class="btn-primary btn-lg w-full sm:w-auto">{{ t('actions.signIn') }}</a>
            <a :href="REGISTER_URL" class="btn-secondary btn-lg w-full sm:w-auto">{{ t('actions.getStarted') }}</a>
          </div>
        </div>
      </div>
    </div>
  </section>
</template>
