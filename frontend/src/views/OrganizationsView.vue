<template>
  <div class="flex-1 flex flex-col h-full">
    <div class="border-b border-border px-4 md:px-6 py-4 flex items-center justify-between">
      <h1 class="text-xl font-semibold">{{ $t('nav.organizations') }}</h1>
      <button @click="openCreate" class="px-3 py-2 bg-primary text-primary-foreground rounded-md hover:opacity-90 text-sm">
        {{ $t('org.newOrgBtn') }}
      </button>
    </div>

    <div class="flex-1 overflow-y-auto p-4 md:p-6">
      <div class="max-w-6xl mx-auto grid gap-6 md:grid-cols-[260px_minmax(0,1fr)]">
        <!-- Org list -->
        <aside class="space-y-2">
          <div v-if="orgs.length === 0" class="text-sm text-muted-foreground bg-card border border-border rounded-lg p-4">
            {{ $t('org.empty') }}
          </div>
          <button
            v-for="o in orgs" :key="o.id"
            @click="selectOrg(o)"
            :class="['w-full text-left px-3 py-2 rounded-lg border', current?.id === o.id ? 'border-primary bg-primary/5' : 'border-border bg-card hover:bg-muted/50']"
          >
            <div class="font-medium truncate">{{ o.name }}</div>
            <div class="text-xs text-muted-foreground mt-0.5">
              {{ roleLabel(o.role) }} · {{ $t('org.summaryCounts', { mailboxes: o.mailbox_count, domains: o.domain_count }) }}
            </div>
          </button>
        </aside>

        <!-- Org detail -->
        <section v-if="current" class="space-y-4">
          <div class="flex items-center gap-3 border-b border-border pb-3">
            <h2 class="text-lg font-semibold">{{ current.name }}</h2>
            <span :class="['text-xs px-2 py-0.5 rounded-full', statusClass(current.status)]">{{ statusLabel(current.status) }}</span>
            <div v-if="isManager" class="ml-auto flex gap-1">
              <button v-for="t in tabs" :key="t.key" @click="tab = t.key"
                :class="['px-3 py-1.5 text-sm rounded-md', tab === t.key ? 'bg-primary text-primary-foreground' : 'hover:bg-muted']">
                {{ t.label }}
              </button>
            </div>
          </div>

          <!-- Member (non-manager) view: read-only notice -->
          <div v-if="!isManager" class="text-sm bg-card border border-border rounded-lg p-4 space-y-2">
            <p>{{ $t('org.youAreMemberPrefix') }}<b>{{ current.name }}</b>{{ $t('org.youAreMemberSuffix') }}</p>
            <p class="text-muted-foreground">{{ $t('org.memberHintPrefix') }}<b>{{ $t('org.mailboxSwitcher') }}</b>{{ $t('org.memberHintSuffix') }}</p>
          </div>

          <!-- Manager view -->
          <template v-if="isManager">
          <!-- Organization ID (needed when an admin opens a subscription manually) -->
          <div class="text-xs text-muted-foreground flex items-center gap-2 flex-wrap">
            <span>{{ $t('org.orgId') }}</span>
            <code class="font-mono bg-muted px-1.5 py-0.5 rounded break-all">{{ current.id }}</code>
            <button @click="copyId" class="underline hover:text-foreground">{{ $t('common.copy') }}</button>
          </div>

          <!-- Subscription banner -->
          <div v-if="!subscription" class="text-sm bg-amber-500/10 text-amber-700 dark:text-amber-400 border border-amber-500/30 rounded-lg p-3">
            {{ $t('org.noPlanHint') }}
          </div>

          <!-- DOMAINS -->
          <div v-if="tab === 'domains'" class="space-y-4">
            <div class="bg-card border border-border rounded-lg p-4">
              <div class="flex gap-2">
                <input v-model.trim="newDomain" placeholder="example.com"
                  class="flex-1 px-3 py-2 border border-input rounded-md bg-background" />
                <button @click="addDomain" :disabled="!newDomain || busy"
                  class="px-4 py-2 bg-primary text-primary-foreground rounded-md disabled:opacity-50">{{ $t('org.addDomain') }}</button>
              </div>
            </div>
            <div v-for="d in domains" :key="d.id" class="bg-card border border-border rounded-lg p-4 space-y-3">
              <div class="flex items-center gap-2">
                <span class="font-medium">{{ d.domain }}</span>
                <span :class="['text-xs px-2 py-0.5 rounded-full', d.verified ? 'bg-green-500/15 text-green-600 dark:text-green-400' : 'bg-amber-500/15 text-amber-600 dark:text-amber-400']">
                  {{ d.verified ? $t('org.domainVerified') : $t('org.domainPending') }}
                </span>
                <div class="ml-auto flex gap-2">
                  <button v-if="!d.verified" @click="verifyDomain(d)" class="px-3 py-1.5 text-sm border border-border rounded-md hover:bg-muted">{{ $t('org.verify') }}</button>
                  <button @click="deleteDomain(d)" class="px-3 py-1.5 text-sm text-destructive hover:bg-destructive/10 rounded-md">{{ $t('common.delete') }}</button>
                </div>
              </div>
              <div class="text-xs text-muted-foreground">{{ $t('org.dnsHint') }}</div>
              <div class="overflow-x-auto">
                <table class="w-full text-xs">
                  <thead class="text-muted-foreground">
                    <tr class="text-left"><th class="py-1 pr-3">{{ $t('org.dnsPurpose') }}</th><th class="py-1 pr-3">{{ $t('ticket.type') }}</th><th class="py-1 pr-3">{{ $t('org.dnsHost') }}</th><th class="py-1">{{ $t('org.dnsValue') }}</th></tr>
                  </thead>
                  <tbody>
                    <tr v-for="(r, i) in d.dns" :key="i" class="border-t border-border/50 align-top">
                      <td class="py-1 pr-3 whitespace-nowrap">{{ r.purpose }}</td>
                      <td class="py-1 pr-3">{{ r.type }}<span v-if="r.priority"> ({{ r.priority }})</span></td>
                      <td class="py-1 pr-3 font-mono break-all">{{ r.host }}</td>
                      <td class="py-1 font-mono break-all">{{ r.value }}</td>
                    </tr>
                  </tbody>
                </table>
              </div>
            </div>
          </div>

          <!-- MEMBERS -->
          <div v-if="tab === 'members'" class="space-y-4">
            <div class="bg-card border border-border rounded-lg p-4 flex gap-2">
              <input v-model.trim="newMember.nodeloc_username" :placeholder="$t('org.nodelocUsername')"
                class="flex-1 px-3 py-2 border border-input rounded-md bg-background" />
              <select v-model="newMember.role" class="px-3 py-2 border border-input rounded-md bg-background">
                <option value="member">{{ $t('org.roleMember') }}</option>
                <option value="admin">{{ $t('org.roleAdmin') }}</option>
              </select>
              <button @click="invite" :disabled="!newMember.nodeloc_username || busy"
                class="px-4 py-2 bg-primary text-primary-foreground rounded-md disabled:opacity-50">{{ $t('org.invite') }}</button>
            </div>
            <table class="w-full text-sm bg-card border border-border rounded-lg overflow-hidden">
              <thead class="text-muted-foreground bg-muted/40">
                <tr class="text-left"><th class="px-3 py-2">{{ $t('common.username') }}</th><th class="px-3 py-2">{{ $t('org.role') }}</th><th class="px-3 py-2">{{ $t('common.status') }}</th><th class="px-3 py-2"></th></tr>
              </thead>
              <tbody>
                <tr v-for="m in members" :key="m.id" class="border-t border-border/50">
                  <td class="px-3 py-2">{{ m.nodeloc_username }}</td>
                  <td class="px-3 py-2">
                    <select v-if="m.role !== 'owner'" :value="m.role" @change="changeRole(m, $event.target.value)"
                      class="px-2 py-1 border border-input rounded bg-background text-xs">
                      <option value="member">{{ $t('org.roleMember') }}</option>
                      <option value="admin">{{ $t('org.roleAdmin') }}</option>
                    </select>
                    <span v-else class="text-xs">{{ $t('org.roleOwner') }}</span>
                  </td>
                  <td class="px-3 py-2 text-xs">{{ m.status === 'active' ? $t('org.memberActive') : (m.status === 'invited' ? $t('org.memberInvited') : $t('org.memberDisabled')) }}</td>
                  <td class="px-3 py-2 text-right">
                    <button v-if="m.role !== 'owner'" @click="removeMember(m)" class="text-destructive text-xs hover:underline">{{ $t('compose.remove') }}</button>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>

          <!-- MAILBOXES -->
          <div v-if="tab === 'mailboxes'" class="space-y-4">
            <div class="bg-card border border-border rounded-lg p-4 grid gap-2 md:grid-cols-[1fr_180px_180px_auto]">
              <input v-model.trim="newMailbox.local_part" :placeholder="$t('org.prefixPlaceholder')"
                class="px-3 py-2 border border-input rounded-md bg-background" />
              <select v-model="newMailbox.domain_id" class="px-3 py-2 border border-input rounded-md bg-background">
                <option value="" disabled>{{ $t('org.selectVerifiedDomain') }}</option>
                <option v-for="d in verifiedDomains" :key="d.id" :value="d.id">{{ d.domain }}</option>
              </select>
              <select v-model="newMailbox.assignee_user_id" class="px-3 py-2 border border-input rounded-md bg-background">
                <option value="">{{ $t('org.assignToOwner') }}</option>
                <option v-for="m in activeMembers" :key="m.id" :value="m.user_id">{{ m.nodeloc_username }}</option>
              </select>
              <button @click="createMailbox" :disabled="!newMailbox.local_part || !newMailbox.domain_id || busy"
                class="px-4 py-2 bg-primary text-primary-foreground rounded-md disabled:opacity-50">{{ $t('common.create') }}</button>
            </div>
            <table class="w-full text-sm bg-card border border-border rounded-lg overflow-hidden">
              <thead class="text-muted-foreground bg-muted/40">
                <tr class="text-left"><th class="px-3 py-2">{{ $t('org.address') }}</th><th class="px-3 py-2">{{ $t('org.assignedMember') }}</th><th class="px-3 py-2">{{ $t('org.quota') }}</th><th class="px-3 py-2"></th></tr>
              </thead>
              <tbody>
                <tr v-for="mb in mailboxes" :key="mb.id" class="border-t border-border/50">
                  <td class="px-3 py-2 font-mono">{{ mb.address }}</td>
                  <td class="px-3 py-2">{{ mb.assignee_username || '—' }}</td>
                  <td class="px-3 py-2">{{ mb.quota_mb }} MB</td>
                  <td class="px-3 py-2 text-right">
                    <button @click="deleteMailbox(mb)" class="text-destructive text-xs hover:underline">{{ $t('common.delete') }}</button>
                  </td>
                </tr>
                <tr v-if="mailboxes.length === 0"><td colspan="4" class="px-3 py-6 text-center text-muted-foreground text-sm">{{ $t('mailboxes.none') }}</td></tr>
              </tbody>
            </table>
          </div>

          <!-- SEND (relay: Resend / SendFlare) -->
          <div v-if="tab === 'send'" class="space-y-4">
            <div class="bg-card border border-border rounded-lg p-4 space-y-3">
              <h3 class="font-medium">{{ $t('org.relayTitle') }}</h3>
              <p class="text-sm text-muted-foreground">
                {{ $t('org.relayHint') }}
                <br>{{ $t('org.relayPrereqPrefix') }}<b>{{ $t('org.relayVerifyDomain') }}</b>{{ $t('org.relayPrereqSuffix') }}
              </p>
              <div class="flex items-center gap-2 text-sm">
                <span>{{ $t('org.currentStatus') }}</span>
                <span :class="['text-xs px-2 py-0.5 rounded-full', sendConfigured ? 'bg-green-500/15 text-green-600 dark:text-green-400' : 'bg-muted text-muted-foreground']">
                  {{ sendConfigured ? $t('org.relayConfigured', { provider: sendProviderLabel }) : $t('org.relayNotConfigured') }}
                </span>
              </div>
              <div class="flex flex-col sm:flex-row gap-2">
                <select v-model="sendProvider" class="px-3 py-2 border border-input rounded-md bg-background sm:w-40">
                  <option value="resend">Resend</option>
                  <option value="sendflare">SendFlare</option>
                </select>
                <input v-model.trim="resendKey" type="password" :placeholder="sendProvider === 'sendflare' ? 'SendFlare API Key (live_xxx)' : 'Resend API Key (re_xxx)'"
                  class="flex-1 px-3 py-2 border border-input rounded-md bg-background" />
                <button @click="saveSend" :disabled="!resendKey || busy"
                  class="px-4 py-2 bg-primary text-primary-foreground rounded-md disabled:opacity-50">{{ $t('common.save') }}</button>
                <button v-if="sendConfigured" @click="clearSend" :disabled="busy"
                  class="px-3 py-2 border border-border rounded-md text-destructive">{{ $t('org.clear') }}</button>
              </div>
            </div>
          </div>

          <!-- PLAN -->
          <div v-if="tab === 'plan'" class="space-y-4">
            <div class="bg-card border border-border rounded-lg p-4">
              <h3 class="font-medium mb-2">{{ $t('org.currentPlan') }}</h3>
              <div v-if="subscription" class="text-sm space-y-1">
                <div>{{ $t('org.planLabel') }}<b>{{ subscription.plan?.name }}</b></div>
                <div>{{ $t('org.planLimits', { domains: subscription.plan?.max_domains, mailboxes: subscription.plan?.max_mailboxes, storage: subscription.plan?.storage_mb, send: currentSendLimit(subscription) }) }}</div>
                <div v-if="subscription.send_usage?.active">{{ $t('org.sendUsage', { sent: subscription.send_usage.sent_today, limit: usageSendLimit(subscription.send_usage) }) }}</div>
                <div>{{ $t('org.planStatus', { status: subscription.status, date: formatDate(subscription.expires_at) }) }}</div>
              </div>
              <div v-else class="text-sm text-muted-foreground">{{ $t('org.noActivePlan') }}</div>
            </div>
            <div class="bg-card border border-border rounded-lg p-4">
              <h3 class="font-medium mb-2">{{ $t('org.availablePlans') }}</h3>
              <div class="grid gap-3 md:grid-cols-3">
                <div v-for="p in plans" :key="p.id" class="border border-border rounded-lg p-3">
                  <div class="font-medium">{{ p.name }}</div>
                  <div v-if="p.price_cny_cents > 0" class="text-2xl font-semibold my-1">
                    ¥{{ yuan(p.price_cny_cents) }} <span class="text-sm font-normal text-muted-foreground">{{ $t('plan.perDays', { n: p.period_days }) }}</span>
                  </div>
                  <div v-if="p.price_points > 0" class="text-sm text-muted-foreground" :class="p.price_cny_cents > 0 ? '' : 'text-2xl font-semibold text-foreground my-1'">
                    {{ p.price_cny_cents > 0 ? $t('org.orPrefix') : '' }}{{ $t('org.pointsPerPeriod', { points: p.price_points, days: p.period_days }) }}
                  </div>
                  <div class="text-xs text-muted-foreground mt-1">{{ $t('org.planSpecs', { domains: p.max_domains, mailboxes: p.max_mailboxes, storage: p.storage_mb, send: planSendLimit(p) }) }}</div>
                  <select v-model="payChoice[p.id]" class="mt-2 w-full px-2 py-1.5 text-sm border border-input rounded-md bg-background">
                    <option v-for="opt in payOptions(p)" :key="opt.value" :value="opt.value">{{ opt.label }}</option>
                  </select>
                  <button @click="buy(p)" :disabled="busy || payOptions(p).length === 0"
                    class="mt-2 w-full px-3 py-1.5 text-sm bg-primary text-primary-foreground rounded-md hover:opacity-90 disabled:opacity-50">
                    {{ subscription ? $t('plan.renewOrUpgrade') : $t('org.buy') }}
                  </button>
                  <p v-if="payOptions(p).length === 0" class="mt-1 text-xs text-destructive">{{ $t('org.channelsDownNoDot') }}</p>
                </div>
                <div v-if="plans.length === 0" class="text-sm text-muted-foreground">{{ $t('org.noPlansConfigured') }}</div>
              </div>
            </div>
            <div class="text-right">
              <button @click="confirmDelete" class="text-destructive text-sm hover:underline">{{ $t('org.dissolve') }}</button>
            </div>
          </div>

          <!-- BRANDING -->
          <div v-if="tab === 'branding'" class="space-y-4">
            <div class="bg-card border border-border rounded-lg p-4 space-y-4">
              <div>
                <h3 class="font-medium">{{ $t('org.branding') }}</h3>
                <p class="mt-1 text-sm text-muted-foreground">
                  {{ $t('org.brandingHint') }}
                  <span v-if="branding.domains?.length">{{ $t('org.activeDomainsPrefix') }}<b>{{ branding.domains.join($t('stats.listSeparator')) }}</b>{{ $t('org.activeDomainsSuffix') }}</span>
                  <span v-else>{{ $t('org.brandingNoDomain') }}</span>
                </p>
                <p v-if="branding.enabled === false" class="mt-2 text-sm text-amber-600 dark:text-amber-400">
                  {{ $t('org.brandingDisabled') }}
                </p>
              </div>

              <div class="flex items-center gap-4">
                <div class="h-16 w-16 rounded-lg border border-border bg-muted/40 flex items-center justify-center overflow-hidden">
                  <img v-if="branding.logo_url" :src="branding.logo_url" alt="Logo" class="h-full w-full object-contain" />
                  <span v-else class="text-xs text-muted-foreground">{{ $t('org.noLogo') }}</span>
                </div>
                <div class="space-y-2">
                  <input ref="logoInput" type="file" accept="image/png,image/jpeg,image/webp,image/gif" :disabled="busy || branding.enabled === false"
                    class="block text-sm" @change="uploadLogo" />
                  <p class="text-xs text-muted-foreground">{{ $t('org.logoHint') }}</p>
                  <button v-if="branding.logo_url" @click="removeLogo" :disabled="busy"
                    class="text-xs text-destructive hover:underline">{{ $t('org.deleteLogo') }}</button>
                </div>
              </div>

              <div class="grid gap-3 sm:grid-cols-2">
                <div>
                  <label class="text-xs text-muted-foreground">{{ $t('org.brandName') }}</label>
                  <input v-model.trim="branding.brand_name" :placeholder="current.name"
                    :disabled="busy || branding.enabled === false"
                    class="mt-1 w-full px-3 py-2 border border-input rounded-md bg-background" />
                </div>
                <div>
                  <label class="text-xs text-muted-foreground">{{ $t('org.brandColor') }}</label>
                  <div class="mt-1 flex gap-2">
                    <input v-model.trim="branding.brand_primary_color" placeholder="#6d4aff"
                      :disabled="busy || branding.enabled === false"
                      class="flex-1 px-3 py-2 border border-input rounded-md bg-background" />
                    <input type="color" :value="branding.brand_primary_color || '#6d4aff'"
                      @input="branding.brand_primary_color = $event.target.value"
                      :disabled="busy || branding.enabled === false"
                      class="h-10 w-12 rounded-md border border-input bg-background" />
                  </div>
                </div>
              </div>

              <div class="text-right">
                <button @click="saveBranding" :disabled="busy || branding.enabled === false"
                  class="px-4 py-2 bg-primary text-primary-foreground rounded-md disabled:opacity-50">{{ $t('common.save') }}</button>
              </div>
            </div>
          </div>
          </template>
        </section>
        <section v-else class="text-sm text-muted-foreground">{{ $t('org.pickOrCreate') }}</section>
      </div>
    </div>

    <!-- Create org modal -->
    <div v-if="createModal" class="fixed inset-0 bg-black/40 flex items-center justify-center z-50" @click.self="createModal = false">
      <div class="bg-card border border-border rounded-lg p-6 w-full max-w-md space-y-4">
        <h3 class="text-lg font-semibold">{{ $t('org.newOrg') }}</h3>
        <input v-model.trim="newOrgName" :placeholder="$t('org.orgNamePlaceholder')" class="w-full px-3 py-2 border border-input rounded-md bg-background" />
        <div class="flex justify-end gap-2">
          <button @click="createModal = false" class="px-4 py-2 border border-border rounded-md">{{ $t('common.cancel') }}</button>
          <button @click="createOrg" :disabled="!newOrgName || busy" class="px-4 py-2 bg-primary text-primary-foreground rounded-md disabled:opacity-50">{{ $t('common.create') }}</button>
        </div>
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
const tabs = [
  { key: 'domains', label: $t('org.tabDomains') },
  { key: 'members', label: $t('org.roleMember') },
  { key: 'mailboxes', label: $t('org.tabMailboxes') },
  { key: 'send', label: $t('org.tabSend') },
  { key: 'plan', label: $t('notifications.kindPlan') },
  { key: 'branding', label: $t('org.tabBranding') },
]

