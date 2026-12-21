<script setup>
defineProps({
  eyebrow: { type: String, default: '' },
  title: { type: String, required: true },
  sub: { type: String, default: '' },
  dark: { type: Boolean, default: false },
  center: { type: Boolean, default: false },
  // Two-column heading: title on the left, standfirst on the right. Breaks up
  // a page that would otherwise be one centred column from top to bottom.
  split: { type: Boolean, default: false },
  level: { type: String, default: 'h2' },
})
</script>

<template>
  <div
    v-if="split"
    class="grid gap-5 lg:grid-cols-[minmax(0,1.05fr)_minmax(0,1fr)] lg:items-end lg:gap-16"
  >
    <div>
      <p v-if="eyebrow" :class="dark ? 'eyebrow-dark' : 'eyebrow'" class="mb-4">{{ eyebrow }}</p>
      <component
        :is="level"
        class="h2"
        :class="dark ? 'text-white' : 'text-brand-800'"
      >{{ title }}</component>
    </div>
    <p v-if="sub" class="text-pretty lg:pb-2" :class="dark ? 'lede-dark' : 'lede'">{{ sub }}</p>
  </div>

  <div v-else :class="[center ? 'mx-auto max-w-measure text-center' : 'max-w-measure']">
    <p v-if="eyebrow" :class="dark ? 'eyebrow-dark' : 'eyebrow'" class="mb-4">{{ eyebrow }}</p>
    <component
      :is="level"
      class="h2"
      :class="dark ? 'text-white' : 'text-brand-800'"
    >{{ title }}</component>
    <p v-if="sub" class="mt-6 text-pretty" :class="dark ? 'lede-dark' : 'lede'">{{ sub }}</p>
  </div>
</template>
