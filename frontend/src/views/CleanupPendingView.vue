<template>
  <div class="flex-1 flex flex-col h-full">
    <!-- Header -->
    <div class="border-b border-border px-4 md:px-6 py-4">
      <div class="flex flex-col gap-1">
        <h1 class="text-xl font-semibold">{{ $t('nav.pendingCleanup') }}</h1>
        <p class="text-sm text-muted-foreground">
          {{ $t('pendingCleanup.subtitle') }}
          <span v-if="hardDeleteDays">{{ $t('pendingCleanup.retention', { days: hardDeleteDays }) }}</span>
        </p>
      </div>
    </div>

    <div class="flex-1 overflow-y-auto p-4 md:p-6">
      <!-- Loading -->
      <div v-if="loading" class="flex items-center justify-center h-64">
        <div class="animate-spin rounded-full h-8 w-8 border-b-2 border-primary"></div>
      </div>

      <!-- Empty -->
      <div v-else-if="groups.length === 0" class="max-w-2xl mx-auto rounded-xl border border-border bg-card p-10 text-center">
        <div class="mx-auto mb-4 flex h-14 w-14 items-center justify-center rounded-full bg-green-100 dark:bg-green-900/30 text-green-600 dark:text-green-400">
          <svg class="h-7 w-7" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
            <path d="M22 11.08V12a10 10 0 11-5.93-9.14"></path>
            <polyline points="22 4 12 14.01 9 11.01"></polyline>
          </svg>
        </div>
        <h2 class="text-lg font-semibold">{{ $t('pendingCleanup.empty') }}</h2>
        <p class="mt-2 text-sm text-muted-foreground">{{ $t('pendingCleanup.emptyHint') }}</p>
      </div>

      <!-- Timeline -->
      <div v-else class="max-w-3xl mx-auto">
        <div class="relative">
          <!-- Vertical line -->
          <div class="absolute left-4 top-0 bottom-0 w-px bg-border"></div>

          <div v-for="group in groups" :key="group.date" class="mb-8 last:mb-0">
            <!-- Group header -->
            <div class="relative flex items-center gap-3 mb-3">
              <div :class="['relative z-10 flex items-center justify-center w-8 h-8 rounded-full border-2 bg-card', group.type === 'at_risk' ? 'border-amber-400' : 'border-orange-400']">
                <svg v-if="group.type === 'at_risk'" class="w-4 h-4 text-amber-500" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                  <path d="M10.29 3.86L1.82 18a2 2 0 001.71 3h16.94a2 2 0 001.71-3L13.71 3.86a2 2 0 00-3.42 0z"/>
                  <line x1="12" y1="9" x2="12" y2="13"/><line x1="12" y1="17" x2="12.01" y2="17"/>
                </svg>
                <svg v-else class="w-4 h-4 text-orange-500" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                  <circle cx="12" cy="12" r="10"/><polyline points="12 6 12 12 16 14"/>
                </svg>
              </div>
              <div>
                <div class="text-sm font-semibold">{{ group.label }}</div>
                <div class="text-xs text-muted-foreground">
                  {{ group.type === 'at_risk' ? $t('pendingCleanup.groupAtRisk', { n: group.mails.length }) : $t('pendingCleanup.groupScheduled', { n: group.mails.length }) }}
                </div>
              </div>
            </div>

            <!-- Mail items -->
            <div class="ml-4 pl-7 space-y-2">
              <div
                v-for="mail in group.mails"
                :key="mail.id"
                :class="['flex items-center gap-3 p-3 rounded-lg border bg-card hover:bg-accent/50 transition-colors', mail.status === 'at_risk' ? 'border-amber-200 dark:border-amber-800/50' : 'border-border']"
              >
                <div class="flex-1 min-w-0">
                  <div class="flex items-center gap-2 text-sm">
                    <span class="font-medium truncate">{{ mail.fromName || mail.fromAddress }}</span>
                    <span v-if="mail.fromName" class="text-muted-foreground text-xs truncate hidden sm:inline">&lt;{{ mail.fromAddress }}&gt;</span>
                  </div>
                  <div class="text-sm truncate mt-0.5">{{ mail.subject || $t('common.noSubject') }}</div>
                  <div class="flex items-center gap-3 mt-1 text-xs text-muted-foreground">
                    <span>{{ $t('pendingCleanup.receivedAt', { time: formatDateTime(mail.receivedAt) }) }}</span>
                    <span :class="['px-1.5 py-0.5 rounded', mail.status === 'at_risk' ? 'bg-amber-100 dark:bg-amber-900/30 text-amber-600 dark:text-amber-400' : 'bg-orange-100 dark:bg-orange-900/30 text-orange-600 dark:text-orange-400']">
                      {{ reasonLabel(mail.deletionReason) }}
                    </span>
                    <span v-if="mail.size > 0">{{ formatSize(mail.size) }}</span>
                    <svg v-if="mail.hasAttachments" class="w-3 h-3" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2">
                      <path stroke-linecap="round" stroke-linejoin="round" d="M15.172 7l-6.586 6.586a2 2 0 102.828 2.828l6.414-6.586a4 4 0 00-5.656-5.656l-6.415 6.585a6 6 0 108.486 8.486L20.5 13"/>
                    </svg>
                  </div>
                </div>
                <div class="text-xs flex-shrink-0 text-right">
                  <template v-if="mail.status === 'at_risk'">
                    <div class="text-amber-500 font-medium">{{ $t('pendingCleanup.pending') }}</div>
                    <div class="text-muted-foreground">{{ $t('pendingCleanup.keepFlaggedHint') }}</div>
                  </template>
                  <template v-else>
                    <div class="text-muted-foreground">{{ formatDateTime(mail.estimatedDeleteAt) }}</div>
                    <div class="text-orange-500">{{ $t('pendingCleanup.cleanup') }}</div>
                  </template>
                </div>
              </div>
            </div>
          </div>
        </div>

        <div class="mt-8 pt-4 border-t border-border text-center text-sm text-muted-foreground">
          {{ $t('pendingCleanup.totalPending', { n: total }) }}
        </div>
      </div>
    </div>
  </div>
