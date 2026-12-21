<template>
  <div class="space-y-2.5">
    <button
      v-for="provider in providers"
      :key="provider.id || provider.name"
      type="button"
      :disabled="disabled"
      class="flex h-12 w-full items-center justify-center gap-2.5 rounded-xl border border-border bg-card px-4 text-sm font-medium text-foreground transition-colors hover:border-primary/40 hover:bg-accent disabled:cursor-not-allowed disabled:opacity-60"
      @click="$emit('select', provider.name)"
    >
      <!-- Brand marks are inlined so the sign-in page never depends on a
           third-party asset host. -->
      <svg v-if="brandOf(provider) === 'google'" class="h-[18px] w-[18px]" viewBox="0 0 24 24" aria-hidden="true">
        <path fill="#EA4335" d="M12 5.04c1.77 0 3.35.61 4.6 1.8l3.42-3.42C17.95 1.5 15.24.42 12 .42 7.31.42 3.26 3.1 1.28 7.02l3.99 3.09C6.22 7.16 8.87 5.04 12 5.04z" />
        <path fill="#4285F4" d="M23.58 12.27c0-.79-.07-1.54-.19-2.27H12v4.51h6.47c-.28 1.48-1.12 2.73-2.38 3.58l3.85 2.98c2.25-2.08 3.64-5.15 3.64-8.8z" />
        <path fill="#FBBC05" d="M5.27 14.29a7.1 7.1 0 0 1 0-4.58L1.28 6.62a11.98 11.98 0 0 0 0 10.76l3.99-3.09z" />
        <path fill="#34A853" d="M12 23.58c3.24 0 5.96-1.07 7.94-2.91l-3.85-2.98c-1.07.72-2.45 1.15-4.09 1.15-3.13 0-5.78-2.12-6.73-4.97l-3.99 3.09C3.26 20.9 7.31 23.58 12 23.58z" />
      </svg>
      <svg v-else-if="brandOf(provider) === 'github'" class="h-[18px] w-[18px] text-foreground" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true">
        <path d="M12 .5C5.73.5.5 5.73.5 12c0 5.08 3.29 9.39 7.86 10.91.58.11.79-.25.79-.56 0-.28-.01-1.02-.02-2-3.2.7-3.88-1.54-3.88-1.54-.52-1.33-1.28-1.68-1.28-1.68-1.05-.72.08-.7.08-.7 1.16.08 1.77 1.19 1.77 1.19 1.03 1.77 2.7 1.26 3.36.96.1-.75.4-1.26.73-1.55-2.55-.29-5.24-1.28-5.24-5.68 0-1.25.45-2.28 1.19-3.08-.12-.29-.52-1.46.11-3.05 0 0 .97-.31 3.18 1.18a11 11 0 0 1 5.79 0c2.2-1.49 3.17-1.18 3.17-1.18.63 1.59.23 2.76.12 3.05.74.8 1.18 1.83 1.18 3.08 0 4.41-2.69 5.38-5.25 5.67.41.36.78 1.06.78 2.14 0 1.54-.01 2.79-.01 3.17 0 .31.21.68.8.56A11.51 11.51 0 0 0 23.5 12C23.5 5.73 18.27.5 12 .5z" />
      </svg>
      <svg v-else-if="brandOf(provider) === 'nodeloc'" class="h-[18px] w-[18px]" viewBox="0 0 512 512" aria-hidden="true">
        <defs>
          <linearGradient id="oauth-nodeloc-gradient" x1="60" y1="452" x2="452" y2="60" gradientUnits="userSpaceOnUse">
            <stop offset="0" stop-color="#009966" />
            <stop offset="1" stop-color="#ff9933" />
          </linearGradient>
        </defs>
        <circle cx="256" cy="256" r="256" fill="url(#oauth-nodeloc-gradient)" />
        <g transform="translate(-6.0,25.6) scale(1.5059)" fill="#ffffff">
          <path d="M38,222 C46,155 52,122 76,99 C106,71 156,77 170,129 C174,151 172,186 170,214 L136,214 C138,187 140,156 136,139 C127,112 98,112 88,139 C80,159 76,190 72,222 L55,202 L38,222 Z" />
          <path d="M138,206 C185,158 240,112 287,71 L289,93 L310,97 C262,140 210,182 170,215 L136,215 L138,206 Z" />
        </g>
      </svg>
      <svg v-else class="h-[18px] w-[18px] text-muted-foreground" fill="none" viewBox="0 0 24 24" stroke="currentColor" aria-hidden="true">
        <path stroke-linecap="round" stroke-linejoin="round" stroke-width="1.8" d="M15 7a4 4 0 1 1-8 0 4 4 0 0 1 8 0zM5 21v-1a6 6 0 0 1 12 0v1" />
      </svg>
      <span>{{ label(provider) }}</span>
    </button>
  </div>
</template>

<script setup>
import { translate as $t } from '@/i18n'
defineProps({
  providers: { type: Array, default: () => [] },
  disabled: { type: Boolean, default: false }
})

defineEmits(['select'])

function brandOf(provider) {
  return String(provider?.name || '').toLowerCase()
}

function displayName(provider) {
  return provider?.displayName || provider?.display_name || provider?.name || $t('auth.thirdParty')
}

function label(provider) {
  return $t('auth.continueWith', { provider: displayName(provider) })
}
</script>
