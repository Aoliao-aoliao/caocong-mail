<script setup>
import { useTheme } from '@/data/theme.js'
import { useI18n } from '@/i18n/index.js'

defineProps({
  dark: { type: Boolean, default: false },
})

const { isDark, toggleTheme } = useTheme()
const { t } = useI18n()
</script>

<template>
  <button
    type="button"
    class="inline-flex h-8 w-8 items-center justify-center rounded-full border transition-colors"
    :class="dark
      ? 'border-white/20 bg-white/5 text-ink-200 hover:text-white'
      : 'border-ink-200 bg-white text-ink-600 hover:text-ink-900'"
    :aria-label="t('a11y.toggleTheme')"
    :aria-pressed="isDark"
    @click="toggleTheme"
  >
    <!-- Sun (shown in dark mode, click → light) -->
    <svg v-if="isDark" class="h-4 w-4" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
      <circle cx="12" cy="12" r="4" />
      <path d="M12 2v2M12 20v2M4.93 4.93l1.41 1.41M17.66 17.66l1.41 1.41M2 12h2M20 12h2M6.34 17.66l-1.41 1.41M19.07 4.93l-1.41 1.41" />
    </svg>
    <!-- Moon (shown in light mode, click → dark) -->
    <svg v-else class="h-4 w-4" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
      <path d="M21 12.79A9 9 0 1 1 11.21 3 7 7 0 0 0 21 12.79z" />
    </svg>
  </button>
</template>
