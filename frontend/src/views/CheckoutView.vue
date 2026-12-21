<template>
  <div class="flex-1 flex flex-col h-full">
    <div class="border-b border-border px-4 md:px-6 py-4 flex items-center justify-between">
      <h1 class="text-xl font-semibold">{{ $t('checkout.title') }}</h1>
      <router-link to="/manage/plan" class="text-sm text-primary hover:underline">{{ $t('checkout.backToPlans') }}</router-link>
    </div>

    <div class="flex-1 overflow-y-auto p-4 md:p-6">
      <div class="max-w-3xl mx-auto space-y-5">
        <div v-if="loading" class="text-sm text-muted-foreground">{{ $t('common.loadingDots') }}</div>

        <div v-else-if="!plan" class="bg-card border border-border rounded-lg p-6 space-y-3">
          <p class="text-sm">{{ $t('checkout.planMissing') }}</p>
          <router-link to="/manage/plan" class="text-sm text-primary hover:underline">{{ $t('checkout.viewPlans') }}</router-link>
        </div>

        <template v-else>
          <!-- What you are buying -->
          <section class="bg-card border border-border rounded-lg p-5">
            <div class="flex flex-wrap items-start justify-between gap-3">
              <div>
                <div class="text-xs text-muted-foreground">{{ plan.scope === 'personal' ? $t('checkout.personalPlan') : $t('checkout.orgPlan') }}</div>
                <div class="text-lg font-semibold mt-0.5">{{ plan.name }}</div>
                <p v-if="plan.description" class="text-xs text-muted-foreground mt-1">{{ plan.description }}</p>
              </div>
              <div class="text-right">
                <div class="text-2xl font-semibold">{{ priceText }}</div>
                <div class="text-xs text-muted-foreground">{{ $t('plan.days', { n: plan.period_days }) }}</div>
              </div>
            </div>

            <ul class="mt-4 grid gap-2 sm:grid-cols-2 text-xs text-muted-foreground">
              <li v-if="plan.scope !== 'personal'">{{ $t('checkout.domainQuota', { n: plan.max_domains }) }}</li>
              <li>{{ $t('plan.mailboxQuota', { n: plan.max_mailboxes }) }}</li>
              <li>{{ $t('plan.storageQuota', { size: storageLabel(plan.storage_mb) }) }}</li>
              <li>{{ sendQuotaText(plan) }}</li>
            </ul>

            <p v-if="plan.scope === 'personal'" class="mt-3 text-xs text-muted-foreground">
              {{ $t('checkout.personalQuotaHint') }}
            </p>
          </section>

          <!-- Which organization (business plans only) -->
          <section v-if="plan.scope !== 'personal'" class="bg-card border border-border rounded-lg p-5 space-y-3">
            <h2 class="font-semibold text-sm">{{ $t('checkout.forWhichOrg') }}</h2>
            <div v-if="manageableOrgs.length" class="space-y-2">
              <label v-for="o in manageableOrgs" :key="o.id"
                class="flex items-center gap-2 px-3 py-2 border border-border rounded-md cursor-pointer hover:bg-accent">
                <input type="radio" name="org" :value="o.id" v-model="orgId" />
                <span class="text-sm">{{ o.name }}</span>
                <span class="text-xs text-muted-foreground">{{ roleLabel(o.role) }}</span>
              </label>
            </div>
            <p v-else class="text-sm text-muted-foreground">{{ $t('checkout.noOrgs') }}</p>

            <div class="flex flex-wrap items-center gap-2 pt-1">
              <input v-model="newOrgName" :placeholder="$t('checkout.newOrgPlaceholder')"
                class="flex-1 min-w-[12rem] px-3 py-2 border border-input rounded-md bg-background text-sm" />
              <button @click="createOrg" :disabled="busy || !newOrgName.trim()"
                class="px-3 py-2 text-sm border border-border rounded-md hover:bg-accent disabled:opacity-50">{{ $t('checkout.createOrg') }}</button>
            </div>
          </section>

          <!-- How you pay -->
          <section class="bg-card border border-border rounded-lg p-5 space-y-3">
            <h2 class="font-semibold text-sm">{{ $t('checkout.paymentMethod') }}</h2>
            <div v-if="payOptions.length" class="space-y-2">
              <label v-for="opt in payOptions" :key="opt.value"
                class="flex items-center gap-2 px-3 py-2 border border-border rounded-md cursor-pointer hover:bg-accent">
                <input type="radio" name="pay" :value="opt.value" v-model="payChoice" />
                <span class="text-sm">{{ opt.label }}</span>
              </label>
            </div>
            <p v-else class="text-sm text-destructive">{{ $t('common.channelsDown') }}</p>
          </section>

          <!-- Confirm -->
          <section class="bg-card border border-border rounded-lg p-5 space-y-3">
            <div class="flex items-center justify-between text-sm">
              <span class="text-muted-foreground">{{ $t('checkout.amountDue') }}</span>
              <span class="text-lg font-semibold">{{ payableText }}</span>
            </div>
            <button @click="submit" :disabled="!canSubmit"
              class="w-full px-4 py-2.5 bg-primary text-primary-foreground rounded-md hover:opacity-90 disabled:opacity-50">
              {{ busy ? $t('checkout.creatingOrder') : $t('checkout.confirmPay') }}
            </button>
            <p class="text-xs text-muted-foreground">
              {{ $t('checkout.agreePrefix') }}
              <router-link to="/legal/terms" class="text-primary hover:underline">{{ $t('common.terms') }}</router-link>{{ $t('checkout.agreeSuffix') }}
            </p>
          </section>
        </template>
      </div>
    </div>
  </div>
