<script setup>
import { LOCALE_LABEL, SUPPORTED_LOCALES, useI18n } from '@/i18n/index.js'

defineProps({
  dark: { type: Boolean, default: false },
})

const { t, locale, setLocale } = useI18n()
</script>

<template>
  <div
    role="group"
    :aria-label="t('a11y.languageSwitch')"
    class="inline-flex items-center rounded-full border p-0.5 text-xs font-semibold"
    :class="dark ? 'border-white/20 bg-white/5' : 'border-ink-200 bg-white'"
  >
    <button
      v-for="loc in SUPPORTED_LOCALES"
      :key="loc"
      type="button"
      class="rounded-full px-2.5 py-1 transition-colors"
      :class="locale === loc
        ? (dark ? 'bg-white text-ink-900' : 'bg-ink-900 text-white')
        : (dark ? 'text-ink-200 hover:text-white' : 'text-ink-500 hover:text-ink-900')"
      :lang="loc === 'zh' ? 'zh-CN' : 'en'"
      :aria-pressed="locale === loc"
      @click="setLocale(loc)"
    >
      {{ LOCALE_LABEL[loc] }}
    </button>
  </div>
</template>
