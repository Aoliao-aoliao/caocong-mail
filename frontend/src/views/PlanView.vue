<template>
  <div class="flex-1 flex flex-col h-full">
    <div class="border-b border-border px-4 md:px-6 py-4 flex items-center justify-between">
      <h1 class="text-xl font-semibold">{{ $t('nav.plan') }}</h1>
      <router-link to="/manage/organizations" class="text-sm text-primary hover:underline">{{ $t('plan.orgLink') }}</router-link>
    </div>

    <div class="flex-1 overflow-y-auto p-4 md:p-6">
      <div class="max-w-5xl mx-auto space-y-6">
        <!-- Current tier -->
        <section class="bg-card border border-border rounded-lg p-5">
          <div class="flex flex-wrap items-center gap-3">
            <span class="text-lg font-semibold">{{ $t('plan.currentPlan', { name: currentTierName }) }}</span>
            <span v-if="subscription" :class="['text-xs px-2 py-0.5 rounded-full', statusClass(subscription.status)]">
              {{ statusLabel(subscription.status) }}
            </span>
            <span v-if="subscription" class="text-xs text-muted-foreground">
              {{ $t('plan.expiresOn', { date: formatDate(subscription.expires_at) }) }}
            </span>
          </div>

          <div v-if="quota" class="mt-4 grid gap-4 sm:grid-cols-3">
            <div v-for="m in quotaMetrics" :key="m.label">
              <div class="text-xs text-muted-foreground">{{ m.label }}</div>
              <div class="text-sm font-medium mt-0.5">{{ m.value }}</div>
              <div class="mt-1.5 h-1.5 rounded-full bg-muted overflow-hidden">
                <div class="h-full bg-primary" :style="{ width: m.percent + '%' }"></div>
              </div>
            </div>
          </div>

          <p v-if="!subscription" class="mt-4 text-sm text-muted-foreground">
            {{ $t('plan.freeHint') }}
          </p>

          <div v-if="subscription" class="mt-4 pt-4 border-t border-border/60 flex flex-wrap items-center gap-3">
            <p class="text-xs text-muted-foreground flex-1 min-w-[16rem]">
              <template v-if="subscription.cancelled_at">
                {{ $t('plan.cancelledNotice', { date: formatDate(subscription.expires_at) }) }}
              </template>
              <template v-else>
                {{ $t('plan.manualRenewHint') }}
              </template>
            </p>
            <router-link to="/manage/billing" class="px-3 py-1.5 text-sm border border-border rounded-md hover:bg-accent">
              {{ $t('plan.manageOrders') }}
            </router-link>
          </div>
        </section>

        <!-- Pro plans -->
        <section class="space-y-3">
          <h2 class="font-semibold">{{ $t('plan.upgradeToPro') }}</h2>
          <div v-if="plans.length === 0" class="text-sm text-muted-foreground bg-card border border-border rounded-lg p-4">
            {{ $t('plan.noPersonalPlans') }}
          </div>
          <div v-else class="grid gap-4 md:grid-cols-2 lg:grid-cols-3">
            <div v-for="p in plans" :key="p.id" class="bg-card border border-border rounded-lg p-5 flex flex-col">
              <div class="font-medium">{{ p.name }}</div>
              <p v-if="p.description" class="mt-1 text-xs text-muted-foreground">{{ p.description }}</p>

              <div class="mt-3">
                <div v-if="p.price_cny_cents > 0" class="text-2xl font-semibold">
                  ¥{{ yuan(p.price_cny_cents) }}
                  <span class="text-sm font-normal text-muted-foreground">{{ $t('plan.perDays', { n: p.period_days }) }}</span>
                </div>
                <div v-if="p.price_points > 0" class="text-sm text-muted-foreground mt-0.5">
                  {{ $t('plan.orPoints', { points: p.price_points, days: p.period_days }) }}
                </div>
              </div>

              <ul class="mt-3 space-y-1 text-xs text-muted-foreground">
                <li>{{ $t('plan.mailboxQuota', { n: p.max_mailboxes }) }}</li>
                <li>{{ $t('plan.storageQuota', { size: storageLabel(p.storage_mb) }) }}</li>
                <li>{{ sendQuotaText(p) }}</li>
              </ul>

              <div class="mt-4 space-y-2">
                <p class="text-xs text-muted-foreground">{{ $t('plan.paymentMethods', { methods: channelSummary(p) || $t('plan.noChannels') }) }}</p>
                <router-link :to="`/manage/checkout?plan=${p.id}`"
                  :class="['block w-full px-3 py-2 text-sm text-center rounded-md',
                           payOptions(p).length ? 'bg-primary text-primary-foreground hover:opacity-90' : 'pointer-events-none bg-muted text-muted-foreground']">
                  {{ subscription ? $t('plan.renewOrUpgrade') : $t('plan.subscribeNow') }}
                </router-link>
                <p v-if="payOptions(p).length === 0" class="text-xs text-destructive">{{ $t('common.channelsDown') }}</p>
              </div>
            </div>
          </div>
          <p class="text-xs text-muted-foreground">
            {{ $t('plan.proQuotaHint') }}
          </p>
        </section>

        <!-- Voucher redemption -->
        <section class="bg-card border border-border rounded-lg p-5 space-y-3">
          <h2 class="font-semibold">{{ $t('plan.voucher') }}</h2>
          <p class="text-xs text-muted-foreground">{{ $t('plan.voucherHint') }}</p>
          <div class="flex flex-wrap gap-2">
            <input v-model.trim="voucherCode" @keyup.enter="redeemVoucher" :placeholder="$t('plan.voucherPlaceholder')"
              class="flex-1 min-w-48 px-3 py-2 border border-input rounded-md bg-background text-sm" />
            <button @click="redeemVoucher" :disabled="!voucherCode || voucherBusy"
              class="px-4 py-2 bg-primary text-primary-foreground rounded-md text-sm disabled:opacity-50">{{ $t('plan.redeem') }}</button>
          </div>
          <div v-if="redemptions.length" class="pt-2 border-t border-border/60">
            <div class="text-xs text-muted-foreground mb-2">{{ $t('plan.redeemHistory') }}</div>
            <ul class="space-y-1.5 text-xs">
              <li v-for="r in redemptions" :key="r.code + r.redeemed_at" class="flex flex-wrap items-center justify-between gap-2">
                <span><code class="font-mono">{{ r.code }}</code> · {{ r.plan_name }} · {{ $t('plan.days', { n: r.period_days }) }}</span>
                <span class="text-muted-foreground">{{ formatDate(r.redeemed_at) }}</span>
              </li>
            </ul>
          </div>
        </section>

        <!-- Orders live on the billing page; keep one obvious way in. -->
        <section class="bg-card border border-border rounded-lg p-5 flex flex-wrap items-center gap-3">
          <div class="flex-1 min-w-[16rem]">
            <div class="font-medium text-sm">{{ $t('nav.billing') }}</div>
            <p class="text-xs text-muted-foreground mt-0.5">{{ $t('plan.billingHint') }}</p>
          </div>
          <router-link to="/manage/billing" class="px-3 py-1.5 text-sm border border-border rounded-md hover:bg-accent">{{ $t('plan.open') }}</router-link>
        </section>

      </div>
    </div>
  </div>
