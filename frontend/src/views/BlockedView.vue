<template>
  <div class="flex-1 flex flex-col h-full">
    <div class="border-b border-border px-6 py-4">
      <div class="flex items-center justify-between">
        <h1 class="text-xl font-semibold">{{ $t('quarantine.title') }}</h1>
        <div class="text-sm text-muted-foreground">{{ $t('quarantine.totalCount', { n: total }) }}</div>
      </div>
    </div>

    <div class="flex-1 overflow-y-auto p-6">
      <div class="max-w-4xl mx-auto">
        <div v-if="loading" class="flex items-center justify-center h-64">
          <div class="animate-spin rounded-full h-8 w-8 border-b-2 border-primary"></div>
        </div>

        <div v-else-if="mails.length === 0" class="flex flex-col items-center justify-center h-64 text-muted-foreground">
          <svg class="w-16 h-16 mb-4" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="1.5" d="M9 12l2 2 4-4m5.618-4.016A11.955 11.955 0 0112 2.944a11.955 11.955 0 01-8.618 3.04A12.02 12.02 0 003 9c0 5.591 3.824 10.29 9 11.622 5.176-1.332 9-6.03 9-11.622 0-1.042-.133-2.052-.382-3.016z"/></svg>
          <p>{{ $t('quarantine.empty') }}</p>
          <p class="text-sm mt-1">{{ $t('quarantine.emptyHint') }}</p>
        </div>

        <div v-else class="divide-y divide-border">
          <button
            v-for="mail in mails"
            :key="mail.id"
            type="button"
            class="w-full text-left px-6 py-4 hover:bg-accent/50 transition-colors"
            @click="openDetail(mail)"
          >
            <div class="flex items-start justify-between gap-4">
              <div class="flex-1 min-w-0">
                <div class="flex items-center gap-2 mb-1">
                  <span :class="[getCategoryClass(mail.category), 'px-2 py-0.5 text-xs rounded-full']">{{ getCategoryName(mail.category) }}</span>
                  <span :class="[getStatusClass(mail.status), 'px-2 py-0.5 text-xs rounded-full']">{{ getStatusName(mail.status) }}</span>
                </div>
                <div class="font-medium truncate">{{ mail.subject || $t('common.noSubject') }}</div>
                <div class="text-sm text-muted-foreground truncate mt-1">{{ $t('quarantine.fromLabel') }}{{ mail.fromAddress }}</div>
              </div>
              <div class="text-xs text-muted-foreground whitespace-nowrap">{{ formatDate(mail.createdAt) }}</div>
            </div>
          </button>
        </div>
      </div>
    </div>

    <div v-if="total > pageSize" class="border-t border-border px-6 py-3 flex justify-between items-center">
      <div class="text-sm text-muted-foreground">{{ $t('common.pageOf', { page, total: Math.ceil(total / pageSize) }) }}</div>
      <div class="flex gap-2">
        <button type="button" @click="prevPage" :disabled="page <= 1" class="px-3 py-1.5 text-sm border rounded-md hover:bg-accent disabled:opacity-50 disabled:cursor-not-allowed">{{ $t('common.prevPage') }}</button>
        <button type="button" @click="nextPage" :disabled="page >= Math.ceil(total / pageSize)" class="px-3 py-1.5 text-sm border rounded-md hover:bg-accent disabled:opacity-50 disabled:cursor-not-allowed">{{ $t('common.nextPage') }}</button>
      </div>
    </div>

    <div v-if="currentMail" class="fixed inset-0 bg-black/50 flex items-center justify-center z-50 p-4" @click.self="closeDetail">
      <div class="bg-card rounded-lg border border-border w-full max-w-2xl max-h-[85vh] overflow-hidden flex flex-col shadow-xl">
        <div class="px-6 py-4 border-b border-border flex justify-between items-start">
          <div>
            <h2 class="text-lg font-semibold">{{ $t('quarantine.detail') }}</h2>
            <div class="flex items-center gap-2 mt-1">
              <span :class="[getCategoryClass(currentMail.category), 'px-2 py-0.5 text-xs rounded-full']">{{ getCategoryName(currentMail.category) }}</span>
              <span :class="[getStatusClass(currentMail.status), 'px-2 py-0.5 text-xs rounded-full']">{{ getStatusName(currentMail.status) }}</span>
            </div>
          </div>
          <button type="button" @click="closeDetail" :disabled="busy" class="text-muted-foreground hover:text-foreground disabled:opacity-50" :aria-label="$t('common.close')">
            <svg class="w-5 h-5" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M6 18L18 6M6 6l12 12"/></svg>
          </button>
        </div>

        <div class="flex-1 overflow-y-auto p-6 space-y-4">
          <div class="grid grid-cols-1 sm:grid-cols-2 gap-4 text-sm">
            <div><span class="text-muted-foreground">{{ $t('quarantine.from') }}</span><span class="font-medium break-all">{{ currentMail.fromAddress }}</span></div>
            <div><span class="text-muted-foreground">{{ $t('quarantine.to') }}</span><span class="font-medium break-all">{{ currentMail.toAddress }}</span></div>
            <div><span class="text-muted-foreground">{{ $t('quarantine.blockedAt') }}</span><span>{{ formatDate(currentMail.createdAt) }}</span></div>
            <div><span class="text-muted-foreground">{{ $t('quarantine.matchedRule') }}</span><span>{{ currentMail.matchedReason || $t('quarantine.unknownRule') }}</span></div>
          </div>

          <div>
            <h3 class="font-medium mb-2">{{ $t('common.subject') }}</h3>
            <p class="bg-accent/50 p-3 rounded-md break-words">{{ currentMail.subject || $t('common.noSubject') }}</p>
          </div>

          <div>
            <h3 class="font-medium mb-2">{{ $t('quarantine.reason') }}</h3>
            <p class="bg-yellow-50 dark:bg-yellow-900/20 text-yellow-800 dark:text-yellow-200 p-3 rounded-md text-sm break-words">{{ currentMail.matchedReason || $t('quarantine.matchedFilter') }}</p>
          </div>

          <div class="rounded-md border border-yellow-300/60 bg-yellow-50/80 dark:bg-yellow-900/20 p-3 text-sm text-yellow-900 dark:text-yellow-100">
            {{ $t('quarantine.previewWarning') }}
          </div>

          <div class="border-t border-border pt-4">
            <h3 class="font-medium mb-2">{{ $t('quarantine.body') }}</h3>
            <div class="rounded-md border border-border bg-background p-4 text-sm">
              <div v-if="loadingDetail" class="text-muted-foreground">{{ $t('quarantine.loadingBody') }}</div>
              <div v-else-if="currentMail.bodyHtml" class="prose prose-sm max-w-none overflow-x-auto dark:prose-invert mail-content" v-html="sanitizeHtml(currentMail.bodyHtml)"></div>
              <pre v-else-if="currentMail.bodyText" class="whitespace-pre-wrap break-words">{{ currentMail.bodyText }}</pre>
              <div v-else class="text-muted-foreground">{{ $t(currentMail.status === 'unavailable' ? 'quarantine.legacyUnavailable' : 'quarantine.noBody') }}</div>
            </div>
          </div>
        </div>

        <div class="px-6 py-4 border-t border-border flex flex-wrap justify-end gap-3">
          <button type="button" @click="closeDetail" :disabled="busy" class="px-4 py-2 border border-border rounded-md hover:bg-accent transition-colors disabled:opacity-50">{{ $t('common.close') }}</button>
          <button type="button" @click="deleteMail" :disabled="busy || loadingDetail || currentMail.status === 'releasing'" class="px-4 py-2 border border-red-500 text-red-600 dark:text-red-400 rounded-md hover:bg-red-500/10 disabled:opacity-50">
            {{ busyAction === 'delete' ? $t('quarantine.deleting') : $t('quarantine.delete') }}
          </button>
          <button v-if="currentMail.canRelease" type="button" @click="releaseMail" :disabled="busy || loadingDetail" class="px-4 py-2 bg-primary text-primary-foreground rounded-md hover:opacity-90 disabled:opacity-50">
            {{ busyAction === 'release' ? $t('quarantine.releasing') : $t('quarantine.release') }}
          </button>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup>
