<script setup>
import { useI18n } from '@/i18n/index.js'

const props = defineProps({
  // 'terms' | 'privacy'
  docKey: { type: String, required: true },
})

const { t } = useI18n()
const base = `legal.${props.docKey}`
</script>

<template>
  <article class="section">
    <div class="shell max-w-3xl">
	  <h1 class="h2 text-brand-800">{{ t(`${base}.title`) }}</h1>
      <p class="mt-3 text-xs text-ink-400">
        {{ t('legal.lastUpdated') }}: {{ t('legal.lastUpdatedValue') }}
      </p>

      <p class="prose-page mt-8">{{ t(`${base}.intro`) }}</p>

      <div class="mt-10 space-y-8">
        <section v-for="section in t(`${base}.sections`)" :key="section.title">
          <h2 class="text-lg font-semibold text-ink-900">{{ section.title }}</h2>
          <p class="prose-page mt-2">{{ section.body }}</p>
        </section>
      </div>
    </div>
  </article>
</template>