const orgs = ref([])
const current = ref(null)
const tab = ref('domains')
const busy = ref(false)

const domains = ref([])
const members = ref([])
const mailboxes = ref([])
const subscription = ref(null)
const plans = ref([])
const methods = ref({ points_enabled: false, cny_enabled: false, providers: [] })
const payChoice = ref({})
const branding = ref({ brand_name: '', brand_primary_color: '', logo_url: '', domains: [], enabled: true })
const logoInput = ref(null)
const sendConfigured = ref(false)
const sendProvider = ref('resend')
const resendKey = ref('')
const sendProviderLabel = computed(() => (sendProvider.value === 'sendflare' ? 'SendFlare' : 'Resend'))

const createModal = ref(false)
const newOrgName = ref('')
const newDomain = ref('')
const newMember = ref({ nodeloc_username: '', role: 'member' })
const newMailbox = ref({ local_part: '', domain_id: '', assignee_user_id: '' })

const verifiedDomains = computed(() => domains.value.filter((d) => d.verified))
const activeMembers = computed(() => members.value.filter((m) => m.status === 'active' && m.user_id))
const isManager = computed(() => current.value?.role === 'owner' || current.value?.role === 'admin')

function roleLabel(r) { return ({ owner: $t('org.roleOwner'), admin: $t('org.roleAdmin'), member: $t('org.roleMember') })[r] || r }
function statusLabel(s) { return ({ active: $t('developer.statusActive'), grace: $t('plan.statusGrace'), suspended: $t('org.memberDisabled'), expired: $t('plan.statusExpired') })[s] || s }
function statusClass(s) {
  return s === 'active' ? 'bg-green-500/15 text-green-600 dark:text-green-400'
    : s === 'grace' ? 'bg-amber-500/15 text-amber-600 dark:text-amber-400'
    : 'bg-destructive/15 text-destructive'
}
function formatDate(d) { return d ? new Date(d).toLocaleString() : '—' }
function planSendLimit(plan) { return Number(plan?.send_per_day) > 0 ? plan.send_per_day : $t('org.unlimited') }
function usageSendLimit(usage) { return usage?.unlimited ? $t('org.unlimited') : Number(usage?.limit || 0) }
function currentSendLimit(sub) { return sub?.send_usage?.active ? usageSendLimit(sub.send_usage) : planSendLimit(sub?.plan) }