</template>

<script setup>
import { translate as $t } from '@/i18n'
import { computed, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { orgAPI, subscriptionAPI } from '@/api'
import { useUIStore } from '@/stores/ui'

const ui = useUIStore()
const route = useRoute()
const router = useRouter()

const loading = ref(true)
const busy = ref(false)
const plan = ref(null)
const orgs = ref([])
const orgId = ref('')
const newOrgName = ref('')
const methods = ref({ points_enabled: false, cny_enabled: false, providers: [] })
const payChoice = ref('')

const manageableOrgs = computed(() => orgs.value.filter((o) => ['owner', 'admin'].includes(o.role)))

const payOptions = computed(() => {
  const p = plan.value
  if (!p) return []
  const out = []
  if (p.price_cny_cents > 0) {
    for (const m of methods.value.providers || []) {
      out.push({ value: `cny:${m.name}`, label: `${m.label}　¥${yuan(p.price_cny_cents)}` })
    }
  }
  if (p.price_points > 0 && methods.value.points_enabled) {
    out.push({ value: 'points:nodeloc', label: $t('checkout.energyOption', { points: p.price_points }) })
  }
  return out
})

const priceText = computed(() => {
  const p = plan.value
  if (!p) return ''
  if (p.price_cny_cents > 0) return `¥${yuan(p.price_cny_cents)}`
  return $t('checkout.energyAmount', { points: p.price_points })
})

const payableText = computed(() => {
  const p = plan.value
  if (!p || !payChoice.value) return priceText.value
  return payChoice.value.startsWith('cny:') ? `¥${yuan(p.price_cny_cents)}` : $t('checkout.energyAmount', { points: p.price_points })
})

const canSubmit = computed(() => {
  if (busy.value || !plan.value || !payChoice.value) return false
  if (plan.value.scope !== 'personal' && !orgId.value) return false
  return true
})

function yuan(cents) { return (cents / 100).toFixed(2).replace(/\.00$/, '') }
function storageLabel(mb) { return mb >= 1024 ? `${(mb / 1024).toFixed(mb % 1024 === 0 ? 0 : 1)} GB` : `${mb} MB` }
function sendQuotaText(p) {
  if (Number(p?.send_per_day) > 0) return $t('plan.sendQuota', { n: p.send_per_day })
  return p?.scope === 'personal' ? $t('plan.sendQuotaInherited') : $t('plan.sendQuotaUnlimited')
}
function roleLabel(r) { return ({ owner: $t('org.roleOwner'), admin: $t('org.roleAdmin'), member: $t('org.roleMember') })[r] || r }

async function load() {
  const wanted = String(route.query.plan || '')
  const [personal, business, methodRes, orgRes] = await Promise.allSettled([
    subscriptionAPI.listPlans(),
    orgAPI.listPlans(),
    subscriptionAPI.paymentMethods(),
    orgAPI.list(),
  ])
  const all = []
  if (personal.status === 'fulfilled') all.push(...(personal.value.data || []))
  if (business.status === 'fulfilled') all.push(...(business.value.data || []))
  plan.value = all.find((p) => p.id === wanted) || null
  if (methodRes.status === 'fulfilled') methods.value = methodRes.value.data || methods.value
  if (orgRes.status === 'fulfilled') orgs.value = orgRes.value.data || []

  if (plan.value && plan.value.scope !== 'personal') {
    const preferred = String(route.query.org || '')
    orgId.value = manageableOrgs.value.find((o) => o.id === preferred)?.id || manageableOrgs.value[0]?.id || ''
  }
  payChoice.value = payOptions.value[0]?.value || ''
  loading.value = false
}

async function createOrg() {
  busy.value = true
  try {
    const { data } = await orgAPI.create({ name: newOrgName.value.trim() })
    ui.success($t('checkout.orgCreated'))
    newOrgName.value = ''
    const { data: list } = await orgAPI.list()
    orgs.value = list || []
    orgId.value = data?.id || manageableOrgs.value[0]?.id || ''
  } catch (e) {
    ui.error(e.response?.data?.error || $t('checkout.orgCreateFailed'))
  } finally {
    busy.value = false
  }
}

async function submit() {
  const [currency, provider] = payChoice.value.split(':')
  busy.value = true
  try {
    const payload = { plan_id: plan.value.id, currency, provider }
    const { data } = plan.value.scope === 'personal'
      ? await subscriptionAPI.createOrder(payload)
      : await orgAPI.createOrder(orgId.value, payload)
    if (data.payment_url) {
      // Hand the browser to the gateway's cashier (both CNY and NodeLoc energy redirect here).
      window.location.href = data.payment_url
      return
    }
    ui.success($t('checkout.paidActive'))
    router.push(plan.value.scope === 'personal' ? '/manage/plan' : '/manage/organizations')
  } catch (e) {
    ui.error(e.response?.data?.error || e.response?.data || $t('checkout.payStartFailed'))
  } finally {
    busy.value = false
  }
}

onMounted(load)
</script>
