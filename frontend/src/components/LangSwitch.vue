<script setup>
// Mirrors website/src/components/LangSwitch.vue, restyled onto the app's design
// tokens. Both write the same localStorage key, so the choice carries across.
import { LOCALE_LABEL, SUPPORTED_LOCALES, useI18n } from '@/i18n'

const { t, locale, setLocale } = useI18n()
</script>

<template>
  <div
    role="group"
    :aria-label="t('common.languageSwitch')"
    class="inline-flex items-center rounded-md border border-border bg-card p-0.5 text-xs font-semibold"
  >
    <button
      v-for="loc in SUPPORTED_LOCALES"
      :key="loc"
      type="button"
      class="rounded px-2 py-1 leading-none transition-colors"
      :class="locale === loc
        ? 'bg-primary text-primary-foreground'
        : 'text-muted-foreground hover:text-foreground'"
      :lang="loc === 'zh' ? 'zh-CN' : 'en'"
      :aria-pressed="locale === loc"
      @click="setLocale(loc)"
    >
      {{ LOCALE_LABEL[loc] }}
    </button>
  </div>
</template>
