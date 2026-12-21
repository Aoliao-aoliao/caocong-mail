<script setup>
import AppMock from '@/components/AppMock.vue'
import BaseIcon from '@/components/BaseIcon.vue'
import BrandMark from '@/components/BrandMark.vue'
import CheckList from '@/components/CheckList.vue'
import CtaBand from '@/components/CtaBand.vue'
import FaqAccordion from '@/components/FaqAccordion.vue'
import FeatureCard from '@/components/FeatureCard.vue'
import GlowBlobs from '@/components/GlowBlobs.vue'
import SectionHeading from '@/components/SectionHeading.vue'
import { useI18n } from '@/i18n/index.js'
import { REGISTER_URL } from '@/config.js'

const { t } = useI18n()

const VALUE_ICONS = ['layers', 'globe', 'plug', 'shieldCheck']
const PROTOCOL_ICONS = ['refresh', 'database', 'send']
const SECURITY_ICONS = ['lock', 'shieldCheck', 'key', 'user']
const GRID_ICONS = [
  'layers', 'pencil', 'folder', 'filter', 'contacts', 'trash',
  'share', 'transfer', 'chart', 'bell', 'key', 'list',
]
const DNS_RECORDS = ['MX', 'SPF', 'DKIM', 'DMARC']
// Positional, matching home.protocols.clients in both locales.
const CLIENT_MARKS = ['outlook', 'thunderbird', 'apple', 'mobile']
</script>