async function loadOrgs() {
  const { data } = await orgAPI.list()
  orgs.value = data || []
  if (!current.value && orgs.value.length) selectOrg(orgs.value[0])
}

async function selectOrg(o) {
  current.value = o
  tab.value = 'domains'
  // Only managers can read these; skip for plain members to avoid 403 noise.
  if (o.role === 'owner' || o.role === 'admin') {
    await Promise.all([
      loadDomains(), loadMembers(), loadMailboxes(), loadSubscription(),
      loadPlans(), loadSendConfig(), loadPaymentMethods(), loadBranding(),
    ])
    preselectPayChoice()
  }
}

async function loadPaymentMethods() {
  try { methods.value = (await subscriptionAPI.paymentMethods()).data || methods.value } catch { /* keep defaults */ }
}

async function loadBranding() {
  try {
    branding.value = (await orgAPI.getBranding(current.value.id)).data || branding.value
  } catch {
    branding.value = { brand_name: '', brand_primary_color: '', logo_url: '', domains: [], enabled: true }
  }
}

function yuan(cents) { return (cents / 100).toFixed(2).replace(/\.00$/, '') }

/** payOptions lists the channels that can actually pay for this plan. */
function payOptions(plan) {
  const out = []
  if (plan.price_cny_cents > 0) {
    for (const p of methods.value.providers || []) {
      out.push({ value: `cny:${p.name}`, label: $t('plan.channelPrice', { label: p.label, price: yuan(plan.price_cny_cents) }) })
    }
  }
  if (plan.price_points > 0 && methods.value.points_enabled) {
    out.push({ value: 'points:nodeloc', label: $t('plan.energyPrice', { points: plan.price_points }) })
  }
  return out
}

