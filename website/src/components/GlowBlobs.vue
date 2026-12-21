<script setup>
// Decorative background fields. proton.me layers a few heavily blurred,
// mostly off-canvas colour rectangles over a white page; these are pure CSS so
// the site still works with no external assets.
defineProps({
  variant: { type: String, default: 'hero' },
})
</script>

<template>
  <div class="absolute inset-0 overflow-hidden" aria-hidden="true">
    <!-- Light hero: big purple wash bleeding in from both edges. -->
    <template v-if="variant === 'hero'">
      <div class="blob -left-[26rem] -top-48 h-[44rem] w-[34rem] animate-drift bg-brand-500/25"></div>
      <div class="blob -right-[22rem] -top-32 h-[36rem] w-[38rem] animate-drift bg-brand-400/[0.18] [animation-delay:-6s]"></div>
      <div class="blob -right-[16rem] top-72 h-[22rem] w-[26rem] bg-rose-500/[0.10]"></div>
      <div class="blob left-1/3 -top-64 h-[28rem] w-[32rem] bg-brand-300/[0.14]"></div>
    </template>

    <!-- Light page header: same idea, dialled down. -->
    <template v-else-if="variant === 'page'">
      <div class="blob -left-[18rem] -top-52 h-[34rem] w-[30rem] bg-brand-500/30"></div>
      <div class="blob -right-[16rem] -top-40 h-[30rem] w-[32rem] bg-brand-400/20"></div>
    </template>

    <!-- Dark band sitting on top of .canvas-deep. -->
    <template v-else>
      <div class="blob -left-40 -top-40 h-[30rem] w-[30rem] bg-brand-500/35"></div>
      <div class="blob -right-32 -bottom-48 h-[28rem] w-[32rem] bg-brand-400/25"></div>
    </template>
  </div>
</template>
