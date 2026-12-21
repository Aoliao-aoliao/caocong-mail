<template>
  <div class="flex-1 flex flex-col h-full">
    <!-- Header -->
    <div class="border-b border-border px-4 md:px-6 py-4">
      <div class="flex flex-col gap-2 md:flex-row md:items-center md:justify-between">
        <div>
          <h1 class="text-xl font-semibold">{{ $t('nav.cleanup') }}</h1>
          <p class="text-sm text-muted-foreground">{{ $t('cleanup.subtitle') }}</p>
        </div>
        <div class="text-sm text-muted-foreground"> {{ $t('cleanup.mailboxCount', { n: mailboxes.length }) }} </div>
      </div>
    </div>

    <!-- Body -->
    <div class="flex-1 overflow-y-auto p-4 md:p-6">
      <div class="mx-auto max-w-7xl space-y-6">

        <!-- Row 1: Storage stats + Cleanup instructions -->
        <div class="grid gap-4 xl:grid-cols-[minmax(0,2fr)_minmax(0,1fr)]">
          <!-- Storage stats card -->
          <div class="rounded-xl border border-border bg-card p-5">
            <div class="flex flex-col gap-3 md:flex-row md:items-start md:justify-between">
              <div>
                <div class="text-sm text-muted-foreground">{{ $t('cleanup.totalUsed') }}</div>
                <div class="mt-1 text-2xl font-semibold">{{ formatSize(totalUsed) }}</div>
                <div class="mt-1 text-sm text-muted-foreground">{{ $t('cleanup.itemCount', { n: totalItems }) }}</div>
              </div>
              <div class="md:text-right">
                <div class="text-sm text-muted-foreground">{{ $t('cleanup.accountStorage') }}</div>
                <div class="mt-1 text-sm font-medium">{{ formatSize(totalUsed) }} / {{ formatSize(storageQuota) }}</div>
                <div class="mt-1 text-xs text-muted-foreground">{{ usagePercent }}%</div>
              </div>
            </div>
            <div class="mt-4 grid gap-3 sm:grid-cols-2">
              <div class="rounded-lg bg-accent/30 p-4">
                <div class="text-sm text-muted-foreground">{{ $t('cleanup.receivedMail') }}</div>
                <div class="mt-1 text-lg font-semibold">{{ formatSize(stats.inbox) }}</div>
                <div class="mt-1 text-xs text-muted-foreground">{{ $t('cleanup.messageCount', { n: stats.inboxCount }) }}</div>
              </div>
              <div class="rounded-lg bg-accent/30 p-4">
                <div class="text-sm text-muted-foreground">{{ $t('cleanup.sentDrafts') }}</div>
                <div class="mt-1 text-lg font-semibold">{{ formatSize(stats.sent) }}</div>
                <div class="mt-1 text-xs text-muted-foreground">{{ $t('cleanup.messageCount', { n: stats.sentCount }) }}</div>
              </div>
            </div>
            <div class="mt-4">
              <div class="h-2 rounded-full bg-muted overflow-hidden">
                <div class="h-full rounded-full transition-all duration-500 bg-primary" :style="{ width: usagePercent + '%' }"></div>
              </div>
              <p class="mt-2 text-xs text-muted-foreground">{{ $t('cleanup.statsHint') }}</p>
            </div>
          </div>

          <!-- Cleanup instructions card -->
          <div class="rounded-xl border border-border bg-card p-5">
            <div class="text-sm font-medium">{{ $t('cleanup.noticeTitle') }}</div>
            <div class="mt-3 space-y-2 text-sm text-muted-foreground">
              <p>{{ $t('cleanup.noticePrefix') }}<span class="text-destructive font-semibold">{{ $t('cleanup.noticeStrong') }}</span>{{ $t('cleanup.noticePeriod') }}</p>
              <p>{{ $t('cleanup.noticeBody') }}</p>
              <p>{{ $t('cleanup.noticeHint') }}</p>
            </div>
          </div>
        </div>

        <!-- Row 2: Mailbox list + Mail list -->
        <div class="grid gap-6 xl:grid-cols-[320px_minmax(0,1fr)]">
          <!-- Mailbox list -->
          <div class="rounded-xl border border-border bg-card overflow-hidden">
            <div class="border-b border-border px-4 py-3">
              <h2 class="font-semibold">{{ $t('cleanup.mailboxUsage') }}</h2>
            </div>
            <div class="max-h-[70vh] overflow-y-auto">
              <button
                v-for="mb in mailboxes"
                :key="mb.id"
                type="button"
                @click="selectMailbox(mb)"
                :class="['w-full border-b border-border/80 px-4 py-4 text-left transition-colors last:border-b-0',
                  selectedMailbox?.id === mb.id ? 'bg-accent/60' : 'hover:bg-accent/30']"
              >
                <div class="flex items-start justify-between gap-3">
                  <div class="min-w-0">
                    <div class="truncate font-medium">{{ mb.address }}</div>
                    <!-- badge if any -->
                    <div class="mt-2 flex flex-wrap gap-x-3 gap-y-1 text-xs text-muted-foreground">
                      <span>{{ $t('cleanup.receivedCount', { n: mb.inboxCount }) }}</span>
                      <span>{{ $t('cleanup.sentCount', { n: mb.sentCount }) }}</span>
                      <span v-if="mb.blockedCount">{{ $t('cleanup.quarantinedCount', { n: mb.blockedCount }) }}</span>
                    </div>
                  </div>
                  <div class="shrink-0 text-right">
                    <div class="font-medium">{{ formatSize(mb.size) }}</div>
                    <div class="mt-1 text-xs text-muted-foreground">{{ $t('cleanup.items', { n: mb.itemCount }) }}</div>
                  </div>
                </div>
              </button>
            </div>
          </div>

          <!-- Mail list for selected mailbox -->
          <div class="rounded-xl border border-border bg-card overflow-hidden">
            <!-- No mailbox selected -->
            <div v-if="!selectedMailbox" class="flex flex-col items-center justify-center py-20 text-muted-foreground">
              <svg class="w-12 h-12 mb-3 opacity-30" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                <path stroke-linecap="round" stroke-linejoin="round" stroke-width="1.5" d="M3 7v10a2 2 0 002 2h14a2 2 0 002-2V9a2 2 0 00-2-2h-6l-2-2H5a2 2 0 00-2 2z"/>
              </svg>
              <p class="text-sm">{{ $t('cleanup.selectMailbox') }}</p>
            </div>

            <template v-else>
              <!-- Header -->
              <div class="border-b border-border px-4 py-4">
                <div class="flex flex-col gap-3 md:flex-row md:items-start md:justify-between">
                  <div>
                    <h2 class="font-semibold">{{ selectedMailbox.address }}</h2>
                    <p class="mt-1 text-sm text-muted-foreground">{{ $t('cleanup.itemsUsing', { n: selectedMails.length, size: formatSize(selectedMailbox.size) }) }}</p>
                    <p v-if="selectedMailbox.blockedCount" class="mt-1 text-xs text-muted-foreground">
                      {{ $t('cleanup.quarantinedUsing', { n: selectedMailbox.blockedCount, size: formatSize(selectedMailbox.blockedSize) }) }}
                    </p>
                  </div>
                  <div class="flex items-center gap-3">
                    <div class="text-sm text-muted-foreground">
                      {{ $t('cleanup.showing', { range: selectedMails.length > 0 ? '1 - ' + Math.min(page * pageSize, selectedMails.length) : '0', total: selectedMails.length }) }}
                    </div>
                    <button @click="purgeAll" :disabled="purging"
                      class="px-3 py-1.5 text-sm bg-destructive text-white rounded-md hover:opacity-90 disabled:opacity-50 whitespace-nowrap">
                      {{ purging ? $t('cleanup.purging') : $t('cleanup.purgeAll') }}
                    </button>
                  </div>
                </div>
              </div>

              <!-- Loading -->
              <div v-if="mailsLoading" class="flex items-center justify-center py-12">
                <div class="animate-spin rounded-full h-6 w-6 border-b-2 border-primary"></div>
              </div>

              <!-- Empty -->
              <div v-else-if="selectedMails.length === 0" class="flex flex-col items-center justify-center py-12 text-muted-foreground">
                <p class="text-sm">{{ $t('cleanup.nothingToClean') }}</p>
              </div>

              <!-- Mail items -->
              <div v-else class="divide-y divide-border">
                <div v-for="mail in pagedMails" :key="mail.id" class="px-4 py-4">
                  <div class="flex flex-col gap-3 md:flex-row md:items-start md:justify-between">
                    <div class="min-w-0 flex-1">
                      <!-- Badges -->
                      <div class="mb-2 flex flex-wrap items-center gap-2">
                        <span class="rounded-full px-2 py-0.5 text-xs bg-violet-100 text-violet-700 dark:bg-violet-900/30 dark:text-violet-300">{{ mail.type }}</span>
                        <span class="rounded-full px-2 py-0.5 text-xs bg-accent text-accent-foreground">{{ mail.folder }}</span>
                      </div>
                      <div class="truncate font-medium">{{ mail.subject || $t('common.noSubject') }}</div>
                      <div class="mt-1 text-sm text-muted-foreground truncate">{{ $t('cleanup.fromLabel', { from: mail.from }) }}</div>
                      <div class="mt-2 flex flex-wrap gap-x-3 gap-y-1 text-xs text-muted-foreground">
                        <span>{{ formatDate(mail.date) }}</span>
                        <span>{{ formatSize(mail.size) }}</span>
                      </div>
                    </div>
                    <div class="flex items-center gap-2 md:pl-4">
                      <div class="min-w-[88px] text-right text-sm font-medium">{{ formatSize(mail.size) }}</div>
                      <button
                        type="button"
                        @click="deleteMail(mail)"
                        :disabled="mail.deleting"
                        class="btn btn-sm btn-outline text-destructive hover:bg-destructive/10 hover:border-destructive"
                      >
                        {{ mail.deleting ? $t('cleanup.deleting') : $t('cleanup.purgeOne') }}
                      </button>
                    </div>
                  </div>
                </div>
              </div>

              <!-- Pagination -->
              <div v-if="totalPages > 1" class="border-t border-border px-4 py-3 flex items-center justify-between">
                <div class="text-xs text-muted-foreground">{{ $t('common.pageOf', { page, total: totalPages }) }}</div>
                <div class="flex gap-2">
                  <button @click="page--" :disabled="page <= 1" class="px-2 py-1 text-xs border border-border rounded-md hover:bg-accent disabled:opacity-50">{{ $t('common.prevPage') }}</button>
                  <button @click="page++" :disabled="page >= totalPages" class="px-2 py-1 text-xs border border-border rounded-md hover:bg-accent disabled:opacity-50">{{ $t('common.nextPage') }}</button>
                </div>
              </div>
            </template>
          </div>
        </div>

      </div>
    </div>
  </div>
