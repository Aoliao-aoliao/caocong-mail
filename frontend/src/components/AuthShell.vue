<script setup>
// Sign-in chrome, modelled on account.proton.me: a flat lavender canvas, the
// wordmark parked in the top-left corner, and one left-aligned white card.
// Note this deliberately differs from the marketing site in ../../website,
// which uses centred text and pill buttons — Proton splits the two the same way.
import BrandMark from '@/components/BrandMark.vue'
import LangSwitch from '@/components/LangSwitch.vue'

defineProps({
  title: { type: String, required: true },
  sub: { type: String, default: '' },
})
</script>

<template>
  <div class="auth-canvas h-dvh overflow-y-auto">
    <div class="flex min-h-dvh flex-col px-4 py-6 sm:px-8">
      <div class="flex items-start justify-between gap-4">
        <BrandMark external-link="/" size="lg" name-class="text-primary" class="w-fit" />
        <LangSwitch />
      </div>

      <!-- anchored rather than centred so the card does not jump between
           login / register / reset, which have different heights -->
      <div class="flex flex-1 flex-col items-center justify-start pb-8 pt-[max(2rem,6vh)]">
        <div class="w-full max-w-[27rem]">
          <div class="rounded-3xl bg-card px-6 py-8 shadow-[0_2px_8px_-2px_rgba(27,19,64,.06),0_24px_60px_-24px_rgba(27,19,64,.22)] sm:px-10 sm:py-10 dark:border dark:border-border">
            <h1 class="text-2xl font-bold tracking-tight text-foreground">{{ title }}</h1>
            <p v-if="sub" class="mt-2 text-sm leading-relaxed text-muted-foreground">{{ sub }}</p>

            <div class="mt-7">
              <slot />
            </div>
          </div>

          <div v-if="$slots.footer" class="mt-7 text-center text-xs leading-relaxed text-muted-foreground">
            <slot name="footer" />
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<!-- .auth-canvas is styled in assets/styles/main.css rather than here: a
     scoped block is unlayered, and an unlayered rule beats anything inside
     @layer base no matter how specific, so a scoped light background would
     always win over the .dark override. -->
