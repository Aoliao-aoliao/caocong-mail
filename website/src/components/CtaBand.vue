<script setup>
import GlowBlobs from '@/components/GlowBlobs.vue'
import BaseIcon from '@/components/BaseIcon.vue'
import { useI18n } from '@/i18n/index.js'
import { REGISTER_URL } from '@/config.js'

const props = defineProps({
  title: { type: String, required: true },
  sub: { type: String, default: '' },
  secondary: { type: String, default: 'pricing' },
})

const { t } = useI18n()
</script>

<template>
  <section class="on-dark section">
    <div class="shell">
      <div class="canvas-deep relative overflow-hidden rounded-hero px-6 py-20 text-center sm:px-16 sm:py-28">
        <GlowBlobs variant="band" />
        <div class="relative mx-auto max-w-measure">
          <h2 class="h2 text-white">{{ title }}</h2>
          <p v-if="sub" class="lede-dark mx-auto mt-6 text-pretty">{{ sub }}</p>
          <div class="mt-10 flex flex-col items-center justify-center gap-3 sm:flex-row">
            <a :href="REGISTER_URL" class="btn-invert btn-lg w-full sm:w-auto">
              {{ t('actions.getStarted') }}
              <BaseIcon name="arrowRight" :size="18" />
            </a>
            <RouterLink to="/pricing" class="btn-ghost-dark btn-lg w-full sm:w-auto">
              {{ t('actions.seePricing') }}
            </RouterLink>
          </div>
        </div>
      </div>
    </div>
  </section>
</template>
