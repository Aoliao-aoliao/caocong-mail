<template>
  <div class="flex-1 flex flex-col h-full">
    <!-- Header -->
    <div class="border-b border-border px-4 md:px-6 py-4">
      <div class="flex flex-col gap-2 md:flex-row md:items-center md:justify-between">
        <div>
          <h1 class="text-xl font-semibold">{{ $t('nav.stats') }}</h1>
          <p class="text-sm text-muted-foreground">{{ $t('stats.subtitle') }}</p>
        </div>
        <div class="flex gap-1">
          <button
            v-for="opt in periodOptions"
            :key="opt.value"
            type="button"
            :class="['px-3 py-1.5 text-xs rounded-md border transition-colors', period === opt.value ? 'bg-primary text-primary-foreground border-primary' : 'border-border hover:bg-accent']"
            @click="changePeriod(opt.value)"
          >{{ opt.label }}</button>
        </div>
      </div>
    </div>

    <div class="flex-1 overflow-y-auto p-4 md:p-6">
      <!-- Loading -->
      <div v-if="loading" class="flex items-center justify-center h-64">
        <div class="animate-spin rounded-full h-8 w-8 border-b-2 border-primary"></div>
      </div>

      <!-- Error -->
      <div v-if="errorMsg" class="mb-4 rounded-lg border border-destructive/50 bg-destructive/10 px-4 py-3 text-sm text-destructive">
        {{ errorMsg }}
      </div>

      <div v-if="!loading" class="mx-auto max-w-7xl space-y-6">

        <!-- Top stat cards -->
        <div class="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
          <div class="rounded-xl border border-border bg-card p-5">
            <div class="flex items-center gap-3">
              <div class="flex h-10 w-10 items-center justify-center rounded-lg bg-violet-500/10 text-violet-500">
                <svg class="h-5 w-5" fill="none" stroke="currentColor" stroke-width="2" viewBox="0 0 24 24" stroke-linecap="round" stroke-linejoin="round">
                  <polyline points="22 12 16 12 14 15 10 15 8 12 2 12"/>
                  <path d="M5.45 5.11L2 12v6a2 2 0 002 2h16a2 2 0 002-2v-6l-3.45-6.89A2 2 0 0016.76 4H7.24a2 2 0 00-1.79 1.11z"/>
                </svg>
              </div>
              <div>
                <div class="text-sm text-muted-foreground">{{ $t('stats.totalReceived') }}</div>
                <div class="text-2xl font-semibold">{{ fmt(overview.mail?.totalReceived) }}</div>
              </div>
            </div>
          </div>

          <div class="rounded-xl border border-border bg-card p-5">
            <div class="flex items-center gap-3">
              <div class="flex h-10 w-10 items-center justify-center rounded-lg bg-green-500/10 text-green-500">
                <svg class="h-5 w-5" fill="none" stroke="currentColor" stroke-width="2" viewBox="0 0 24 24" stroke-linecap="round" stroke-linejoin="round">
                  <line x1="22" y1="2" x2="11" y2="13"/><polygon points="22 2 15 22 11 13 2 9 22 2"/>
                </svg>
              </div>
              <div>
                <div class="text-sm text-muted-foreground">{{ $t('stats.totalSent') }}</div>
                <div class="text-2xl font-semibold">{{ fmt(overview.sent?.totalSent) }}</div>
              </div>
            </div>
          </div>

          <div class="rounded-xl border border-border bg-card p-5">
            <div class="flex items-center gap-3">
              <div class="flex h-10 w-10 items-center justify-center rounded-lg bg-amber-500/10 text-amber-500">
                <svg class="h-5 w-5" fill="none" stroke="currentColor" stroke-width="2" viewBox="0 0 24 24" stroke-linecap="round" stroke-linejoin="round">
                  <path d="M4 4h16c1.1 0 2 .9 2 2v12c0 1.1-.9 2-2 2H4c-1.1 0-2-.9-2-2V6c0-1.1.9-2 2-2z"/>
                  <polyline points="22,6 12,13 2,6"/>
                </svg>
              </div>
              <div>
                <div class="text-sm text-muted-foreground">{{ $t('stats.unread') }}</div>
                <div class="text-2xl font-semibold">{{ fmt(overview.mail?.totalUnread) }}</div>
              </div>
            </div>
          </div>

          <div class="rounded-xl border border-border bg-card p-5">
            <div class="flex items-center gap-3">
              <div class="flex h-10 w-10 items-center justify-center rounded-lg bg-purple-500/10 text-purple-500">
                <svg class="h-5 w-5" fill="none" stroke="currentColor" stroke-width="2" viewBox="0 0 24 24" stroke-linecap="round" stroke-linejoin="round">
                  <ellipse cx="12" cy="5" rx="9" ry="3"/>
                  <path d="M21 12c0 1.66-4 3-9 3s-9-1.34-9-3"/>
                  <path d="M3 5v14c0 1.66 4 3 9 3s9-1.34 9-3V5"/>
                </svg>
              </div>
              <div>
                <div class="text-sm text-muted-foreground">{{ $t('stats.storageUsed') }}</div>
                <div class="text-lg font-semibold">{{ formatSize(overview.storage?.used) }}</div>
                <div v-if="overview.storage?.quota > 0" class="text-xs text-muted-foreground">
                  / {{ formatSize(overview.storage?.quota) }} ({{ overview.storage?.percent }}%)
                </div>
              </div>
            </div>
          </div>
        </div>

        <!-- Secondary stats row -->
        <div class="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
          <div class="rounded-lg border border-border bg-card px-4 py-3 flex items-center justify-between">
            <span class="text-sm text-muted-foreground">{{ $t('stats.sentToday') }}</span>
            <span class="text-lg font-semibold">{{ fmt(overview.sent?.todaySent) }}</span>
          </div>
          <div class="rounded-lg border border-border bg-card px-4 py-3 flex items-center justify-between">
            <span class="text-sm text-muted-foreground">{{ $t('stats.drafts') }}</span>
            <span class="text-lg font-semibold">{{ fmt(overview.sent?.totalDrafts) }}</span>
          </div>
          <div class="rounded-lg border border-border bg-card px-4 py-3 flex items-center justify-between">
            <span class="text-sm text-muted-foreground">{{ $t('stats.sendFailures') }}</span>
            <span class="text-lg font-semibold">{{ fmt(overview.sent?.totalFailed) }}</span>
          </div>
          <div class="rounded-lg border border-border bg-card px-4 py-3 flex items-center justify-between">
            <span class="text-sm text-muted-foreground">{{ $t('stats.averageSize') }}</span>
            <span class="text-lg font-semibold">{{ formatSize(overview.mail?.avgMailSizeBytes) }}</span>
          </div>
        </div>

        <!-- Trend chart + Mail distribution -->
        <div class="grid gap-6 xl:grid-cols-[minmax(0,2fr)_minmax(0,1fr)]">
          <!-- Trend chart -->
          <div class="rounded-xl border border-border bg-card p-5">
            <div class="flex items-center justify-between mb-4">
              <h2 class="font-semibold">{{ $t('stats.trend') }}</h2>
              <div class="flex items-center gap-4 text-xs text-muted-foreground">
                <span class="flex items-center gap-1.5">
                  <span class="inline-block w-3 h-3 rounded-sm bg-violet-500/80"></span>{{ $t('stats.received') }}
                </span>
                <span class="flex items-center gap-1.5">
                  <span class="inline-block w-3 h-3 rounded-sm bg-green-500/80"></span>{{ $t('stats.sent') }}
                </span>
              </div>
            </div>

            <div v-if="chartData.length === 0" class="flex items-center justify-center h-48 text-sm text-muted-foreground">
              {{ $t('stats.noData') }}
            </div>
            <div v-else>
              <!-- Y-axis label -->
              <div class="flex items-center gap-2 mb-1">
                <span class="text-[10px] text-muted-foreground w-8 text-right">{{ chartMax }}</span>
                <div class="flex-1"></div>
              </div>
              <!-- Bars -->
              <div class="flex items-end gap-px" style="height: 192px;">
                <div
                  v-for="(d, i) in chartData"
                  :key="d.date"
                  class="flex-1 flex gap-px items-end group relative"
                  style="min-width: 0;"
                >
                  <div
                    class="flex-1 bg-violet-500/80 rounded-t-sm transition-all duration-300"
                    :style="{ height: barHeight(d.received) }"
                  ></div>
                  <div
                    class="flex-1 bg-green-500/80 rounded-t-sm transition-all duration-300"
                    :style="{ height: barHeight(d.sent) }"
                  ></div>
                  <!-- Tooltip -->
                  <div class="absolute bottom-full left-1/2 -translate-x-1/2 mb-2 hidden group-hover:block z-10 pointer-events-none">
                    <div class="bg-popover text-popover-foreground border border-border rounded-md px-2 py-1 text-xs whitespace-nowrap shadow-md">
                      <div class="font-medium">{{ d.date }}</div>
                      <div>{{ $t('stats.receivedSent', { received: d.received, sent: d.sent }) }}</div>
                    </div>
                  </div>
                </div>
              </div>
              <!-- X-axis labels -->
              <div class="flex mt-1">
                <div
                  v-for="(d, i) in chartData"
                  :key="'label-' + d.date"
                  class="flex-1 text-center"
                  style="min-width: 0;"
                >
                  <span v-if="showLabel(i)" class="text-[10px] text-muted-foreground">{{ d.date.slice(5) }}</span>
                </div>
              </div>
            </div>
          </div>

          <!-- Mail distribution -->
          <div class="rounded-xl border border-border bg-card p-5">
            <h2 class="font-semibold mb-4">{{ $t('stats.distribution') }}</h2>
            <div v-if="!overview.mail" class="text-sm text-muted-foreground text-center py-8">{{ $t('stats.noData') }}</div>
            <div v-else class="space-y-3">
              <div v-for="item in distributionItems" :key="item.label" class="flex items-center gap-3">
                <span class="text-sm w-16 text-right shrink-0 text-muted-foreground">{{ item.label }}</span>
                <div class="flex-1 h-5 bg-muted rounded-full overflow-hidden">
                  <div
                    :class="['h-full rounded-full transition-all duration-500', item.color]"
                    :style="{ width: item.percent + '%' }"
                  ></div>
                </div>
                <span class="text-sm w-12 text-right font-mono shrink-0">{{ fmt(item.count) }}</span>
              </div>
            </div>
          </div>
        </div>

        <!-- Storage + Top contacts -->
        <div class="grid gap-6 xl:grid-cols-2">
          <!-- Storage -->
          <div class="rounded-xl border border-border bg-card p-5">
            <h2 class="font-semibold mb-4">{{ $t('stats.storageUsed') }}</h2>
            <div v-if="overview.storage && overview.storage.quota > 0">
              <div class="flex items-center justify-between text-sm mb-2">
                <span class="text-muted-foreground">{{ formatSize(overview.storage.used) }} / {{ formatSize(overview.storage.quota) }}</span>
                <span :class="['font-medium', overview.storage.percent >= 90 ? 'text-destructive' : '']">
                  {{ overview.storage.percent }}%
                </span>
              </div>
              <div class="h-3 rounded-full bg-muted overflow-hidden">
                <div
                  :class="['h-full rounded-full transition-all duration-500', overview.storage.percent >= 95 ? 'bg-destructive' : overview.storage.percent >= 80 ? 'bg-amber-500' : 'bg-primary']"
                  :style="{ width: `${Math.min(overview.storage.percent, 100)}%` }"
                ></div>
              </div>
              <p :class="['mt-3 text-xs', overview.storage.percent >= 95 ? 'text-destructive' : 'text-muted-foreground']">
                {{ overview.storage.percent >= 95 ? $t('stats.storageLow') : $t('stats.storageOk') }}
              </p>
            </div>
            <div v-else class="text-sm text-muted-foreground">
              <p>{{ $t('stats.usedNoLimit', { size: formatSize(overview.storage?.used || 0) }) }}</p>
            </div>
          </div>

          <!-- Top contacts -->
          <div class="rounded-xl border border-border bg-card p-5">
            <h2 class="font-semibold mb-4">{{ $t('stats.topContacts') }}</h2>
            <div v-if="topContacts.length === 0" class="text-sm text-muted-foreground text-center py-8">{{ $t('stats.noData') }}</div>
            <div v-else class="space-y-0.5 max-h-64 overflow-y-auto">
              <div
                v-for="(c, i) in topContacts"
                :key="c.address"
                class="flex items-center justify-between py-2 px-1 rounded-md hover:bg-accent/30 transition-colors"
              >
                <div class="flex items-center gap-2 min-w-0 flex-1">
                  <span class="text-xs text-muted-foreground w-5 text-right shrink-0">{{ i + 1 }}</span>
                  <span class="text-sm truncate">{{ c.address }}</span>
                </div>
                <span class="text-sm text-muted-foreground font-mono shrink-0 ml-3">{{ $t('cleanup.messageCount', { n: c.count }) }}</span>
              </div>
            </div>
          </div>
        </div>

      </div>
    </div>
  </div>