import { onMounted, ref } from 'vue'
import DOMPurify from 'dompurify'
import { quarantineAPI } from '@/api'
import { dateLocale, translate as $t } from '@/i18n'
import { useUIStore } from '@/stores/ui'

const ui = useUIStore()
const mails = ref([])
const total = ref(0)
const page = ref(1)
const pageSize = ref(20)
const loading = ref(true)
const currentMail = ref(null)
const loadingDetail = ref(false)
const busyAction = ref('')
const busy = ref(false)
let listRequestGeneration = 0
let detailRequestGeneration = 0

async function loadMails() {
  const generation = ++listRequestGeneration
  loading.value = true
  try {
    const { data } = await quarantineAPI.list({ page: page.value, pageSize: pageSize.value })
    if (generation !== listRequestGeneration) return
    mails.value = data?.mails || []
    total.value = Number(data?.total || 0)
    const lastPage = Math.max(1, Math.ceil(total.value / pageSize.value))
    if (page.value > lastPage) {
      page.value = lastPage
      await loadMails()
    }
  } catch (_) {
    if (generation === listRequestGeneration) ui.toast($t('quarantine.loadFailed'), 'error')
  } finally {
    if (generation === listRequestGeneration) loading.value = false
  }
}

async function openDetail(mail) {
  const generation = ++detailRequestGeneration
  currentMail.value = { ...mail }
  loadingDetail.value = true
  try {
    const { data } = await quarantineAPI.get(mail.id)
    if (generation !== detailRequestGeneration) return
    currentMail.value = data
  } catch (_) {
    if (generation !== detailRequestGeneration) return
    currentMail.value = null
    ui.toast($t('quarantine.loadDetailFailed'), 'error')
  } finally {
    if (generation === detailRequestGeneration) loadingDetail.value = false
  }
}

