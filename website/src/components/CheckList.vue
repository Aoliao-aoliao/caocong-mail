<script setup>
import BaseIcon from '@/components/BaseIcon.vue'

defineProps({
  items: { type: Array, default: () => [] },
  dark: { type: Boolean, default: false },
})
</script>

<template>
  <ul class="space-y-4">
    <li v-for="(item, i) in items" :key="i" class="flex items-start gap-3.5">
      <span
        class="mt-0.5 flex h-6 w-6 shrink-0 items-center justify-center rounded-full"
        :class="dark ? 'bg-brand-400/25 text-brand-200' : 'bg-brand-500 text-white'"
      >
        <BaseIcon name="check" :size="14" stroke-width="2.6" />
      </span>
      <span class="text-base leading-[1.7]" :class="dark ? 'text-brand-100' : 'text-ink-700'">{{ item }}</span>
    </li>
  </ul>
</template>
