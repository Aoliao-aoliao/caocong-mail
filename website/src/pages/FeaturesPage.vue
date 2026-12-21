<script setup>
import BaseIcon from '@/components/BaseIcon.vue'
import CtaBand from '@/components/CtaBand.vue'
import FeatureCard from '@/components/FeatureCard.vue'
import PageHero from '@/components/PageHero.vue'
import { useI18n } from '@/i18n/index.js'

const { t } = useI18n()

const GROUP_ICONS = ['pencil', 'filter', 'users', 'plug', 'bell', 'shield']
const ITEM_ICONS = [
  ['pencil', 'paperclip', 'clock', 'send'],
  ['folder', 'filter', 'contacts', 'trash'],
  ['layers', 'share', 'transfer', 'chart'],
  ['refresh', 'database', 'send', 'key'],
  ['bell', 'chart'],
  ['lock', 'list', 'shieldCheck'],
]

// Groups hold 2-4 cards; on the wide layout a fixed 4-column track would leave
// visible holes, so the row is sized to the group.
const gridCols = (n) => (n >= 4 ? 'lg:grid-cols-4' : n === 3 ? 'lg:grid-cols-3' : '')
</script>

<template>
  <PageHero
    :eyebrow="t('features.hero.eyebrow')"
    :title="t('features.hero.title')"
    :sub="t('features.hero.sub')"
  />

  <section class="section">
    <div class="shell space-y-20 lg:space-y-24">
      <div v-for="(group, gi) in t('features.groups')" :key="group.title">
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
            :icon="(ITEM_ICONS[gi] || [])[ii] || 'sparkles'"
            :title="item.title"
            :desc="item.desc"
          />
        </div>
      </div>
    </div>
  </section>

  <CtaBand :title="t('features.cta.title')" :sub="t('features.cta.sub')" secondary="pricing" />
</template>
