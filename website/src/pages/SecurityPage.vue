<script setup>
import BaseIcon from '@/components/BaseIcon.vue'
import CtaBand from '@/components/CtaBand.vue'
import FeatureCard from '@/components/FeatureCard.vue'
import PageHero from '@/components/PageHero.vue'
import { useI18n } from '@/i18n/index.js'

const { t } = useI18n()

const GROUP_ICONS = ['lock', 'filter', 'shieldCheck', 'key']
const ITEM_ICONS = [
  ['send', 'refresh', 'globe'],
  ['ban', 'eye', 'list'],
  ['key', 'shieldCheck', 'gauge', 'clock'],
  ['lock', 'gauge', 'layers', 'list'],
]

// Groups hold 3-4 cards; on the wide layout a fixed 4-column track would leave
// visible holes, so the row is sized to the group.
const gridCols = (n) => (n >= 4 ? 'lg:grid-cols-4' : n === 3 ? 'lg:grid-cols-3' : '')
</script>

<template>
  <PageHero
    :eyebrow="t('security.hero.eyebrow')"
    :title="t('security.hero.title')"
    :sub="t('security.hero.sub')"
    :with-cta="false"
  />

  <section class="section">
    <div class="shell">
      <div class="rounded-card border border-brand-200/70 bg-brand-50 p-7 sm:p-9 dark:border-white/10 dark:bg-white/[0.03]">
        <div class="flex flex-col gap-5 sm:flex-row sm:items-start sm:gap-6">
          <span class="icon-tile"><BaseIcon name="shieldCheck" :size="20" /></span>
          <div>
            <h2 class="text-xl font-semibold text-ink-900 sm:text-2xl">{{ t('security.commitment.title') }}</h2>
            <p class="mt-3 max-w-measure text-base leading-[1.7] text-ink-700">{{ t('security.commitment.body') }}</p>
          </div>
        </div>
      </div>

      <div class="mt-20 space-y-20 lg:space-y-24">
        <div v-for="(group, gi) in t('security.groups')" :key="group.title">
          <div class="flex items-start gap-4">
            <span class="icon-tile-soft mt-1"><BaseIcon :name="GROUP_ICONS[gi]" :size="20" /></span>
            <div>
              <h2 class="text-2xl font-semibold text-ink-900 sm:text-3xl">{{ group.title }}</h2>
              <p class="mt-2 text-base leading-[1.6] text-ink-600">{{ group.desc }}</p>
            </div>
          </div>
          <div v-reveal.stagger class="mt-9 grid gap-5 sm:grid-cols-2" :class="gridCols(group.items.length)">
            <FeatureCard
              v-for="(item, ii) in group.items"
              :key="item.title"
              :icon="(ITEM_ICONS[gi] || [])[ii] || 'shield'"
              :title="item.title"
              :desc="item.desc"
            />
          </div>
        </div>
      </div>
    </div>
  </section>

  <CtaBand :title="t('security.cta.title')" :sub="t('security.cta.sub')" />
</template>