</template>

<script setup>
import { translate as $t, dateLocale } from '@/i18n'
import { ref, computed, onMounted } from 'vue'
import { folderAPI, mailboxAPI, mailAPI, settingsAPI } from '@/api'
import { useUIStore } from '@/stores/ui'

const ui = useUIStore()

// ── 状态 ──────────────────────────────────────────────
const loading      = ref(true)
const mailsLoading = ref(false)
const page         = ref(1)
const pageSize     = 20

// ── 存储统计 ──────────────────────────────────────────
const storageQuota = ref(0)
const totalUsed    = ref(0)
const totalItems   = ref(0)
const stats = ref({ inbox: 0, inboxCount: 0, sent: 0, sentCount: 0 })

const usagePercent = computed(() =>
  storageQuota.value > 0
    ? Math.min(100, Math.round((totalUsed.value / storageQuota.value) * 100))
    : 0
)

// ── 邮箱和邮件 ────────────────────────────────────────
const mailboxes      = ref([])
const selectedMailbox = ref(null)
const selectedMails   = ref([])
let selectionGeneration = 0

const totalPages = computed(() => Math.ceil(selectedMails.value.length / pageSize))
const pagedMails = computed(() => {
  const start = (page.value - 1) * pageSize
  return selectedMails.value.slice(start, start + pageSize)
})

