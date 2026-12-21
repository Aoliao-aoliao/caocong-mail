<script setup>
import BaseIcon from '@/components/BaseIcon.vue'

defineProps({
  icon: { type: String, default: 'sparkles' },
  title: { type: String, required: true },
  desc: { type: String, default: '' },
  dark: { type: Boolean, default: false },
})
</script>

<template>
  <div :class="dark ? 'card-dark' : 'card'" class="h-full">
    <span :class="dark ? 'icon-tile-dark' : 'icon-tile'">
      <BaseIcon :name="icon" :size="22" />
    </span>
    <h3 class="mt-6 text-lg font-semibold" :class="dark ? 'text-white' : 'text-ink-900'">{{ title }}</h3>
    <p v-if="desc" class="mt-3 text-[0.9375rem] leading-[1.7]" :class="dark ? 'text-brand-200' : 'text-ink-600'">{{ desc }}</p>
  </div>
</template>
