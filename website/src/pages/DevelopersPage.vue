<script setup>
import BaseIcon from '@/components/BaseIcon.vue'
import CtaBand from '@/components/CtaBand.vue'
import FeatureCard from '@/components/FeatureCard.vue'
import PageHero from '@/components/PageHero.vue'
import SectionHeading from '@/components/SectionHeading.vue'
import { useI18n } from '@/i18n/index.js'

const { t } = useI18n()

const API_ICONS = ['code', 'key', 'lock']
const AUTOMATION_ICONS = ['send', 'database', 'refresh']
</script>

<template>
  <PageHero
    :eyebrow="t('developers.hero.eyebrow')"
    :title="t('developers.hero.title')"
    :sub="t('developers.hero.sub')"
    :with-cta="false"
  />

  <section class="section">
    <div class="shell grid gap-12 lg:grid-cols-2 lg:gap-16">
      <div class="min-w-0">
        <p class="eyebrow">{{ t('developers.api.eyebrow') }}</p>
        <h2 class="h2 mt-3 text-brand-800">{{ t('developers.api.title') }}</h2>
        <p class="lede mt-4 text-pretty">{{ t('developers.api.sub') }}</p>
        <ul class="mt-10 space-y-6">
          <li v-for="(item, i) in t('developers.api.items')" :key="item.title" class="flex items-start gap-4">
            <span class="icon-tile-soft"><BaseIcon :name="API_ICONS[i]" :size="20" /></span>
            <div>
              <h3 class="text-lg font-semibold text-ink-900">{{ item.title }}</h3>
              <p class="mt-1.5 text-[0.9375rem] leading-[1.7] text-ink-600">{{ item.desc }}</p>
            </div>
          </li>
        </ul>
      </div>

      <div class="min-w-0">
        <div class="on-dark canvas-night overflow-hidden rounded-card border border-white/10 shadow-lift">
          <div class="flex items-center gap-2 border-b border-white/10 px-5 py-3">
            <BaseIcon name="terminal" :size="16" class="text-brand-200" />
            <p class="text-xs font-medium text-ink-200">{{ t('developers.api.sampleTitle') }}</p>
          </div>
          <pre class="overflow-x-auto px-5 py-5 font-mono text-[12.5px] leading-6 text-ink-100"><code>{{ t('developers.api.sample').join('\n') }}</code></pre>
        </div>
        <p class="mt-3 text-xs leading-relaxed text-ink-400">{{ t('developers.api.sampleNote') }}</p>
      </div>
    </div>
  </section>

  <section id="protocols" class="section scroll-mt-24 canvas-tint">
    <div class="shell">
      <SectionHeading
        :eyebrow="t('developers.protocols.eyebrow')"
        :title="t('developers.protocols.title')"
        :sub="t('developers.protocols.sub')"
      />

      <div class="mt-12 overflow-x-auto rounded-card border border-ink-200/70 bg-white shadow-card dark:border-white/10 dark:bg-white/[0.03] dark:shadow-none">
        <table class="w-full min-w-[36rem] border-collapse text-left">
          <caption class="sr-only">{{ t('developers.protocols.title') }}</caption>
          <thead>
            <tr class="border-b border-ink-200/70 bg-brand-50/60 dark:border-white/10 dark:bg-white/[0.04]">
              <th scope="col" class="px-5 py-3.5 text-xs font-semibold uppercase tracking-[0.12em] text-ink-500 sm:px-6">{{ t('developers.protocols.headers.protocol') }}</th>
              <th scope="col" class="px-5 py-3.5 text-xs font-semibold uppercase tracking-[0.12em] text-ink-500 sm:px-6">{{ t('developers.protocols.headers.port') }}</th>
              <th scope="col" class="px-5 py-3.5 text-xs font-semibold uppercase tracking-[0.12em] text-ink-500 sm:px-6">{{ t('developers.protocols.headers.encryption') }}</th>
              <th scope="col" class="px-5 py-3.5 text-xs font-semibold uppercase tracking-[0.12em] text-ink-500 sm:px-6">{{ t('developers.protocols.headers.usage') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="row in t('developers.protocols.rows')" :key="`${row.protocol}-${row.port}`" class="border-t border-ink-200/70">
              <th scope="row" class="px-5 py-3.5 font-mono text-sm font-semibold text-ink-900 sm:px-6">{{ row.protocol }}</th>
              <td class="px-5 py-3.5 font-mono text-sm text-brand-700 sm:px-6">{{ row.port }}</td>
              <td class="px-5 py-3.5 text-sm text-ink-600 sm:px-6">{{ row.encryption }}</td>
              <td class="px-5 py-3.5 text-sm text-ink-600 sm:px-6">{{ row.usage }}</td>
            </tr>
          </tbody>
        </table>
      </div>

      <p class="mt-5 text-xs leading-relaxed text-ink-400">{{ t('developers.protocols.hostNote') }}</p>
    </div>
  </section>

  <section class="section">
    <div class="shell">
      <SectionHeading center :title="t('developers.automation.title')" />
      <div class="mt-12 grid gap-5 sm:grid-cols-3">
        <FeatureCard
          v-for="(item, i) in t('developers.automation.items')"
          :key="item.title"
          :icon="AUTOMATION_ICONS[i]"
          :title="item.title"
          :desc="item.desc"
        />
      </div>
    </div>
  </section>

  <CtaBand :title="t('developers.cta.title')" :sub="t('developers.cta.sub')" />
</template>
