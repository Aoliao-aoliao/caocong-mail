<script setup>
import BaseIcon from '@/components/BaseIcon.vue'
import CtaBand from '@/components/CtaBand.vue'
import FeatureCard from '@/components/FeatureCard.vue'
import PageHero from '@/components/PageHero.vue'
import SectionHeading from '@/components/SectionHeading.vue'
import { useI18n } from '@/i18n/index.js'

const { t } = useI18n()

const PILLAR_ICONS = ['globe', 'users', 'gauge', 'server']
const ORG_ICONS = ['users', 'database', 'key', 'share']
const DELIVER_ICONS = ['send', 'list', 'gauge', 'ban']
const ADMIN_ICONS = ['user', 'globe', 'layers', 'terminal']
</script>

<template>
  <PageHero
    :eyebrow="t('business.hero.eyebrow')"
    :title="t('business.hero.title')"
    :sub="t('business.hero.sub')"
  />

  <section class="section">
    <div class="shell">
      <SectionHeading center :title="t('business.pillars.title')" />
      <div v-reveal.stagger class="mt-12 grid gap-5 sm:grid-cols-2 lg:grid-cols-4">
        <FeatureCard
          v-for="(item, i) in t('business.pillars.items')"
          :key="item.title"
          :icon="PILLAR_ICONS[i]"
          :title="item.title"
          :desc="item.desc"
        />
      </div>
    </div>
  </section>

  <section id="dns" class="section scroll-mt-24 canvas-tint">
    <div class="shell">
      <SectionHeading
        :eyebrow="t('business.dns.eyebrow')"
        :title="t('business.dns.title')"
        :sub="t('business.dns.sub')"
      />

      <ol v-reveal.stagger class="mt-12 grid gap-5 sm:grid-cols-2 lg:grid-cols-4">
        <li v-for="(step, i) in t('business.dns.steps')" :key="step.title" class="card h-full">
          <span class="flex h-8 w-8 items-center justify-center rounded-full bg-brand-500 text-xs font-semibold text-white">
            {{ i + 1 }}
          </span>
          <h3 class="mt-5 text-lg font-semibold text-ink-900">{{ step.title }}</h3>
          <p class="mt-2.5 text-[0.9375rem] leading-[1.7] text-ink-600">{{ step.desc }}</p>
        </li>
      </ol>

      <div class="mt-10 overflow-hidden rounded-card border border-ink-200/70 bg-white shadow-card dark:border-white/10 dark:bg-white/[0.04] dark:shadow-none">
        <p class="border-b border-ink-200/70 px-6 py-4 text-sm font-semibold text-ink-900">
          {{ t('business.dns.recordsTitle') }}
        </p>
        <ul class="divide-y divide-ink-200/70">
          <li
            v-for="record in t('business.dns.records')"
            :key="record.type"
            class="flex flex-col gap-1 px-6 py-4 sm:flex-row sm:items-center sm:gap-6"
          >
            <span class="w-20 shrink-0 font-mono text-sm font-semibold text-brand-700">{{ record.type }}</span>
            <span class="text-sm leading-relaxed text-ink-600">{{ record.desc }}</span>
          </li>
        </ul>
      </div>
    </div>
  </section>

  <section id="organisation" class="section scroll-mt-24">
    <div class="shell">
      <SectionHeading
        :eyebrow="t('business.org.eyebrow')"
        :title="t('business.org.title')"
        :sub="t('business.org.sub')"
      />
      <div v-reveal.stagger class="mt-12 grid gap-5 sm:grid-cols-2 lg:grid-cols-4">
        <FeatureCard
          v-for="(item, i) in t('business.org.items')"
          :key="item.title"
          :icon="ORG_ICONS[i]"
          :title="item.title"
          :desc="item.desc"
        />
      </div>
    </div>
  </section>

  <section id="deliverability" class="on-dark canvas-deep relative scroll-mt-24 overflow-hidden">
    <div class="shell section relative">
      <SectionHeading
        dark
        :eyebrow="t('business.deliverability.eyebrow')"
        :title="t('business.deliverability.title')"
        :sub="t('business.deliverability.sub')"
      />
      <div v-reveal.stagger class="mt-12 grid gap-5 sm:grid-cols-2 lg:grid-cols-4">
        <FeatureCard
          v-for="(item, i) in t('business.deliverability.items')"
          :key="item.title"
          dark
          :icon="DELIVER_ICONS[i]"
          :title="item.title"
          :desc="item.desc"
        />
      </div>
    </div>
  </section>

  <section id="admin" class="section scroll-mt-24">
    <div class="shell">
      <SectionHeading
        :eyebrow="t('business.admin.eyebrow')"
        :title="t('business.admin.title')"
        :sub="t('business.admin.sub')"
      />
      <div v-reveal.stagger class="mt-12 grid gap-5 sm:grid-cols-2 lg:grid-cols-4">
        <div v-for="(item, i) in t('business.admin.items')" :key="item.title" class="card h-full">
          <span class="icon-tile"><BaseIcon :name="ADMIN_ICONS[i]" :size="20" /></span>
          <h3 class="mt-5 text-lg font-semibold text-ink-900">{{ item.title }}</h3>
          <p class="mt-2.5 text-[0.9375rem] leading-[1.7] text-ink-600">{{ item.desc }}</p>
        </div>
      </div>
    </div>
  </section>

  <CtaBand :title="t('business.cta.title')" :sub="t('business.cta.sub')" />
</template>
