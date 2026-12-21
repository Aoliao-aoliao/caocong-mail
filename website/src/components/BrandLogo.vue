<script setup>
import { useI18n } from '@/i18n/index.js'

defineProps({
  dark: { type: Boolean, default: false },
})

const { t } = useI18n()

</script>

<template>
  <span class="inline-flex items-center gap-2.5">
    <img
      src="/caocong-mail-mark.svg"
      :alt="t('meta.brand')"
      width="32"
      height="31"
      decoding="async"
      class="h-[31px] w-auto shrink-0"
    />
    <span :class="[dark ? 'text-white' : 'text-ink dark:text-white', 'display whitespace-nowrap text-xl font-medium leading-none']">
      {{ t('meta.brand') }}
    </span>
  </span>
</template>
