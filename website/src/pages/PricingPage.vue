<script setup>
import { onMounted } from 'vue'
import BaseIcon from '@/components/BaseIcon.vue'
import CtaBand from '@/components/CtaBand.vue'
import FaqAccordion from '@/components/FaqAccordion.vue'
import PageHero from '@/components/PageHero.vue'
import SectionHeading from '@/components/SectionHeading.vue'
import { useI18n } from '@/i18n/index.js'
import { APP_URL, REGISTER_URL } from '@/config.js'
import { comparison, plans } from '@/data/pricing.js'
import { livePricing, loadLivePricing } from '@/data/livePricing.js'

const { t, pick } = useI18n()

onMounted(loadLivePricing)

/**
 * ctaHref sends a paid tier straight to the checkout page for the published
 * plan behind the card; the app's auth guard handles a signed-out visitor by
 * asking them to sign in and returning them to checkout.
 */
function ctaHref(id) {
  const plan = livePlan(id)
  if (!plan || !plan.id) return REGISTER_URL
  return `${APP_URL}/manage/checkout?plan=${encodeURIComponent(plan.id)}`
}

function isBool(value) {
  return typeof value === 'boolean'
}

function fill(key, value) {
  return String(t(key)).replace('{n}', value)
}

/** livePlan returns the published plan behind a tier card, if the API answered. */
function livePlan(id) {
  return livePricing.value ? livePricing.value[id] || null : null
}

/**
 * priceLabel renders the headline price, preferring CNY over energy points. A
 * tier with several published plans shows its entry price as a "from" price,
 * because the card can only carry one number.
 */
function priceLabel(id) {
  const plan = livePlan(id)
  if (!plan) return null
  let label = null
  if (plan.price_cny_cents > 0) label = `¥${formatYuan(plan.price_cny_cents)}`
  else if (plan.price_points > 0) label = fill('pricing.pointsPrice', plan.price_points)
  if (!label) return null
  return tierPlanCount(id) > 1 ? fill('pricing.fromPrice', label) : label
}

/**
 * fallbackLabel renders the headline price from the static table, for SSR and
 * for the rare case where the pricing API does not answer.
 */
function fallbackLabel(plan) {
  const fb = plan.fallbackPrice
  if (!fb) return ''
  return fb.from ? fill('pricing.fromPrice', fb.amount) : fb.amount
}

/** tierPlanCount counts the published plans behind a tier card. */
function tierPlanCount(id) {
  const data = livePricing.value
  if (!data) return 0
  if (id === 'business') return data.businessPlans.length
  if (id === 'pro') return data.personalPlans.length
  return 0
}

/** priceSuffix renders the billing period of the published plan. */
function priceSuffix(id) {
  const plan = livePlan(id)
  if (!plan) return ''
  if (plan.period_days === 365) return t('pricing.perYear')
  if (plan.period_days === 30) return t('pricing.perMonth')
  return fill('pricing.perDays', plan.period_days)
}

/** altPrice shows the energy price alongside a CNY headline price. */
function altPrice(id) {
  const plan = livePlan(id)
  if (!plan || plan.price_cny_cents <= 0 || plan.price_points <= 0) return ''
  return fill('pricing.orPoints', plan.price_points)
}

function formatYuan(cents) {
  return (cents / 100).toFixed(2).replace(/\.00$/, '')
}

function storageLabel(mb) {
  if (!mb) return null
  return mb >= 1024 ? fill('pricing.unitStorageGB', +(mb / 1024).toFixed(1)) : fill('pricing.unitStorageMB', mb)
}

/**
 * liveQuota resolves one comparison-table cell from the published plans. Rows
 * are tagged with `quota` in pricing.js; anything the API does not know about
 * keeps its static placeholder.
 */
function liveQuota(quota, planId) {
  const data = livePricing.value
  if (!quota || !data) return null
  const source = planId === 'free' ? data.free : livePlan(planId)
  if (!source) return null
  if (quota === 'mailboxes') {
    const n = planId === 'free' ? source.mailboxes : source.max_mailboxes
    return n ? fill('pricing.unitMailboxes', n) : null
  }
  if (quota === 'storage') return storageLabel(source.storage_mb)
  if (quota === 'send') {
    const n = source.send_per_day
    return n ? fill('pricing.unitPerDay', n) : null
  }
  return null
}
</script>