</template>

<script setup>
import { translate as $t } from '@/i18n'
import { ref, computed, onMounted } from 'vue'
import { statsAPI } from '@/api'

const loading = ref(true)
const errorMsg = ref('')
const overview = ref({})
const trends = ref({ received: [], sent: [] })
const topContacts = ref([])
const period = ref(30)

const periodOptions = [
  { label: $t('stats.range7d'), value: 7 },
  { label: $t('stats.range30d'), value: 30 },
  { label: $t('stats.range90d'), value: 90 },
  { label: $t('stats.range365d'), value: 365 }
]

const chartData = computed(() => {
  const received = trends.value.received || []
  const sent = trends.value.sent || []
  const map = new Map()
  for (const d of received) map.set(d.date, { date: d.date, received: d.count, sent: 0 })
  for (const d of sent) {
    const existing = map.get(d.date)
    if (existing) existing.sent = d.count
    else map.set(d.date, { date: d.date, received: 0, sent: d.count })
  }
  return Array.from(map.values()).sort((a, b) => a.date.localeCompare(b.date))
})

const chartMax = computed(() =>
  chartData.value.length === 0 ? 0 : Math.max(...chartData.value.map(d => Math.max(d.received, d.sent)), 1)
)

function barHeight(val) {
  if (chartMax.value === 0) return '0px'
  const pct = val / chartMax.value * 100
  return Math.max(pct, val > 0 ? 2 : 0) + '%'
}