async function saveBranding() {
  await withBusy(async () => {
    await orgAPI.updateBranding(current.value.id, {
      brand_name: branding.value.brand_name || '',
      brand_primary_color: branding.value.brand_primary_color || '',
    })
    await loadBranding()
  }, $t('org.brandingSaved'))
}

async function uploadLogo(event) {
  const file = event.target.files?.[0]
  if (!file) return
  await withBusy(async () => {
    await orgAPI.uploadLogo(current.value.id, file)
    await loadBranding()
  }, $t('org.logoUpdated'))
  if (logoInput.value) logoInput.value.value = ''
}

function removeLogo() {
  ui.showConfirm($t('org.deleteLogo'), $t('org.deleteLogoConfirm'), () =>
    withBusy(async () => { await orgAPI.deleteLogo(current.value.id); await loadBranding() }, $t('org.deleted')))
}

async function loadSendConfig() {
  resendKey.value = ''
  try {
    const data = (await orgAPI.getSendConfig(current.value.id)).data
    sendConfigured.value = !!data?.configured
    if (data?.provider) sendProvider.value = data.provider
  } catch { sendConfigured.value = false }
}
async function saveSend() {
  await withBusy(async () => { await orgAPI.setSendConfig(current.value.id, { api_key: resendKey.value, provider: sendProvider.value }); await loadSendConfig() }, $t('org.relayConfiguredToast', { provider: sendProviderLabel.value }))
}
function clearSend() {
  ui.showConfirm($t('org.clearRelay'), $t('org.clearRelayConfirm'), () =>
    withBusy(async () => { await orgAPI.deleteSendConfig(current.value.id); await loadSendConfig() }, $t('org.cleared')),
    { confirmText: $t('org.confirmClear') })
}