</template>

<script setup>
import { translate as $t } from '@/i18n'
import { computed, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { settingsAPI, subscriptionAPI, voucherAPI } from '@/api'
import { useUIStore } from '@/stores/ui'

const ui = useUIStore()
const route = useRoute()
const router = useRouter()

const subscription = ref(null)
const plans = ref([])
const quota = ref(null)
const methods = ref({ points_enabled: false, cny_enabled: false, providers: [] })
const voucherCode = ref('')
const voucherBusy = ref(false)
const redemptions = ref([])

const currentTierName = computed(() => subscription.value?.plan?.name || $t('plan.personalFree'))

const quotaMetrics = computed(() => {
  const q = quota.value
  if (!q) return []
  const usedMB = q.used_bytes / 1024 / 1024
  return [
    {
      label: $t('plan.mailboxCount'),
      value: `${q.mailbox_count} / ${q.mailbox_limit}`,
      percent: pct(q.mailbox_count, q.mailbox_limit),
    },
    {
      label: $t('plan.storage'),
      value: `${usedMB.toFixed(1)} MB / ${storageLabel(q.storage_mb)}`,
      percent: pct(usedMB, q.storage_mb),
    },
    {
      label: $t('plan.sentToday'),
      value: `${q.sent_today} / ${q.send_per_day}`,
      percent: pct(q.sent_today, q.send_per_day),
    },
  ]
})

function pct(used, total) {
  if (!total || total <= 0) return 0
  return Math.min(100, Math.round((used / total) * 100))
}
function yuan(cents) {
  return (cents / 100).toFixed(2).replace(/\.00$/, '')
}
function storageLabel(mb) {
  return mb >= 1024 ? `${(mb / 1024).toFixed(mb % 1024 === 0 ? 0 : 1)} GB` : `${mb} MB`
}
function sendQuotaText(p) {
  if (Number(p?.send_per_day) > 0) return $t('plan.sendQuota', { n: p.send_per_day })
  return p?.scope === 'personal' ? $t('plan.sendQuotaInherited') : $t('plan.sendQuotaUnlimited')
}
function statusLabel(s) {
  return ({ active: $t('plan.statusActive'), grace: $t('plan.statusGrace'), expired: $t('plan.statusExpired'), cancelled: $t('plan.statusCancelled') })[s] || s
}
function statusClass(s) {
  return s === 'active'
    ? 'bg-green-500/15 text-green-600 dark:text-green-400'
    : s === 'grace'
      ? 'bg-amber-500/15 text-amber-600 dark:text-amber-400'
      : 'bg-destructive/15 text-destructive'
}
function formatDate(d) {
  return d ? new Date(d).toLocaleString() : '—'
}




/** payOptions lists the channels that can actually pay for this plan. */
function payOptions(plan) {
  const out = []
  if (plan.price_cny_cents > 0) {
    for (const p of methods.value.providers || []) {
      out.push({ value: `cny:${p.name}`, label: $t('plan.channelPrice', { label: p.label, price: yuan(plan.price_cny_cents) }), short: p.label })
    }
  }
  if (plan.price_points > 0 && methods.value.points_enabled) {
    out.push({ value: 'points:nodeloc', label: $t('plan.energyPrice', { points: plan.price_points }), short: $t('plan.energy') })
  }
  return out
}

/** channelSummary lists the channels a plan can be paid with, for the card. */
function channelSummary(plan) {
  return payOptions(plan).map((o) => o.short).join(' / ')
}

async function load() {
  const [subRes, planRes, quotaRes, methodRes] = await Promise.allSettled([
    subscriptionAPI.get(),
    subscriptionAPI.listPlans(),
    settingsAPI.getQuota(),
    subscriptionAPI.paymentMethods(),
  ])
  if (subRes.status === 'fulfilled') subscription.value = subRes.value.data || null
  if (planRes.status === 'fulfilled') plans.value = planRes.value.data || []
  if (quotaRes.status === 'fulfilled') quota.value = quotaRes.value.data || null
  if (methodRes.status === 'fulfilled') methods.value = methodRes.value.data || methods.value
}

async function loadRedemptions() {
  try { redemptions.value = (await voucherAPI.myRedemptions()).data || [] } catch { /* ignore */ }
}

async function redeemVoucher() {
  voucherBusy.value = true
  try {
    const { data } = await voucherAPI.redeem(voucherCode.value)
    ui.success($t('plan.redeemed', { name: data.plan_name }))
    voucherCode.value = ''
    await Promise.all([load(), loadRedemptions()])
  } catch (e) {
    ui.error(e.response?.data?.error || e.response?.data || $t('plan.redeemFailed'))
  } finally {
    voucherBusy.value = false
  }
}


// Show the result of a returning payment callback (?payment=success|failed|pending).
function handlePaymentResult() {
  const p = route.query.payment
  if (!p) return
  if (p === 'success') ui.success($t('plan.paidActive'))
  else if (p === 'pending') ui.info($t('plan.paidPending'))
  else ui.error($t('plan.paidFailed'))
  router.replace({ query: { ...route.query, payment: undefined } })
}

onMounted(async () => {
  await load()
  loadRedemptions()
  handlePaymentResult()
})
</script>