function showLabel(i) {
  const total = chartData.value.length
  if (total <= 10) return true
  const step = Math.max(Math.floor(total / 6), 1)
  return i % step === 0 || i === total - 1
}

const distributionItems = computed(() => {
  const m = overview.value.mail
  if (!m) return []
  const inbox = m.totalReceived - m.totalSpam - m.totalArchived - m.totalDeleted
  const items = [
    { label: $t('nav.inbox'), count: Math.max(inbox, 0), color: 'bg-violet-500' },
    { label: $t('nav.archived'), count: m.totalArchived, color: 'bg-purple-500' },
    { label: $t('nav.spam'), count: m.totalSpam, color: 'bg-amber-500' },
    { label: $t('nav.trash'), count: m.totalDeleted, color: 'bg-red-500' },
    { label: $t('stats.withAttachments'), count: m.totalWithAttachments, color: 'bg-purple-500' },
    { label: $t('inbox.flagged'), count: m.totalFlagged, color: 'bg-orange-500' }
  ]
  const max = Math.max(...items.map(i => i.count), 1)
  return items.map(i => ({ ...i, percent: Math.max(i.count / max * 100, i.count > 0 ? 2 : 0) }))
})

function fmt(n) {
  return n == null ? '0' : Number(n).toLocaleString()
}

