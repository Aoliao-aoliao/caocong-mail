<script setup>
import GlowBlobs from '@/components/GlowBlobs.vue'
import SiteHeader from '@/components/SiteHeader.vue'
import SiteFooter from '@/components/SiteFooter.vue'
import { useI18n } from '@/i18n/index.js'

const { t } = useI18n()
</script>

<template>
  <div class="relative isolate min-h-screen overflow-x-clip">
    <!--
      proton.me paints its gradient on <body> so the colour sits behind the
      header too. Same idea here: one decorative layer spanning the top of every
      page, with the header floating transparently over it.
    -->
    <div class="pointer-events-none absolute inset-x-0 top-0 -z-10 h-[48rem]">
      <GlowBlobs variant="hero" />
    </div>


    <a
      href="#main"
      class="sr-only focus:not-sr-only focus:fixed focus:left-4 focus:top-4 focus:z-[60] focus:rounded-full focus:bg-ink-900 focus:px-5 focus:py-2.5 focus:text-sm focus:font-semibold focus:text-white"
    >{{ t('a11y.skipToContent') }}</a>

    <SiteHeader />

    <main id="main">
      <RouterView />
    </main>

    <SiteFooter />
  </div>
</template>
