<script setup>
import BaseIcon from '@/components/BaseIcon.vue'
import GlowBlobs from '@/components/GlowBlobs.vue'
import { useI18n } from '@/i18n/index.js'

const { t } = useI18n()
</script>

<template>
  <section class="on-dark canvas-deep relative overflow-hidden">
    <GlowBlobs variant="band" />
    <div class="shell relative flex min-h-[30rem] flex-col items-center justify-center py-24 text-center">
      <p class="font-mono text-5xl font-semibold text-brand-300">{{ t('notFound.code') }}</p>
      <h1 class="h2 mt-5 text-white">{{ t('notFound.title') }}</h1>
      <p class="lede-dark mt-4 max-w-md">{{ t('notFound.sub') }}</p>
      <div class="mt-8 flex flex-col gap-3 sm:flex-row">
        <RouterLink to="/" class="btn-invert btn-lg">
          {{ t('actions.backHome') }}
          <BaseIcon name="arrowRight" :size="18" />
        </RouterLink>
        <RouterLink to="/features" class="btn-ghost-dark btn-lg">{{ t('actions.seeFeatures') }}</RouterLink>
      </div>
    </div>
  </section>
</template>