function formatSize(bytes) {
  if (!bytes || bytes === 0) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  let i = 0, v = bytes
  while (v >= 1024 && i < units.length - 1) { v /= 1024; i++ }
  return v.toFixed(i === 0 ? 0 : 1) + ' ' + units[i]
}

async function changePeriod(val) {
  period.value = val
  try {
    const res = await statsAPI.getTrends(val)
    trends.value = res?.data || { received: [], sent: [] }
  } catch (e) {
    console.error($t('stats.trendLoadFailed'), e)
  }
}

async function loadAll() {
  loading.value = true
  errorMsg.value = ''
  const errors = []
  const [r1, r2, r3] = await Promise.allSettled([
    statsAPI.getOverview(),
    statsAPI.getTrends(period.value),
    statsAPI.getTopContacts(10)
  ])
  if (r1.status === 'fulfilled') overview.value = r1.value?.data || {}
  else { errors.push($t('stats.overview')); console.error($t('stats.overviewFailed'), r1.reason) }
  if (r2.status === 'fulfilled') trends.value = r2.value?.data || { received: [], sent: [] }
  else { errors.push($t('stats.trendShort')); console.error($t('stats.trendFailed'), r2.reason) }
  if (r3.status === 'fulfilled') topContacts.value = r3.value?.data?.recipients || []
  else { errors.push($t('stats.contactsShort')); console.error($t('contacts.loadFailed'), r3.reason) }
  if (errors.length > 0) errorMsg.value = $t('stats.loadFailed', { what: errors.join($t('stats.listSeparator')) })
  loading.value = false
}

onMounted(loadAll)
</script>
