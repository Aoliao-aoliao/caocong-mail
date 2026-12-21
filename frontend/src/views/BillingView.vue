<template>
  <div class="flex-1 flex flex-col h-full">
    <div class="border-b border-border px-4 md:px-6 py-4 flex items-center justify-between">
      <h1 class="text-xl font-semibold">{{ $t('nav.billing') }}</h1>
      <router-link to="/manage/plan" class="text-sm text-primary hover:underline">{{ $t('billing.myPlanLink') }}</router-link>
    </div>

    <div class="flex-1 overflow-y-auto p-4 md:p-6">
      <div class="max-w-5xl mx-auto space-y-6">
        <!-- Personal subscription -->
        <section class="bg-card border border-border rounded-lg p-5">
          <h2 class="font-semibold text-sm">{{ $t('billing.personalSubscription') }}</h2>
          <div v-if="subscription" class="mt-3 space-y-3">
            <div class="flex flex-wrap items-center gap-3">
              <span class="font-medium">{{ subscription.plan?.name || '—' }}</span>
              <span :class="['text-xs px-2 py-0.5 rounded-full', statusClass(subscription.status)]">
                {{ statusLabel(subscription.status) }}
              </span>
              <span class="text-xs text-muted-foreground">{{ $t('plan.expiresOn', { date: formatDate(subscription.expires_at) }) }}</span>
              <span v-if="subscription.cancelled_at" class="text-xs text-muted-foreground">{{ $t('billing.renewalCancelled') }}</span>
            </div>
            <div v-if="isRunning" class="flex flex-wrap items-center gap-3">
              <p class="text-xs text-muted-foreground flex-1 min-w-[16rem]">
                <template v-if="subscription.cancelled_at">
                  {{ $t('billing.revertHint') }}
                </template>
                <template v-else>
                  {{ $t('billing.cancelHint') }}
                </template>
              </p>
              <button v-if="subscription.cancelled_at" @click="resumeSub" :disabled="busy"
                class="px-3 py-1.5 text-sm border border-border rounded-md hover:bg-accent disabled:opacity-50">{{ $t('billing.resumeRenewal') }}</button>
              <button v-else @click="cancelSub" :disabled="busy"
                class="px-3 py-1.5 text-sm border border-border rounded-md hover:bg-accent disabled:opacity-50">{{ $t('billing.cancelRenewal') }}</button>
            </div>
          </div>
          <p v-else class="mt-3 text-sm text-muted-foreground">
            {{ $t('billing.onFreePlan') }}<router-link to="/manage/plan" class="text-primary hover:underline">{{ $t('billing.viewPro') }}</router-link>
          </p>
        </section>

        <!-- Organization subscriptions -->
        <section v-if="orgs.length" class="bg-card border border-border rounded-lg p-5">
          <h2 class="font-semibold text-sm">{{ $t('billing.orgSubscription') }}</h2>
          <ul class="mt-3 space-y-2">
            <li v-for="o in orgs" :key="o.id" class="flex flex-wrap items-center gap-3 text-sm">
              <span class="font-medium">{{ o.name }}</span>
              <span :class="['text-xs px-2 py-0.5 rounded-full', statusClass(o.status)]">{{ orgStatusLabel(o.status) }}</span>
              <span v-if="o.plan_name" class="text-xs text-muted-foreground">{{ o.plan_name }}</span>
              <span v-if="o.expires_at" class="text-xs text-muted-foreground">{{ $t('plan.expiresOn', { date: formatDate(o.expires_at) }) }}</span>
              <router-link to="/manage/organizations" class="text-xs text-primary hover:underline ml-auto">{{ $t('billing.manageLink') }}</router-link>
            </li>
          </ul>
        </section>

        <!-- Orders -->
        <section class="space-y-3">
          <div class="flex items-center justify-between">
            <h2 class="font-semibold">{{ $t('billing.orderHistory') }}</h2>
            <button @click="load" :disabled="busy" class="text-xs text-primary hover:underline disabled:opacity-50">{{ $t('common.refresh') }}</button>
          </div>

          <div v-if="!orders.length" class="bg-card border border-border rounded-lg p-8 text-center space-y-2">
            <p class="text-sm text-muted-foreground">{{ $t('billing.noOrders') }}</p>
            <router-link to="/manage/plan" class="inline-block text-sm text-primary hover:underline">{{ $t('billing.browsePlans') }}</router-link>
          </div>

          <div v-else>
            <!-- Mobile: card list -->
            <div class="md:hidden space-y-3">
              <div v-for="o in orders" :key="o.order_id" class="bg-card border border-border rounded-lg p-3 space-y-2 text-sm">
                <div class="flex items-start justify-between gap-2">
                  <div class="min-w-0">
                    <div class="font-medium truncate">{{ orderTitle(o) }}</div>
                    <div v-if="o.kind !== 'wallet_topup'" class="text-xs text-muted-foreground truncate">
                      {{ o.org_name ? $t('billing.orgLabel', { name: o.org_name }) : $t('billing.personal') }}<template v-if="o.period_days"> · {{ $t('plan.days', { n: o.period_days }) }}</template>
                    </div>
                  </div>
                  <span :class="['flex-shrink-0 text-xs px-2 py-0.5 rounded-full', orderStatusClass(o.status)]">{{ orderStatus(o.status) }}</span>
                </div>
                <div class="flex items-center justify-between text-xs">
                  <span class="text-muted-foreground">{{ providerLabel(o.provider) }}</span>
                  <span class="font-medium">{{ orderAmount(o) }}</span>
                </div>
                <div class="font-mono text-xs text-muted-foreground break-all">
                  {{ o.order_id }}
                  <div v-if="o.transaction_id">{{ $t('billing.transactionId', { id: o.transaction_id }) }}</div>
                </div>
                <div class="text-xs text-muted-foreground">
                  {{ $t('billing.placedOn', { date: formatDate(o.created_at) }) }}
                  <div v-if="o.paid_at">{{ $t('billing.paidOn', { date: formatDate(o.paid_at) }) }}</div>
                </div>
                <div v-if="o.status === 'pending'" class="pt-1 flex items-center justify-end gap-3">
                  <button @click="payOrder(o)" :disabled="busy"
                    class="text-xs text-primary hover:underline disabled:opacity-50">{{ $t('billing.payNow') }}</button>
                  <button @click="cancelOrder(o)" :disabled="busy"
                    class="text-xs text-destructive hover:underline disabled:opacity-50">{{ $t('billing.cancelOrder') }}</button>
                </div>
              </div>
            </div>

            <!-- Desktop: table -->
            <div class="hidden md:block overflow-x-auto">
            <table class="w-full text-sm bg-card border border-border rounded-lg overflow-hidden">
              <thead class="text-muted-foreground bg-muted/40">
                <tr class="text-left">
                  <th class="px-3 py-2">{{ $t('billing.orderId') }}</th><th class="px-3 py-2">{{ $t('notifications.kindPlan') }}</th>
                  <th class="px-3 py-2">{{ $t('billing.amount') }}</th><th class="px-3 py-2">{{ $t('checkout.paymentMethod') }}</th>
                  <th class="px-3 py-2">{{ $t('common.status') }}</th><th class="px-3 py-2">{{ $t('billing.placedAt') }}</th>
                  <th class="px-3 py-2">{{ $t('billing.paidAt') }}</th><th class="px-3 py-2"></th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="o in orders" :key="o.order_id" class="border-t border-border/50 align-top">
                  <td class="px-3 py-2 font-mono text-xs break-all">
                    {{ o.order_id }}
                    <div v-if="o.transaction_id" class="text-muted-foreground">{{ $t('billing.transactionId', { id: o.transaction_id }) }}</div>
                  </td>
                  <td class="px-3 py-2">
                    {{ orderTitle(o) }}
                    <div v-if="o.kind !== 'wallet_topup'" class="text-xs text-muted-foreground">
                      {{ o.org_name ? $t('billing.orgLabel', { name: o.org_name }) : $t('billing.personal') }}<template v-if="o.period_days"> · {{ $t('plan.days', { n: o.period_days }) }}</template>
                    </div>
                  </td>
                  <td class="px-3 py-2 whitespace-nowrap">{{ orderAmount(o) }}</td>
                  <td class="px-3 py-2 text-xs">{{ providerLabel(o.provider) }}</td>
                  <td class="px-3 py-2">
                    <span :class="['text-xs px-2 py-0.5 rounded-full', orderStatusClass(o.status)]">{{ orderStatus(o.status) }}</span>
                  </td>
                  <td class="px-3 py-2 text-xs text-muted-foreground whitespace-nowrap">{{ formatDate(o.created_at) }}</td>
                  <td class="px-3 py-2 text-xs text-muted-foreground whitespace-nowrap">{{ o.paid_at ? formatDate(o.paid_at) : '—' }}</td>
                  <td class="px-3 py-2 text-right whitespace-nowrap">
                    <button v-if="o.status === 'pending'" @click="payOrder(o)" :disabled="busy"
                      class="text-xs text-primary hover:underline disabled:opacity-50 mr-3">{{ $t('billing.payNow') }}</button>
                    <button v-if="o.status === 'pending'" @click="cancelOrder(o)" :disabled="busy"
                      class="text-xs text-destructive hover:underline disabled:opacity-50">{{ $t('billing.cancelOrder') }}</button>
                  </td>
                </tr>
              </tbody>
            </table>
            </div>
          </div>
          <p class="text-xs text-muted-foreground">
            {{ $t('billing.ordersHint') }}
          </p>
        </section>
      </div>
    </div>
  </div>