</template>

<script setup>
import { translate as $t, dateLocale } from '@/i18n'
import { ref, computed, onMounted } from 'vue'
import { cleanupAPI } from '@/api'

const loading = ref(true)
const mails = ref([])
const hardDeleteDays = ref(7)

const reasonMap = {
  quota_cleanup: $t('pendingCleanup.reasonOverQuota'),
  time_cleanup: $t('pendingCleanup.reasonExpired'),
  spam_auto_cleanup: $t('pendingCleanup.reasonSpam'),
  empty_spam: $t('pendingCleanup.reasonEmptyTrash'),
  legacy_pending_delete_cleanup: $t('pendingCleanup.reasonExpired'),
  filter_delete: $t('pendingCleanup.reasonRule'),
  imap_expunge: $t('pendingCleanup.reasonImap'),
  pop3_delete: $t('pendingCleanup.reasonPop3')
}

function reasonLabel(r) {
  return reasonMap[r] || r || $t('pendingCleanup.reasonSystem')
}

const total = computed(() => mails.value.length)

const groups = computed(() => {
  const map = new Map()
  const atRisk = mails.value.filter(m => m.status === 'at_risk')
  if (atRisk.length > 0) {
    map.set('at_risk', { date: 'at_risk', label: $t('pendingCleanup.nextRun'), type: 'at_risk', mails: atRisk })
  }
  for (const mail of mails.value.filter(m => m.status === 'pending_delete')) {
    const d = mail.estimatedDeleteAt ? new Date(mail.estimatedDeleteAt) : null
    const key = d ? d.toLocaleDateString(dateLocale()) : 'unknown'
    if (!map.has(key)) {
      map.set(key, { date: key, label: d ? dayLabel(d) : $t('pendingCleanup.unknownTime'), type: 'pending', mails: [] })
    }
    map.get(key).mails.push(mail)
  }
  return Array.from(map.values())
})

function dayLabel(d) {
  const now = new Date()
  const today = new Date(now.getFullYear(), now.getMonth(), now.getDate())
  const target = new Date(d.getFullYear(), d.getMonth(), d.getDate())
  const diff = Math.round((target - today) / 86400000)
  if (diff === 0) return $t('common.today')
  if (diff === 1) return $t('common.tomorrow')
  if (diff === 2) return $t('common.dayAfterTomorrow')
  if (diff < 0) return $t('pendingCleanup.overdue', { n: Math.abs(diff) })
  return $t('pendingCleanup.inDays', { n: diff, date: d.toLocaleDateString(dateLocale(), { month: 'long', day: 'numeric' }) })
}

function formatDateTime(iso) {
  if (!iso) return ''
  return new Date(iso).toLocaleString(dateLocale(), { month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' })
}

function formatSize(bytes) {
  if (!bytes) return '0 B'
  if (bytes < 1024) return bytes + ' B'
  if (bytes < 1048576) return (bytes / 1024).toFixed(1) + ' KB'
  return (bytes / 1048576).toFixed(1) + ' MB'
}

onMounted(async () => {
  try {
    const res = await cleanupAPI.getPending()
    const data = res.data || {}
    mails.value = data.mails || []
    hardDeleteDays.value = data.hardDeleteDays || 7
  } catch {
    mails.value = []
  } finally {
    loading.value = false
  }
})
</script>