// ── 格式化 ────────────────────────────────────────────
function formatSize(bytes) {
  if (!bytes || bytes === 0) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB']
  let i = 0, v = bytes
  while (v >= 1024 && i < units.length - 1) { v /= 1024; i++ }
  return v.toFixed(i === 0 ? 0 : 1) + ' ' + units[i]
}

function formatDate(iso) {
  if (!iso) return '-'
  const d = new Date(iso)
  return d.toLocaleString(dateLocale(), {
    year: 'numeric', month: '2-digit', day: '2-digit',
    hour: '2-digit', minute: '2-digit'
  })
}

// ── 加载邮箱列表 ──────────────────────────────────────
async function loadMailboxes(preferredMailboxID = selectedMailbox.value?.id) {
  loading.value = true
  try {
    const res = await mailboxAPI.list()
    const list = (res.data || []).filter(mailbox => !mailbox.organization_id)
    // 每个邮箱尝试获取存储信息
    const enriched = await Promise.all(list.map(async mb => {
      try {
        const sr = await mailboxAPI.getStorage(mb.id)
        const s = sr.data || {}
        return {
          ...mb,
          size: Number(s.used_bytes || 0),
          itemCount: Number(s.mail_count || 0) + Number(s.blocked_count || 0),
          blockedCount: Number(s.blocked_count || 0),
          blockedSize: Number(s.blocked_bytes || 0),
          inboxCount: 0,
          sentCount: 0
        }
      } catch {
        return { ...mb, size: 0, itemCount: 0, blockedCount: 0, blockedSize: 0, inboxCount: 0, sentCount: 0 }
      }
    }))
    mailboxes.value = enriched
    // 计算总占用
    totalUsed.value  = enriched.reduce((a, m) => a + (m.size || 0), 0)
    totalItems.value = enriched.reduce((a, m) => a + (m.itemCount || 0), 0)
    // 默认选中第一个
    if (enriched.length > 0) {
      // The user may have selected another mailbox while the per-mailbox
      // storage requests were in flight. Preserve that latest choice.
      const livePreferredID = selectedMailbox.value?.id || preferredMailboxID
      const selected = enriched.find(m => m.id === livePreferredID) || enriched[0]
      await selectMailbox(selected)
    } else {
      selectedMailbox.value = null
      selectedMails.value = []
    }
  } catch (e) {
    console.error($t('cleanup.loadMailboxesFailed'), e)
  } finally {
    loading.value = false
  }
}