async function loadDomains() {
  try { domains.value = (await orgAPI.listDomains(current.value.id)).data || [] } catch { domains.value = [] }
}
async function loadMembers() {
  try { members.value = (await orgAPI.listMembers(current.value.id)).data || [] } catch { members.value = [] }
}
async function loadMailboxes() {
  try { mailboxes.value = (await orgAPI.listMailboxes(current.value.id)).data || [] } catch { mailboxes.value = [] }
}
async function loadSubscription() {
  try { subscription.value = (await orgAPI.getSubscription(current.value.id)).data || null } catch { subscription.value = null }
}
async function loadPlans() {
  try { plans.value = (await orgAPI.listPlans()).data || [] } catch { plans.value = [] }
}

/** preselectPayChoice picks the first usable channel per plan; call once plans
 *  and payment methods are both loaded. */
function preselectPayChoice() {
  for (const p of plans.value) {
    const opts = payOptions(p)
    if (opts.length) payChoice.value[p.id] = opts[0].value
  }
}

async function copyId() {
  try {
    await navigator.clipboard.writeText(current.value.id)
    ui.success($t('org.orgIdCopied'))
  } catch {
    ui.error($t('org.copyFailedSelect'))
  }
}

function openCreate() { newOrgName.value = ''; createModal.value = true }
async function createOrg() {
  busy.value = true
  try {
    const { data } = await orgAPI.create({ name: newOrgName.value })
    ui.success($t('checkout.orgCreated'))
    createModal.value = false
    await loadOrgs()
    const created = orgs.value.find((o) => o.id === data.id)
    if (created) selectOrg(created)
  } catch (e) { ui.error(e.response?.data?.error || e.response?.data || $t('org.createFailed')) } finally { busy.value = false }
}