</template>

<script setup>
import { translate as $t } from '@/i18n'
import { computed, onMounted, ref } from 'vue'
import { orgAPI, subscriptionAPI } from '@/api'
import { useUIStore } from '@/stores/ui'

const ui = useUIStore()
const subscription = ref(null)
const orders = ref([])
const orgs = ref([])
const busy = ref(false)

const isRunning = computed(() => ['active', 'grace'].includes(subscription.value?.status))

function formatDate(d) { return d ? new Date(d).toLocaleString() : '—' }
function yuan(cents) { return (cents / 100).toFixed(2).replace(/\.00$/, '') }
function statusLabel(s) {
  return ({ active: $t('plan.statusActive'), grace: $t('plan.statusGrace'), expired: $t('plan.statusExpired'), cancelled: $t('plan.statusCancelled') })[s] || s
}
function orgStatusLabel(s) {
  return ({ active: $t('plan.statusActive'), grace: $t('plan.statusGrace'), trial: $t('billing.statusTrial'), suspended: $t('billing.statusSuspended'), expired: $t('plan.statusExpired') })[s] || s || '—'
}
function statusClass(s) {
  if (s === 'active' || s === 'trial') return 'bg-green-500/15 text-green-600 dark:text-green-400'
  if (s === 'grace') return 'bg-amber-500/15 text-amber-600 dark:text-amber-400'
  return 'bg-muted text-muted-foreground'
}
function orderStatus(s) {
  return ({ pending: $t('billing.statusUnpaid'), completed: $t('billing.statusCompleted'), failed: $t('billing.statusFailed'), expired: $t('plan.statusExpired'), cancelled: $t('plan.statusCancelled') })[s] || s
}
function orderStatusClass(s) {
  if (s === 'completed') return 'bg-green-500/15 text-green-600 dark:text-green-400'
  if (s === 'pending') return 'bg-amber-500/15 text-amber-600 dark:text-amber-400'
  return 'bg-muted text-muted-foreground'
}
function orderAmount(o) {
  return o.currency === 'cny' ? `¥${yuan(o.amount_cents)}` : $t('checkout.energyAmount', { points: o.amount_points })
}
function orderTitle(o) {
  if (o.kind === 'wallet_topup') return $t('billing.energyTopUp')
  return o.plan_name || '—'
}
function providerLabel(p) {
  return ({ epay: $t('billing.epay'), bepusdt: 'USDT(TRC20)', nodeloc: $t('plan.energy'), wallet: $t('billing.accountBalance') })[p] || p || '—'
}