// ── 选中邮箱，加载该邮箱的邮件 ───────────────────────
async function selectMailbox(mb) {
  const generation = ++selectionGeneration
  selectedMailbox.value = mb
  page.value = 1
  mailsLoading.value = true
  try {
    const folderResponse = await folderAPI.list(mb.id)
    if (generation !== selectionGeneration) return
    const customFolders = Array.isArray(folderResponse.data) ? folderResponse.data : []
    const systemSpecs = [
      ['inbox', $t('cleanup.receivedShort'), $t('nav.inbox')],
      ['sent', $t('nav.sent'), $t('nav.sent')],
      ['drafts', $t('nav.drafts'), $t('nav.drafts')],
      ['junk', $t('nav.spam'), $t('nav.spam')],
      ['archived', $t('nav.archived'), $t('nav.archived')],
      ['snoozed', $t('nav.snoozed'), $t('nav.snoozed')],
      ['trash', $t('rules.folderTrash'), $t('nav.trash')]
    ]
    const [systemRows, customRows] = await Promise.all([
      Promise.all(systemSpecs.map(([folder]) => loadAllFolderMails(mb.id, folder))),
      Promise.all(customFolders.map(folder => loadAllFolderMails(mb.id, '', folder.id)))
    ])
    if (generation !== selectionGeneration) return
    const inboxRows = systemRows[0]
    const sentRows = systemRows[1]
    const normalizedSystem = systemRows.flatMap((rows, index) => {
      const [, type, folder] = systemSpecs[index]
      return rows.map(mail => normalizeCleanupMail(mail, type, folder, systemSpecs[index][0]))
    })
    const normalizedCustom = customRows.flatMap((rows, index) => {
      const folder = customFolders[index]
      return rows.map(mail => normalizeCleanupMail(mail, folder.name, folder.name))
    })
    const unique = new Map()
    for (const mail of [...normalizedSystem, ...normalizedCustom]) {
      if (!unique.has(mail.id)) unique.set(mail.id, mail)
    }
    selectedMails.value = [...unique.values()].sort((a, b) => new Date(b.date) - new Date(a.date))

    // 更新邮箱统计
    mb.inboxCount = inboxRows.length
    mb.sentCount  = sentRows.length
    stats.value.inboxCount = inboxRows.length
    stats.value.sentCount  = sentRows.length
    stats.value.inbox = inboxRows.reduce((sum, mail) => sum + Number(mail.size_bytes ?? mail.size ?? 0), 0)
    stats.value.sent  = sentRows.reduce((sum, mail) => sum + Number(mail.size_bytes ?? mail.size ?? 0), 0)
  } catch (e) {
    if (generation === selectionGeneration) console.error($t('cleanup.loadMailsFailed'), e)
  } finally {
    if (generation === selectionGeneration) mailsLoading.value = false
  }
}

async function loadAllFolderMails(mailboxID, folder, folderID = '') {
  const rows = []
  const perPage = 100
  let currentPage = 1
  let total = 0
  do {
    const params = { page: currentPage, per_page: perPage, grouped: false }
    if (folderID) params.folder_id = folderID
    else params.folder = folder
    const { data } = await mailAPI.list(mailboxID, params)
    const batch = Array.isArray(data?.mails) ? data.mails : []
    rows.push(...batch)
    total = Number(data?.total || 0)
    if (batch.length === 0) break
    currentPage++
  } while (rows.length < total)
  return rows
}