async function withBusy(fn, okMsg) {
  busy.value = true
  try { await fn(); if (okMsg) ui.success(okMsg) }
  catch (e) { ui.error(e.response?.data?.error || e.response?.data || $t('common.actionFailed')) }
  finally { busy.value = false }
}

async function addDomain() {
  await withBusy(async () => { await orgAPI.addDomain(current.value.id, newDomain.value); newDomain.value = ''; await loadDomains() }, $t('org.domainAdded'))
}
async function verifyDomain(d) {
  busy.value = true
  try {
    const { data } = await orgAPI.verifyDomain(current.value.id, d.id)
    if (data.verified) { ui.success($t('org.verifyPassed')); await loadDomains() }
    else ui.error(data.error || $t('org.verifyFailed'))
  } catch (e) { ui.error(e.response?.data?.error || $t('org.verifyFailed')) } finally { busy.value = false }
}
async function deleteDomain(d) {
  ui.showConfirm($t('org.deleteDomain'), $t('org.deleteDomainConfirm', { domain: d.domain }), () =>
    withBusy(async () => { await orgAPI.deleteDomain(current.value.id, d.id); await loadDomains() }, $t('org.deleted')))
}

async function invite() {
  await withBusy(async () => { await orgAPI.invite(current.value.id, { ...newMember.value }); newMember.value = { nodeloc_username: '', role: 'member' }; await loadMembers() }, $t('org.invited'))
}
async function changeRole(m, role) { await withBusy(async () => { await orgAPI.updateMember(current.value.id, m.id, { role }); await loadMembers() }) }
async function removeMember(m) {
  ui.showConfirm($t('org.removeMember'), $t('org.removeMemberConfirm', { name: m.nodeloc_username }), () =>
    withBusy(async () => { await orgAPI.removeMember(current.value.id, m.id); await loadMembers() }, $t('org.removed')))
}