async function load() {
  busy.value = true
  const [subRes, orderRes, orgRes] = await Promise.allSettled([
    subscriptionAPI.get(),
    subscriptionAPI.listOrders(),
    orgAPI.list(),
  ])
  if (subRes.status === 'fulfilled') subscription.value = subRes.value.data || null
  if (orderRes.status === 'fulfilled') orders.value = orderRes.value.data || []
  if (orgRes.status === 'fulfilled') orgs.value = orgRes.value.data || []
  busy.value = false
}

async function cancelOrder(o) {
  if (!confirm($t('billing.cancelOrderConfirm', { id: o.order_id }))) return
  busy.value = true
  try {
    await subscriptionAPI.cancelOrder(o.order_id)
    ui.success($t('billing.orderCancelled'))
    await load()
  } catch (e) {
    ui.error(e.response?.data?.error || $t('billing.cancelOrderFailed'))
  } finally {
    busy.value = false
  }
}

async function payOrder(o) {
  busy.value = true
  try {
    const { data } = await subscriptionAPI.payOrder(o.order_id)
    if (data.payment_url) window.location.href = data.payment_url
    else ui.error($t('billing.noPayLink'))
  } catch (e) {
    ui.error(e.response?.data?.error || $t('checkout.payStartFailed'))
  } finally {
    busy.value = false
  }
}

async function cancelSub() {
  if (!confirm($t('billing.cancelRenewalConfirm'))) return
  busy.value = true
  try {
    const { data } = await subscriptionAPI.cancel()
    ui.success(data?.message || $t('billing.renewalCancelledToast'))
    await load()
  } catch (e) {
    ui.error(e.response?.data?.error || $t('common.actionFailed'))
  } finally {
    busy.value = false
  }
}

async function resumeSub() {
  busy.value = true
  try {
    const { data } = await subscriptionAPI.resume()
    ui.success(data?.message || $t('billing.renewalResumed'))
    await load()
  } catch (e) {
    ui.error(e.response?.data?.error || $t('common.actionFailed'))
  } finally {
    busy.value = false
  }
}

onMounted(load)
</script>