function closeDetail() {
  if (busy.value) return
  detailRequestGeneration++
  loadingDetail.value = false
  currentMail.value = null
}

async function releaseMail() {
  if (!currentMail.value?.canRelease || busy.value || loadingDetail.value) return
  if (!window.confirm($t('quarantine.releaseConfirm'))) return
  busy.value = true
  busyAction.value = 'release'
  try {
    await quarantineAPI.release(currentMail.value.id)
    currentMail.value = null
    ui.toast($t('quarantine.releaseSuccess'), 'success')
    await loadMails()
  } catch (_) {
    ui.toast($t('quarantine.releaseFailed'), 'error')
  } finally {
    busy.value = false
    busyAction.value = ''
  }
}

async function deleteMail() {
  if (!currentMail.value || busy.value || loadingDetail.value || currentMail.value.status === 'releasing') return
  if (!window.confirm($t('quarantine.deleteConfirm'))) return
  busy.value = true
  busyAction.value = 'delete'
  try {
    await quarantineAPI.delete(currentMail.value.id)
    currentMail.value = null
    ui.toast($t('quarantine.deleteSuccess'), 'success')
    await loadMails()
  } catch (_) {
    ui.toast($t('quarantine.deleteFailed'), 'error')
  } finally {
    busy.value = false
    busyAction.value = ''
  }
}

function prevPage() {
  if (page.value <= 1) return
  page.value--
  loadMails()
}

function nextPage() {
  if (page.value >= Math.ceil(total.value / pageSize.value)) return
  page.value++
  loadMails()
}

function formatDate(date) {
  if (!date) return '-'
  const d = new Date(date)
  const diff = Date.now() - d.getTime()
  if (diff < 60000) return $t('notifications.justNow')
  if (diff < 3600000) return $t('notifications.minutesAgo', { n: Math.floor(diff / 60000) })
  if (diff < 86400000) return $t('notifications.hoursAgo', { n: Math.floor(diff / 3600000) })
  if (diff < 604800000) return $t('notifications.daysAgo', { n: Math.floor(diff / 86400000) })
  return d.toLocaleDateString(dateLocale())
}

// Quarantined content is untrusted by definition. Strip links, images, styles,
// forms and every attribute so opening the preview cannot make a remote request
// or turn message content into an interactive phishing surface.
function sanitizeHtml(html) {
  return DOMPurify.sanitize(html || '', {
    ALLOWED_TAGS: ['a', 'b', 'blockquote', 'br', 'code', 'div', 'em', 'h1', 'h2', 'h3', 'hr', 'li', 'ol', 'p', 'pre', 'span', 'strong', 'table', 'tbody', 'td', 'th', 'thead', 'tr', 'u', 'ul'],
    ALLOWED_ATTR: []
  })
}

function getCategoryName(category) {
  return {
    spam: $t('nav.spam'),
    blacklist: $t('quarantine.catBlacklist'),
    fraud: $t('quarantine.catFraud'),
    phishing: $t('quarantine.catPhishing'),
    adult: $t('quarantine.catAdult'),
    malware: $t('quarantine.catMalware'),
    suspicious: $t('quarantine.catSuspicious')
  }[category] || $t('quarantine.catSuspicious')
}

function getCategoryClass(category) {
  return {
    spam: 'bg-yellow-100 text-yellow-800 dark:bg-yellow-900/30 dark:text-yellow-300',
    blacklist: 'bg-red-100 text-red-800 dark:bg-red-900/30 dark:text-red-300',
    fraud: 'bg-red-100 text-red-800 dark:bg-red-900/30 dark:text-red-300',
    phishing: 'bg-orange-100 text-orange-800 dark:bg-orange-900/30 dark:text-orange-300',
    adult: 'bg-pink-100 text-pink-800 dark:bg-pink-900/30 dark:text-pink-300',
    malware: 'bg-purple-100 text-purple-800 dark:bg-purple-900/30 dark:text-purple-300'
  }[category] || 'bg-gray-100 text-gray-800 dark:bg-gray-700 dark:text-gray-300'
}

function getStatusName(status) {
  return {
    pending: $t('quarantine.statusPending'),
    releasing: $t('quarantine.statusReleasing'),
    unavailable: $t('quarantine.statusUnavailable')
  }[status] || $t('quarantine.statusUnavailable')
}

function getStatusClass(status) {
  return {
    pending: 'bg-yellow-100 text-yellow-800 dark:bg-yellow-900/30 dark:text-yellow-300',
    releasing: 'bg-blue-100 text-blue-800 dark:bg-blue-900/30 dark:text-blue-300',
    unavailable: 'bg-gray-100 text-gray-800 dark:bg-gray-700 dark:text-gray-300'
  }[status] || 'bg-gray-100 text-gray-800 dark:bg-gray-700 dark:text-gray-300'
}

onMounted(loadMails)
</script>