function normalizeCleanupMail(mail, type, folder, cleanupFolder = '') {
  const fromName = String(mail.fromName || '').trim()
  const fromAddress = String(mail.fromAddress || mail.from_addr || '').trim()
  return {
    ...mail,
    type,
    folder,
    cleanupFolder,
    deleting: false,
    from: fromName ? `${fromName} <${fromAddress}>` : fromAddress,
    size: Number(mail.size_bytes ?? mail.size ?? 0),
    date: mail.receivedAt || mail.sentAt || mail.createdAt
  }
}

// ── 全部粉碎：清空当前邮箱所有邮件 ───────────────────
const purging = ref(false)
function purgeAll() {
  const mb = selectedMailbox.value
  if (!mb) return
  ui.showConfirm(
    $t('cleanup.purgeAll'),
    $t('cleanup.purgeConfirm', { address: mb.address }),
    async () => {
      purging.value = true
      try {
        const { data } = await mailAPI.purgeMailbox(mb.id)
        if (ui.success) ui.success($t('cleanup.purged', { n: data.count ?? '' }))
        await loadMailboxes()
        window.dispatchEvent(new CustomEvent('mailboxes-updated'))
      } catch (e) {
        ui.error(e?.response?.data?.error || $t('cleanup.purgeAllFailed'))
      } finally {
        purging.value = false
      }
    },
  )
}

// ── 移至已删除 / 直接删除 ────────────────────────────
async function deleteMail(mail) {
  const sourceMailbox = selectedMailbox.value
  const sourceMailboxID = sourceMailbox?.id
  const sourceSelectionGeneration = selectionGeneration
  if (!sourceMailboxID) return
  mail.deleting = true
  try {
    // [Phase 3 Enhancement]: 所有来自 Cleanup 视图的清理均触发底层硬删除引擎！
    await mailAPI.hardDelete(mail.id)
    // 从列表移除
    if (selectionGeneration === sourceSelectionGeneration && selectedMailbox.value?.id === sourceMailboxID) {
      selectedMails.value = selectedMails.value.filter(m => m.id !== mail.id)
      page.value = Math.min(page.value, Math.max(1, totalPages.value))
    }
    // Attachments are metered separately from the message's raw size, so reload
    // the authoritative mailbox total after permanent deletion.
    const currentSourceMailbox = mailboxes.value.find(item => item.id === sourceMailboxID)
    if (currentSourceMailbox === sourceMailbox) {
      if (mail.cleanupFolder === 'inbox') currentSourceMailbox.inboxCount = Math.max(0, currentSourceMailbox.inboxCount - 1)
      if (mail.cleanupFolder === 'sent') currentSourceMailbox.sentCount = Math.max(0, currentSourceMailbox.sentCount - 1)
    }
    try {
      const { data } = await mailboxAPI.getStorage(sourceMailboxID)
      const refreshedSourceMailbox = mailboxes.value.find(item => item.id === sourceMailboxID)
      if (refreshedSourceMailbox) {
        refreshedSourceMailbox.size = Number(data?.used_bytes || 0)
        refreshedSourceMailbox.itemCount = Number(data?.mail_count || 0) + Number(data?.blocked_count || 0)
        refreshedSourceMailbox.blockedCount = Number(data?.blocked_count || 0)
        refreshedSourceMailbox.blockedSize = Number(data?.blocked_bytes || 0)
        totalUsed.value = mailboxes.value.reduce((sum, item) => sum + Number(item.size || 0), 0)
        totalItems.value = mailboxes.value.reduce((sum, item) => sum + Number(item.itemCount || 0), 0)
      }
    } catch (refreshError) {
      // The permanent delete already succeeded. A failed statistics refresh
      // must not tell the user to retry an irreversible operation.
      console.warn($t('cleanup.loadMailboxesFailed'), refreshError)
    }
    if (ui.success) ui.success($t('cleanup.purgedOne'))
  } catch (e) {
    console.error($t('common.actionFailed'), e)
    mail.deleting = false
    if (ui.error) ui.error($t('common.actionFailedRetry'))
  }
}

// ── 初始化 ────────────────────────────────────────────
onMounted(async () => {
  try {
    const res = await settingsAPI.getQuota()
    const storageMB = Number(res.data?.storage_mb ?? 0)
    storageQuota.value = Number.isFinite(storageMB) && storageMB > 0 ? storageMB * 1024 * 1024 : 0
  } catch {
    storageQuota.value = 0
  }
  await loadMailboxes()
})
</script>
