<script setup>
import BaseIcon from '@/components/BaseIcon.vue'
import { useI18n } from '@/i18n/index.js'
import { REGISTER_URL } from '@/config.js'

defineProps({
  eyebrow: { type: String, default: '' },
  title: { type: String, required: true },
  sub: { type: String, default: '' },
  withCta: { type: Boolean, default: true },
})

const { t } = useI18n()
</script>

<template>
  <section class="relative">
    <div class="shell relative pb-2 pt-16 sm:pb-4 sm:pt-24 lg:pb-6 lg:pt-28">
      <div class="mx-auto max-w-measure text-center">
        <p v-if="eyebrow" class="eyebrow mb-5">{{ eyebrow }}</p>
        <h1 class="h1 text-brand-800">{{ title }}</h1>
        <p v-if="sub" class="lede mx-auto mt-7 text-pretty">{{ sub }}</p>
        <div v-if="withCta" class="mt-10 pb-4 flex flex-col items-center justify-center gap-3 sm:flex-row">
          <a :href="REGISTER_URL" class="btn-primary btn-lg w-full sm:w-auto">
            {{ t('actions.getStarted') }}
            <BaseIcon name="arrowRight" :size="18" />
          </a>
          <RouterLink to="/pricing" class="btn-secondary btn-lg w-full sm:w-auto">
            {{ t('actions.seePricing') }}
          </RouterLink>
        </div>
      </div>
    </div>
  </section>
</template>