async function createMailbox() {
  await withBusy(async () => {
    await orgAPI.createMailbox(current.value.id, { ...newMailbox.value })
    newMailbox.value = { local_part: '', domain_id: '', assignee_user_id: '' }
    await loadMailboxes()
  }, $t('mailboxes.created'))
}
async function deleteMailbox(mb) {
  ui.showConfirm($t('org.deleteMailbox'), $t('org.deleteMailboxConfirm', { address: mb.address }), () =>
    withBusy(async () => { await orgAPI.deleteMailbox(current.value.id, mb.id); await loadMailboxes() }, $t('org.deleted')))
}

async function buy(plan) {
  const choice = payChoice.value[plan.id]
  if (!choice) {
    ui.error($t('org.pickPayment'))
    return
  }
  const [currency, provider] = choice.split(':')
  busy.value = true
  try {
    const { data } = await orgAPI.createOrder(current.value.id, { plan_id: plan.id, currency, provider })
    if (data.payment_url) {
      // Hand the browser to the gateway's cashier.
      window.location.href = data.payment_url
    } else {
      ui.error($t('billing.noPayLink'))
    }
  } catch (e) { ui.error(e.response?.data?.error || e.response?.data || $t('checkout.payStartFailed')) } finally { busy.value = false }
}

function confirmDelete() {
  ui.showConfirm($t('org.dissolveTitle'), $t('org.dissolveConfirm', { name: current.value.name }), () =>
    withBusy(async () => { await orgAPI.remove(current.value.id); current.value = null; await loadOrgs() }, $t('org.dissolved')))
}

// Show the result of a returning payment callback (?payment=success|failed).
function handlePaymentResult() {
  const p = route.query.payment
  if (!p) return
  if (p === 'success') ui.success($t('checkout.paidActive'))
  else if (p === 'pending') ui.info($t('plan.paidPending'))
  else ui.error($t('plan.paidFailed'))
  router.replace({ query: { ...route.query, payment: undefined } })
}

onMounted(async () => {
  await loadOrgs()
  handlePaymentResult()
})
</script>