<template>
  <PageHero
    :eyebrow="t('pricing.hero.eyebrow')"
    :title="t('pricing.hero.title')"
    :sub="t('pricing.hero.sub')"
    :with-cta="false"
  />

  <section class="section">
    <div class="shell">
      <div v-reveal.stagger class="grid gap-6 lg:grid-cols-3">
        <div
          v-for="plan in plans"
          :key="plan.id"
          class="relative flex h-full flex-col rounded-card border p-7 sm:p-9"
          :class="plan.highlighted
            ? 'border-brand-300 bg-brand-50/70 shadow-lift ring-1 ring-brand-200 dark:border-brand-400/40 dark:bg-white/[0.06] dark:ring-brand-400/30'
            : 'border-ink-200/70 bg-white shadow-card dark:border-white/10 dark:bg-white/[0.04] dark:shadow-none'"
        >
          <span
            v-if="plan.highlighted"
            class="absolute -top-3 left-6 rounded-full bg-brand-600 px-3 py-1 text-[11px] font-semibold text-white"
          >{{ t('pricing.mostPopular') }}</span>

          <p class="text-xs font-semibold uppercase tracking-[0.14em] text-ink-400">{{ pick(plan.audience) }}</p>
          <h2 class="mt-2 text-2xl font-semibold text-ink-900">{{ pick(plan.name) }}</h2>
          <p class="mt-2 min-h-[3rem] text-sm leading-relaxed text-ink-500">{{ pick(plan.tagline) }}</p>

          <!-- Fixed height: a one-line price next to a two-line one would start
               the three feature lists at three different heights. -->
          <div class="mt-6 flex min-h-[7rem] flex-col justify-center border-y border-ink-200/70 py-5">
            <p v-if="plan.price === 0" class="flex items-baseline gap-1.5">
              <span class="tnum text-3xl font-semibold text-ink-900">{{ t('pricing.freePrice') }}</span>
              <span class="text-sm text-ink-400">{{ t('pricing.perMonth') }}</span>
            </p>
            <p v-else-if="priceLabel(plan.id)" class="flex flex-col">
              <span class="flex items-baseline gap-1.5">
                <span class="tnum text-3xl font-semibold text-ink-900">{{ priceLabel(plan.id) }}</span>
                <span class="text-sm text-ink-400">{{ priceSuffix(plan.id) }}</span>
              </span>
              <span v-if="altPrice(plan.id)" class="tnum mt-1 text-xs text-ink-400">{{ altPrice(plan.id) }}</span>
            </p>
            <p v-else class="flex items-baseline gap-1.5">
              <span class="tnum text-3xl font-semibold text-ink-900">{{ fallbackLabel(plan) }}</span>
              <span class="text-sm text-ink-400">{{ t('pricing.perYear') }}</span>
            </p>
          </div>

          <ul class="mt-6 flex-1 space-y-3">
            <li v-for="(feature, i) in plan.features" :key="i" class="flex items-start gap-3">
              <span class="mt-0.5 flex h-5 w-5 shrink-0 items-center justify-center rounded-full bg-brand-100 text-brand-700">
                <BaseIcon name="check" :size="13" stroke-width="2.4" />
              </span>
              <span class="text-sm leading-relaxed text-ink-600">{{ pick(feature) }}</span>
            </li>
          </ul>

          <a
            :href="plan.price === 0 ? REGISTER_URL : ctaHref(plan.id)"
            class="mt-8 w-full"
            :class="plan.highlighted ? 'btn-primary btn-lg' : 'btn-secondary btn-lg'"
          >{{ plan.price === 0 ? t('actions.getStarted') : t('actions.subscribeNow') }}</a>
        </div>
      </div>

    </div>
  </section>

  <section class="section canvas-tint">
    <div class="shell">
      <SectionHeading center :title="t('pricing.tableTitle')" :sub="t('pricing.tableSub')" />

      <div class="mt-12 overflow-x-auto rounded-card border border-ink-200/70 bg-white shadow-card dark:border-white/10 dark:bg-white/[0.03] dark:shadow-none">
        <table class="w-full min-w-[42rem] border-collapse text-left">
          <caption class="sr-only">{{ t('pricing.tableTitle') }}</caption>
          <thead>
            <tr class="border-b border-ink-200/70">
              <th scope="col" class="px-5 py-4 text-sm font-semibold text-ink-900 sm:px-6">{{ t('pricing.featureColumn') }}</th>
              <th
                v-for="plan in plans"
                :key="plan.id"
                scope="col"
                class="w-[15%] px-5 py-4 text-center text-sm font-semibold text-ink-900 sm:px-6"
              >{{ pick(plan.name) }}</th>
            </tr>
          </thead>
          <tbody v-for="section in comparison" :key="pick(section.title)" class="border-b border-ink-200/70 last:border-0">
            <tr class="bg-brand-50/60 dark:bg-white/[0.04]">
              <th
                scope="colgroup"
                :colspan="plans.length + 1"
                class="px-5 py-3 text-xs font-semibold uppercase tracking-[0.12em] text-ink-500 sm:px-6"
              >{{ pick(section.title) }}</th>
            </tr>
            <tr v-for="row in section.rows" :key="pick(row.label)" class="border-t border-ink-200/70">
              <th scope="row" class="px-5 py-3.5 text-sm font-normal text-ink-700 sm:px-6">{{ pick(row.label) }}</th>
              <td v-for="plan in plans" :key="plan.id" class="px-5 py-3.5 text-center sm:px-6">
                <template v-if="isBool(row.values[plan.id])">
                  <span
                    class="mx-auto flex h-6 w-6 items-center justify-center rounded-full"
                    :class="row.values[plan.id] ? 'bg-brand-100 text-brand-700' : 'bg-ink-100 text-ink-400'"
                  >
                    <BaseIcon :name="row.values[plan.id] ? 'check' : 'minus'" :size="14" stroke-width="2.2" />
                    <span class="sr-only">{{ row.values[plan.id] ? t('pricing.included') : t('pricing.notIncluded') }}</span>
                  </span>
                </template>
                <span v-else class="tnum text-sm text-ink-500">{{ liveQuota(row.quota, plan.id) || pick(row.values[plan.id]) }}</span>
              </td>
            </tr>
          </tbody>
        </table>
      </div>

    </div>
  </section>

  <section class="section">
    <div class="shell">
      <SectionHeading center :title="t('pricing.faq.title')" />
      <div class="mx-auto mt-10 max-w-3xl">
        <FaqAccordion :items="t('pricing.faq.items')" id-prefix="pricing-faq" />
      </div>
    </div>
  </section>

  <CtaBand :title="t('pricing.cta.title')" :sub="t('pricing.cta.sub')" />
</template>