<template>
  <!-- Hero: centred headline over the global purple wash, product shot below. -->
  <section class="relative">
    <div class="shell pb-16 pt-12 sm:pt-16 lg:pb-20 lg:pt-20">
      <div class="mx-auto max-w-4xl text-center">
        <p class="chip mx-auto">{{ t('home.hero.eyebrow') }}</p>
        <h1 class="h1 mt-7 text-brand-800">
          {{ t('home.hero.title') }}
          <span class="text-brand-500">{{ t('home.hero.titleHighlight') }}</span>
        </h1>
        <p class="lede mx-auto mt-7 max-w-measure text-pretty">
          {{ t('home.hero.sub') }}
        </p>
        <div class="mt-10 flex flex-col items-center justify-center gap-3 sm:flex-row">
          <a :href="REGISTER_URL" class="btn-primary btn-lg w-full sm:w-auto">
            {{ t('actions.createFree') }}
            <BaseIcon name="arrowRight" :size="18" />
          </a>
          <RouterLink to="/business" class="btn-secondary btn-lg w-full sm:w-auto">
            {{ t('actions.seeBusiness') }}
          </RouterLink>
        </div>
        <p class="mt-6 text-sm text-ink-500">{{ t('home.hero.note') }}</p>
      </div>

      <div class="mx-auto mt-16 max-w-5xl">
        <AppMock />
      </div>
    </div>
  </section>

  <!-- Standards strip -->
  <section class="border-y border-ink-200/60 bg-white/70 py-10 backdrop-blur-sm dark:border-white/10 dark:bg-white/[0.03]">
    <div class="shell flex flex-col items-center gap-6 text-center">
      <p class="text-sm font-medium text-ink-500">{{ t('home.protocols.clientsTitle') }}</p>
      <ul class="flex flex-wrap items-center justify-center gap-x-12 gap-y-5">
        <li
          v-for="(client, i) in t('home.protocols.clients')"
          :key="client"
          class="flex items-center gap-2.5 text-base font-semibold tracking-tight text-ink-400 transition-colors hover:text-ink-600"
        >
          <BrandMark :name="CLIENT_MARKS[i]" :size="24" class="shrink-0" />
          <span>{{ client }}</span>
        </li>
      </ul>
    </div>
  </section>

  <!-- Value props -->
  <section class="section">
    <div class="shell">
      <SectionHeading split :title="t('home.values.title')" :sub="t('home.values.sub')" />
      <div v-reveal.stagger class="mt-14 grid gap-6 sm:grid-cols-2 lg:grid-cols-4">
        <FeatureCard
          v-for="(item, i) in t('home.values.items')"
          :key="item.title"
          :icon="VALUE_ICONS[i]"
          :title="item.title"
          :desc="item.desc"
        />
      </div>
    </div>
  </section>

  <!-- For individuals -->
  <section id="individuals" class="section canvas-tint">
    <div class="shell grid items-center gap-14 lg:grid-cols-2 lg:gap-20">
      <div>
        <p class="eyebrow mb-4">{{ t('home.individuals.eyebrow') }}</p>
        <h2 class="h2 text-brand-800">{{ t('home.individuals.title') }}</h2>
        <p class="lede mt-6 text-pretty">{{ t('home.individuals.sub') }}</p>
        <div class="mt-10">
          <CheckList :items="t('home.individuals.bullets')" />
        </div>
        <RouterLink to="/features" class="btn-primary mt-10">
          {{ t('actions.seeFeatures') }}
          <BaseIcon name="arrowRight" :size="16" />
        </RouterLink>
      </div>

      <div v-reveal.stagger class="grid gap-4 sm:grid-cols-2">
        <div
          v-for="(item, i) in t('home.grid.items').slice(0, 6)"
          :key="item.title"
          class="card-tile"
        >
          <span class="icon-tile-soft h-10 w-10">
            <BaseIcon :name="GRID_ICONS[i]" :size="19" />
          </span>
          <p class="mt-4 text-[0.9375rem] font-semibold text-ink-900">{{ item.title }}</p>
          <p class="mt-1.5 text-[0.8125rem] leading-relaxed text-ink-500">{{ item.desc }}</p>
        </div>
      </div>
    </div>
  </section>

  <!-- For business -->
  <section id="business" class="section">
    <div class="shell grid items-center gap-14 lg:grid-cols-2 lg:gap-20">
      <div class="order-2 lg:order-1">
        <div class="card p-8 sm:p-10">
          <div class="flex items-center gap-3.5">
            <span class="icon-tile"><BaseIcon name="globe" :size="21" /></span>
            <p class="font-mono text-[0.9375rem] font-medium text-ink-800">{{ t('home.business.domainExample') }}</p>
          </div>
          <ul class="mt-8 space-y-3">
            <li
              v-for="record in DNS_RECORDS"
              :key="record"
              class="flex items-center gap-4 rounded-2xl border border-ink-200/70 bg-ink-50/70 px-5 py-3.5"
            >
              <span class="w-16 shrink-0 font-mono text-xs font-semibold text-ink-700">{{ record }}</span>
              <span class="h-1.5 flex-1 rounded-full bg-ink-200">
                <span class="block h-full w-full rounded-full bg-brand-500"></span>
              </span>
              <span class="flex h-6 w-6 items-center justify-center rounded-full bg-brand-500 text-white">
                <BaseIcon name="check" :size="13" stroke-width="2.6" />
              </span>
            </li>
          </ul>
        </div>
      </div>

      <div class="order-1 lg:order-2">
        <p class="eyebrow mb-4">{{ t('home.business.eyebrow') }}</p>
        <h2 class="h2 text-brand-800">{{ t('home.business.title') }}</h2>
        <p class="lede mt-6 text-pretty">{{ t('home.business.sub') }}</p>
        <div class="mt-10">
          <CheckList :items="t('home.business.bullets')" />
        </div>
        <RouterLink to="/business" class="btn-primary mt-10">
          {{ t('actions.seeBusiness') }}
          <BaseIcon name="arrowRight" :size="16" />
        </RouterLink>
      </div>
    </div>
  </section>

  <!-- Protocols -->
  <section id="protocols" class="on-dark canvas-deep relative overflow-hidden">
    <GlowBlobs variant="band" />
    <div class="shell section relative">
      <SectionHeading
        center
        dark
        :eyebrow="t('home.protocols.eyebrow')"
        :title="t('home.protocols.title')"
        :sub="t('home.protocols.sub')"
      />
      <div v-reveal.stagger class="mt-16 grid gap-6 sm:grid-cols-3">
        <div v-for="(item, i) in t('home.protocols.items')" :key="item.name" class="card-dark">
          <span class="icon-tile-dark"><BaseIcon :name="PROTOCOL_ICONS[i]" :size="21" /></span>
          <div class="mt-6 flex flex-wrap items-baseline gap-2.5">
            <h3 class="text-lg font-semibold text-white">{{ item.name }}</h3>
            <span class="font-mono text-xs text-brand-300">{{ item.ports }}</span>
          </div>
          <p class="mt-3 text-[0.9375rem] leading-[1.7] text-brand-200">{{ item.desc }}</p>
        </div>
      </div>

      <!-- The client list itself already ran as a logo strip under the hero, so
           this panel carries the app-password point instead of repeating it. -->
      <div class="mt-8 flex flex-col gap-5 rounded-card border border-white/10 bg-white/[0.04] p-8 sm:flex-row sm:items-start sm:gap-7">
        <span class="icon-tile-dark"><BaseIcon name="key" :size="20" /></span>
        <div>
          <p class="text-base font-semibold text-white">{{ t('home.protocols.noteTitle') }}</p>
          <p class="mt-2.5 max-w-3xl text-[0.9375rem] leading-[1.7] text-brand-200">{{ t('home.protocols.note') }}</p>
        </div>
      </div>
    </div>
  </section>

  <!-- Security -->
  <section id="security" class="section">
    <div class="shell">
      <SectionHeading
        center
        :eyebrow="t('home.security.eyebrow')"
        :title="t('home.security.title')"
        :sub="t('home.security.sub')"
      />
      <div v-reveal.stagger class="mt-16 grid gap-6 sm:grid-cols-2 lg:grid-cols-4">
        <FeatureCard
          v-for="(item, i) in t('home.security.items')"
          :key="item.title"
          :icon="SECURITY_ICONS[i]"
          :title="item.title"
          :desc="item.desc"
        />
      </div>

      <div class="mt-10 rounded-panel bg-brand-50 p-8 sm:p-12 dark:bg-white/[0.03]">
        <div class="flex flex-col items-start gap-6 sm:flex-row sm:gap-8">
          <span class="icon-tile h-12 w-12"><BaseIcon name="shieldCheck" :size="22" /></span>
          <div>
            <h3 class="text-xl font-semibold text-ink-900">{{ t('home.security.commitmentTitle') }}</h3>
            <p class="mt-3 max-w-3xl text-base leading-[1.7] text-ink-700">{{ t('home.security.commitmentBody') }}</p>
            <RouterLink to="/security" class="link-arrow mt-6">
              {{ t('actions.seeSecurity') }}
              <BaseIcon name="arrowRight" :size="16" />
            </RouterLink>
          </div>
        </div>
      </div>
    </div>
  </section>

  <!-- Feature grid -->
  <section class="section canvas-tint">
    <div class="shell">
      <SectionHeading split :title="t('home.grid.title')" :sub="t('home.grid.sub')" />
      <div v-reveal.stagger class="mt-14 grid gap-5 sm:grid-cols-2 lg:grid-cols-3">
        <div
          v-for="(item, i) in t('home.grid.items')"
          :key="item.title"
          class="card-tile flex gap-4"
        >
          <span class="icon-tile-soft h-10 w-10"><BaseIcon :name="GRID_ICONS[i]" :size="19" /></span>
          <div>
            <p class="text-[0.9375rem] font-semibold text-ink-900">{{ item.title }}</p>
            <p class="mt-1.5 text-[0.8125rem] leading-relaxed text-ink-500">{{ item.desc }}</p>
          </div>
        </div>
      </div>
    </div>
  </section>

  <!-- FAQ -->
  <section class="section">
    <div class="shell">
      <SectionHeading center :title="t('home.faq.title')" :sub="t('home.faq.sub')" />
      <div class="mx-auto mt-14 max-w-measure">
        <FaqAccordion :items="t('home.faq.items')" id-prefix="home-faq" />
      </div>
    </div>
  </section>

  <CtaBand :title="t('home.cta.title')" :sub="t('home.cta.sub')" secondary="pricing" />
</template>
