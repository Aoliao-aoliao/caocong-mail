<template>
  <div class="flex-1 flex flex-col h-full">
    <div class="border-b border-border px-4 md:px-6 py-4">
      <h1 class="text-xl font-semibold">{{ $t('nav.mailboxes') }}</h1>
    </div>

    <div class="flex-1 overflow-y-auto p-4 md:p-6">
      <div class="max-w-5xl mx-auto space-y-6">
        <section class="bg-card border border-border rounded-lg p-4 md:p-6">
          <h2 class="text-lg font-semibold mb-4">{{ $t('mailboxes.createNew') }}</h2>
          <div class="grid gap-4 md:grid-cols-[minmax(0,1fr)_220px_auto]">
            <input
              v-model.trim="newPrefix"
              type="text"
              maxlength="64"
              :placeholder="$t('mailboxes.prefixPlaceholder')"
              @input="checkAddress"
              class="w-full px-3 py-2 border border-input rounded-md bg-background focus:outline-none focus:ring-2 focus:ring-ring"
            />
            <select
              v-model="newDomainId"
              @change="checkAddress"
              class="w-full px-3 py-2 border border-input rounded-md bg-background focus:outline-none focus:ring-2 focus:ring-ring"
            >
              <option v-for="domain in availableDomains" :key="domain.id" :value="domain.id">
                {{ normalizeDomain(domain.domain) }}{{ domain.min_level > 0 ? ` · Lv${domain.min_level}+` : '' }}
              </option>
            </select>
            <button
              @click="createMailbox"
              :disabled="creating || !newPrefix || !newDomainId || checkState === 'taken'"
              class="px-4 py-2 bg-primary text-primary-foreground rounded-md hover:opacity-90 disabled:opacity-50"
            >
              {{ creating ? $t('common.creating') : $t('common.create') }}
            </button>
          </div>
          <p v-if="checkState === 'checking'" class="text-sm text-muted-foreground mt-2">{{ $t('mailboxes.checkingEllipsis') }}</p>
          <p v-else-if="checkState === 'available'" class="text-sm text-green-600 dark:text-green-400 mt-2">{{ $t('mailboxes.addressAvailable') }}</p>
          <p v-else-if="checkMsg" class="text-sm text-destructive mt-2">{{ checkMsg }}</p>
          <p v-else class="text-sm text-muted-foreground mt-2">
            {{ $t('mailboxes.prefixHint') }}
          </p>
        </section>

        <section class="bg-card border border-border rounded-lg overflow-hidden">
          <div class="px-4 md:px-6 py-4 border-b border-border flex flex-wrap items-center justify-between gap-3">
            <div class="flex items-baseline gap-2">
              <h2 class="text-lg font-semibold">{{ $t('mailboxes.mine') }}</h2>
              <span class="text-sm text-muted-foreground">{{ $t('mailboxes.count', { n: mailboxes.length }) }}</span>
            </div>
            <div v-if="mailboxes.length > 1" class="flex flex-wrap items-center gap-2">
              <span class="text-xs text-muted-foreground">
                {{ orderSaving ? $t('mailboxes.orderSaving') : $t('mailboxes.orderHint') }}
              </span>
              <button
                @click="sortMailboxes('address')"
                :disabled="orderSaving"
                class="px-2.5 py-1 text-xs border border-border rounded-md hover:bg-accent disabled:opacity-50"
              >
                {{ $t('mailboxes.sortByAddress') }}
              </button>
              <button
                @click="sortMailboxes('created')"
                :disabled="orderSaving"
                class="px-2.5 py-1 text-xs border border-border rounded-md hover:bg-accent disabled:opacity-50"
              >
                {{ $t('mailboxes.sortByCreated') }}
              </button>
            </div>
          </div>

          <div v-if="loading" class="p-8 text-center text-sm text-muted-foreground">{{ $t('common.loadingEllipsis') }}</div>
          <div v-else-if="mailboxes.length === 0" class="p-8 text-center text-sm text-muted-foreground">{{ $t('mailboxes.none') }}</div>

          <div v-else class="divide-y divide-border">
            <div
              v-for="(mailbox, index) in mailboxes"
              :key="mailbox.id"
              class="px-4 md:px-6 py-4 flex flex-col lg:flex-row lg:items-center justify-between gap-4 transition-colors"
              :class="[
                dragIndex === index ? 'opacity-60' : '',
                dragOverIndex === index && dragIndex !== index ? 'bg-accent/40' : ''
              ]"
              @dragover.prevent="onDragOver(index)"
              @drop.prevent="onDrop(index)"
              @dragend="resetDrag"
            >
              <div class="flex items-start gap-3 min-w-0 flex-1">
                <div v-if="mailboxes.length > 1" class="flex lg:flex-col items-center gap-1 shrink-0 pt-0.5">
                  <button
                    type="button"
                    :title="$t('mailboxes.moveUp')"
                    :disabled="index === 0 || orderSaving"
                    @click="moveMailbox(index, -1)"
                    class="p-1 rounded text-muted-foreground hover:text-foreground hover:bg-accent disabled:opacity-30 disabled:hover:bg-transparent"
                  >
                    <svg class="w-3.5 h-3.5" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><polyline points="18 15 12 9 6 15" /></svg>
                  </button>
                  <span
                    draggable="true"
                    :title="$t('mailboxes.dragToReorder')"
                    @dragstart="onDragStart(index, $event)"
                    class="p-1 text-muted-foreground cursor-grab active:cursor-grabbing select-none"
                  >
                    <svg class="w-3.5 h-3.5" viewBox="0 0 24 24" fill="currentColor"><circle cx="9" cy="6" r="1.6" /><circle cx="15" cy="6" r="1.6" /><circle cx="9" cy="12" r="1.6" /><circle cx="15" cy="12" r="1.6" /><circle cx="9" cy="18" r="1.6" /><circle cx="15" cy="18" r="1.6" /></svg>
                  </span>
                  <button
                    type="button"
                    :title="$t('mailboxes.moveDown')"
                    :disabled="index === mailboxes.length - 1 || orderSaving"
                    @click="moveMailbox(index, 1)"
                    class="p-1 rounded text-muted-foreground hover:text-foreground hover:bg-accent disabled:opacity-30 disabled:hover:bg-transparent"
                  >
                    <svg class="w-3.5 h-3.5" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><polyline points="6 9 12 15 18 9" /></svg>
                  </button>
                </div>

                <div class="min-w-0">
                  <div class="flex items-center gap-2 flex-wrap">
                    <div class="font-medium break-all">{{ mailbox.address }}</div>
                    <span
                      v-if="mailbox.display_name"
                      class="text-xs px-2 py-0.5 rounded-full bg-accent text-accent-foreground"
                    >
                      {{ mailbox.display_name }}
                    </span>
                    <span
                      v-if="mailbox.forward_to"
                      class="text-xs px-2 py-0.5 rounded-full bg-violet-100 text-violet-700 dark:bg-violet-900/30 dark:text-violet-300"
                    >
                      {{ $t('mailboxes.forwardingOn') }}
                    </span>
                    <span
                      v-if="mailbox.is_archived"
                      class="text-xs px-2 py-0.5 rounded-full bg-yellow-100 text-yellow-700 dark:bg-yellow-900/30 dark:text-yellow-300"
                    >
                      {{ $t('nav.archived') }}
                    </span>
                    <span
                      v-if="mailbox.receiveEnabled === false"
                      class="text-xs px-2 py-0.5 rounded-full bg-orange-100 text-orange-700 dark:bg-orange-900/30 dark:text-orange-300"
                    >
                      {{ $t('mailboxes.receivePaused') }}
                    </span>
                  </div>
                  <div class="text-sm text-muted-foreground mt-2">
                    {{ $t('mailboxes.createdOn', { date: formatDate(mailbox.created_at || mailbox.createdAt) }) }}
                  </div>
                  <div class="text-sm text-muted-foreground mt-1">
                    {{ $t('mailboxes.usage', { used: formatStorage(mailbox.used_bytes), quota: mailbox.quota_mb || 0, count: mailbox.mail_count || 0 }) }}
                  </div>
                </div>
              </div>

              <div class="flex flex-wrap items-center gap-2">
                <button @click="openAliasModal(mailbox)" class="px-3 py-1.5 text-sm border border-border rounded-md hover:bg-accent">
                  {{ $t('mailboxes.note') }}
                </button>
                <button @click="openForwardModal(mailbox)" class="px-3 py-1.5 text-sm border border-border rounded-md hover:bg-accent">
                  {{ $t('mailboxes.forwarding') }}
                </button>
                <button @click="openAutoReplyModal(mailbox)" class="px-3 py-1.5 text-sm border border-border rounded-md hover:bg-accent">
                  {{ $t('mailboxes.autoReply') }}
                </button>
                <button @click="toggleReceive(mailbox)" class="px-3 py-1.5 text-sm border border-border rounded-md hover:bg-accent">
                  {{ mailbox.receiveEnabled === false ? $t('mailboxes.resumeReceiving') : $t('mailboxes.pauseReceiving') }}
                </button>
                <button @click="releaseMailbox(mailbox)" class="px-3 py-1.5 text-sm border border-destructive text-destructive rounded-md hover:bg-destructive/10">
                  {{ $t('mailboxes.release') }}
                </button>
              </div>
            </div>
          </div>
        </section>

        <section class="grid gap-6 lg:grid-cols-2">
          <div class="bg-card border border-border rounded-lg p-4 md:p-6">
            <h2 class="text-lg font-semibold mb-3">{{ $t('mailboxes.accountForwarding') }}</h2>
            <p class="text-sm text-muted-foreground leading-6">
              {{ $t('mailboxes.accountForwardingHint') }}
            </p>
          </div>

          <div class="bg-card border border-border rounded-lg p-4 md:p-6">
            <h2 class="text-lg font-semibold mb-3">{{ $t('mailboxes.verifyAndLogs') }}</h2>
            <p class="text-sm text-muted-foreground leading-6">
              {{ $t('mailboxes.verifyAndLogsHint') }}
            </p>
          </div>
        </section>
      </div>
    </div>

    <div v-if="aliasModal.open" class="fixed inset-0 z-50 bg-black/50 p-4 flex items-center justify-center" @click.self="closeAliasModal">
      <div class="w-full max-w-md bg-card border border-border rounded-lg shadow-lg">
        <div class="px-6 py-4 border-b border-border flex items-center justify-between">
          <h3 class="font-semibold">{{ $t('mailboxes.editNote') }}</h3>
          <button @click="closeAliasModal" class="text-sm text-muted-foreground hover:text-foreground">{{ $t('common.close') }}</button>
        </div>
        <div class="px-6 py-4 space-y-4">
          <div>
            <label class="block text-sm font-medium mb-2">{{ $t('common.mailboxAddress') }}</label>
            <div class="px-3 py-2 border border-input rounded-md bg-muted text-muted-foreground">{{ aliasModal.mailbox?.address }}</div>
          </div>
          <div>
            <label class="block text-sm font-medium mb-2">{{ $t('mailboxes.noteName') }}</label>
            <input
              v-model.trim="aliasModal.displayName"
              type="text"
              maxlength="80"
              :placeholder="$t('mailboxes.notePlaceholder')"
              class="w-full px-3 py-2 border border-input rounded-md bg-background focus:outline-none focus:ring-2 focus:ring-ring"
            />
          </div>
        </div>
        <div class="px-6 py-4 border-t border-border flex justify-end gap-3">
          <button @click="closeAliasModal" class="px-4 py-2 border border-border rounded-md hover:bg-accent">{{ $t('common.cancel') }}</button>
          <button @click="saveAlias" class="px-4 py-2 bg-primary text-primary-foreground rounded-md hover:opacity-90">{{ $t('common.save') }}</button>
        </div>
      </div>
    </div>

    <div v-if="forwardModal.open" class="fixed inset-0 z-50 bg-black/50 p-4 flex items-center justify-center" @click.self="closeForwardModal">
      <div class="w-full max-w-md bg-card border border-border rounded-lg shadow-lg">
        <div class="px-6 py-4 border-b border-border flex items-center justify-between">
          <h3 class="font-semibold">{{ $t('mailboxes.forwardingSettings') }}</h3>
          <button @click="closeForwardModal" class="text-sm text-muted-foreground hover:text-foreground">{{ $t('common.close') }}</button>
        </div>
        <div class="px-6 py-4 space-y-4">
          <div>
            <label class="block text-sm font-medium mb-2">{{ $t('common.mailboxAddress') }}</label>
            <div class="px-3 py-2 border border-input rounded-md bg-muted text-muted-foreground">{{ forwardModal.mailbox?.address }}</div>
          </div>
          <div>
            <label class="block text-sm font-medium mb-2">{{ $t('mailboxes.forwardTo') }}</label>
            <input
              v-model.trim="forwardModal.forwardTo"
              type="email"
              :placeholder="$t('mailboxes.forwardPlaceholder')"
              class="w-full px-3 py-2 border border-input rounded-md bg-background focus:outline-none focus:ring-2 focus:ring-ring"
            />
          </div>
          <p class="text-xs text-muted-foreground">{{ $t('mailboxes.forwardHint') }}</p>
        </div>
        <div class="px-6 py-4 border-t border-border flex justify-end gap-3">
          <button @click="closeForwardModal" class="px-4 py-2 border border-border rounded-md hover:bg-accent">{{ $t('common.cancel') }}</button>
          <button @click="saveForward" class="px-4 py-2 bg-primary text-primary-foreground rounded-md hover:opacity-90">{{ $t('common.save') }}</button>
        </div>
      </div>
    </div>

    <div v-if="autoReplyModal.open" class="fixed inset-0 z-50 bg-black/50 p-4 flex items-center justify-center" @click.self="closeAutoReplyModal">
      <div class="w-full max-w-lg bg-card border border-border rounded-lg shadow-lg">
        <div class="px-6 py-4 border-b border-border flex items-center justify-between">
          <h3 class="font-semibold">{{ $t('mailboxes.autoReplySettings') }}</h3>
          <button @click="closeAutoReplyModal" class="text-sm text-muted-foreground hover:text-foreground">{{ $t('common.close') }}</button>
        </div>
        <div v-if="autoReplyModal.loading" class="px-6 py-10 text-center text-sm text-muted-foreground">{{ $t('common.loadingEllipsis') }}</div>
        <div v-else class="px-6 py-4 space-y-4">
          <label class="flex items-center justify-between gap-3 p-3 rounded-lg border border-border bg-accent/30">
            <span class="text-sm font-medium">{{ $t('mailboxes.autoReplyEnable') }}</span>
            <input v-model="autoReplyModal.data.is_enabled" type="checkbox" class="w-4 h-4 rounded border-input" />
          </label>

          <div>
            <label class="block text-sm font-medium mb-2">{{ $t('mailboxes.autoReplySubject') }}</label>
            <input
              v-model.trim="autoReplyModal.data.subject"
              :disabled="!autoReplyModal.data.is_enabled"
              type="text"
              :placeholder="$t('mailboxes.autoReplySubjectPlaceholder')"
              class="w-full px-3 py-2 border border-input rounded-md bg-background focus:outline-none focus:ring-2 focus:ring-ring disabled:opacity-50"
            />
          </div>

          <div>
            <label class="block text-sm font-medium mb-2">{{ $t('mailboxes.autoReplyBody') }}</label>
            <textarea
              v-model="autoReplyModal.data.content"
              :disabled="!autoReplyModal.data.is_enabled"
              rows="6"
              :placeholder="$t('mailboxes.autoReplyBodyPlaceholder')"
              class="w-full px-3 py-2 border border-input rounded-md bg-background focus:outline-none focus:ring-2 focus:ring-ring disabled:opacity-50 resize-y"
            ></textarea>
          </div>

          <label class="flex items-center gap-3 text-sm">
            <input v-model="autoReplyModal.data.reply_once" :disabled="!autoReplyModal.data.is_enabled" type="checkbox" class="w-4 h-4 rounded border-input" />
            <span :class="{ 'opacity-50': !autoReplyModal.data.is_enabled }">{{ $t('mailboxes.autoReplyOncePerSender') }}</span>
          </label>
        </div>
        <div class="px-6 py-4 border-t border-border flex justify-end gap-3">
          <button @click="closeAutoReplyModal" class="px-4 py-2 border border-border rounded-md hover:bg-accent">{{ $t('common.cancel') }}</button>
          <button @click="saveAutoReply" class="px-4 py-2 bg-primary text-primary-foreground rounded-md hover:opacity-90">{{ $t('common.save') }}</button>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup>
import { translate as $t } from '@/i18n'
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { domainAPI, mailboxAPI } from '@/api'
import { useUIStore } from '@/stores/ui'
import { useUserStore } from '@/stores/user'

const ui = useUIStore()
const userStore = useUserStore()
const router = useRouter()

const loading = ref(true)
const creating = ref(false)
const mailboxes = ref([])
const domains = ref([])

const orderSaving = ref(false)
const dragIndex = ref(-1)
const dragOverIndex = ref(-1)

const newPrefix = ref('')
const newDomainId = ref('')
const checkState = ref('')
const checkMsg = ref('')
let checkTimer = null

const reservedMailboxPrefixes = new Set([
  'abuse', 'admin', 'administrator', 'billing', 'contact', 'dmarc',
  'dmarc-report', 'dmarc-reports', 'help', 'hostmaster', 'mail',
  'mailer-daemon', 'no-reply', 'noreply', 'official', 'postmaster',
  'root', 'security', 'service', 'support', 'sysadmin', 'system',
  'webmaster', 'www'
])
const isAdmin = computed(() => !!userStore.user?.isAdmin)
const userLevel = computed(() => Number(userStore.user?.level ?? 0))

const availableDomains = computed(() => {
  if (isAdmin.value) return domains.value
  return domains.value.filter(
    (d) => d.allow_registration !== false && (d.min_level || 0) <= userLevel.value
  )
})

const aliasModal = ref({ open: false, mailbox: null, displayName: '' })
const forwardModal = ref({ open: false, mailbox: null, forwardTo: '' })
const autoReplyModal = ref({
  open: false,
  loading: false,
  mailbox: null,
  data: {
    is_enabled: false,
    subject: '',
    content: '',
    reply_once: true
  }
})

function normalizeDomain(domain) {
  return String(domain || '').startsWith('@') ? domain : `@${domain}`
}

function formatDate(value) {
  if (!value) return '-'
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return '-'
  return `${date.getFullYear()}/${date.getMonth() + 1}/${date.getDate()} ${String(date.getHours()).padStart(2, '0')}:${String(date.getMinutes()).padStart(2, '0')}`
}

function formatStorage(bytes) {
  const value = Number(bytes || 0)
  if (!value) return '0 KB'
  if (value >= 1024 * 1024) return `${(value / (1024 * 1024)).toFixed(1)} MB`
  return `${Math.max(1, Math.round(value / 1024))} KB`
}

function checkAddress() {
  checkState.value = ''
  checkMsg.value = ''
  clearTimeout(checkTimer)
  if (!newPrefix.value || !newDomainId.value) return
  const prefix = String(newPrefix.value || '').trim().toLowerCase()
  if (!isAdmin.value && reservedMailboxPrefixes.has(prefix)) {
    checkState.value = 'taken'
    checkMsg.value = $t('onboarding.reservedPrefix')
    return
  }

  checkTimer = setTimeout(async () => {
    const domain = availableDomains.value.find((item) => String(item.id) === String(newDomainId.value))
    if (!domain) return
    const address = `${newPrefix.value}@${String(domain.domain).replace(/^@/, '')}`.toLowerCase()
    checkState.value = 'checking'
    checkMsg.value = ''
    try {
      // Global availability check (covers addresses owned by other users too).
      const { data } = await mailboxAPI.check(address)
      const current = `${newPrefix.value}@${String(domain.domain).replace(/^@/, '')}`.toLowerCase()
      if (address !== current) return // input changed while awaiting
      if (data.available) {
        checkState.value = 'available'
      } else {
        checkState.value = 'taken'
        checkMsg.value = data.reserved ? $t('onboarding.reservedPrefix') : $t('mailboxes.addressTaken')
      }
    } catch {
      checkState.value = ''
    }
  }, 250)
}

async function loadMailboxes() {
  loading.value = true
  try {
    const { data } = await mailboxAPI.list()
    mailboxes.value = Array.isArray(data) ? data : []
  } catch (error) {
    mailboxes.value = []
    ui.error(error?.response?.data?.error || $t('mailboxes.listFailed'))
  } finally {
    loading.value = false
  }
}

async function applyOrder(next) {
  const previous = mailboxes.value
  mailboxes.value = next
  orderSaving.value = true
  try {
    await mailboxAPI.reorder(next.map((item) => item.id))
    window.dispatchEvent(new CustomEvent('mailboxes-updated'))
  } catch (error) {
    mailboxes.value = previous
    ui.error(error?.response?.data?.error || $t('mailboxes.orderFailed'))
  } finally {
    orderSaving.value = false
  }
}

function moveMailbox(index, delta) {
  const target = index + delta
  if (orderSaving.value || target < 0 || target >= mailboxes.value.length) return
  const next = [...mailboxes.value]
  const [moved] = next.splice(index, 1)
  next.splice(target, 0, moved)
  applyOrder(next)
}

function sortMailboxes(mode) {
  if (orderSaving.value) return
  const next = [...mailboxes.value].sort((a, b) => {
    if (mode === 'address') return String(a.address || '').localeCompare(String(b.address || ''))
    return new Date(a.created_at || a.createdAt || 0) - new Date(b.created_at || b.createdAt || 0)
  })
  applyOrder(next)
}

function resetDrag() {
  dragIndex.value = -1
  dragOverIndex.value = -1
}

function onDragStart(index, event) {
  dragIndex.value = index
  if (event.dataTransfer) {
    event.dataTransfer.effectAllowed = 'move'
    // Firefox only starts a drag once some data is attached.
    event.dataTransfer.setData('text/plain', String(index))
  }
}

function onDragOver(index) {
  if (dragIndex.value < 0) return
  dragOverIndex.value = index
}

function onDrop(index) {
  const from = dragIndex.value
  resetDrag()
  if (from < 0 || from === index) return
  const next = [...mailboxes.value]
  const [moved] = next.splice(from, 1)
  next.splice(index, 0, moved)
  applyOrder(next)
}

async function createMailbox() {
  if (!newPrefix.value || !newDomainId.value || creating.value) return
  if (!isAdmin.value && reservedMailboxPrefixes.has(String(newPrefix.value || '').trim().toLowerCase())) {
    checkState.value = 'taken'
    checkMsg.value = $t('onboarding.reservedPrefix')
    return
  }
  creating.value = true
  try {
    await mailboxAPI.create({ local_part: newPrefix.value, domain_id: newDomainId.value })
    newPrefix.value = ''
    checkState.value = ''
    checkMsg.value = ''
    ui.success($t('mailboxes.created'))
    await loadMailboxes()
    window.dispatchEvent(new CustomEvent('mailboxes-updated'))
  } catch (error) {
    ui.error(error?.response?.data?.error || $t('mailboxes.createFailed'))
  } finally {
    creating.value = false
  }
}

function openAliasModal(mailbox) {
  aliasModal.value = { open: true, mailbox, displayName: mailbox.display_name || '' }
}

function closeAliasModal() {
  aliasModal.value = { open: false, mailbox: null, displayName: '' }
}

async function saveAlias() {
  const mailbox = aliasModal.value.mailbox
  if (!mailbox) return
  try {
    await mailboxAPI.update(mailbox.id, {
      display_name: aliasModal.value.displayName,
      forward_to: mailbox.forward_to || ''
    })
    mailbox.display_name = aliasModal.value.displayName
    closeAliasModal()
    ui.success($t('mailboxes.noteSaved'))
  } catch (error) {
    ui.error(error?.response?.data?.error || $t('mailboxes.noteFailed'))
  }
}

function openForwardModal(mailbox) {
  forwardModal.value = { open: true, mailbox, forwardTo: mailbox.forward_to || '' }
}

function closeForwardModal() {
  forwardModal.value = { open: false, mailbox: null, forwardTo: '' }
}

async function saveForward() {
  const mailbox = forwardModal.value.mailbox
  if (!mailbox) return
  try {
    await mailboxAPI.update(mailbox.id, {
      display_name: mailbox.display_name || '',
      forward_to: forwardModal.value.forwardTo
    })
    mailbox.forward_to = forwardModal.value.forwardTo
    closeForwardModal()
    ui.success($t('mailboxes.forwardSaved'))
  } catch (error) {
    ui.error(error?.response?.data?.error || $t('mailboxes.forwardFailed'))
  }
}

async function openAutoReplyModal(mailbox) {
  autoReplyModal.value = {
    open: true,
    loading: true,
    mailbox,
    data: { is_enabled: false, subject: '', content: '', reply_once: true }
  }
  try {
    const response = await mailboxAPI.getAutoReply(mailbox.id)
    autoReplyModal.value.data = {
      is_enabled: Boolean(response.data?.is_enabled),
      subject: response.data?.subject || '',
      content: response.data?.content || '',
      reply_once: response.data?.reply_once !== false
    }
  } catch (error) {
    ui.error(error?.response?.data?.error || $t('mailboxes.autoReplyLoadFailed'))
  } finally {
    autoReplyModal.value.loading = false
  }
}

function closeAutoReplyModal() {
  autoReplyModal.value = {
    open: false,
    loading: false,
    mailbox: null,
    data: { is_enabled: false, subject: '', content: '', reply_once: true }
  }
}

async function saveAutoReply() {
  const mailbox = autoReplyModal.value.mailbox
  if (!mailbox) return
  try {
    await mailboxAPI.updateAutoReply(mailbox.id, autoReplyModal.value.data)
    closeAutoReplyModal()
    ui.success($t('mailboxes.autoReplySaved'))
  } catch (error) {
    ui.error(error?.response?.data?.error || $t('mailboxes.autoReplyFailed'))
  }
}

async function toggleReceive(mailbox) {
  const next = mailbox.receiveEnabled === false
  try {
    await mailboxAPI.update(mailbox.id, {
      display_name: mailbox.display_name || '',
      forward_to: mailbox.forward_to || '',
      protocolEnabled: mailbox.protocolEnabled ?? true,
      receiveEnabled: next
    })
    mailbox.receiveEnabled = next
    ui.success(next ? $t('mailboxes.receiveResumed') : $t('mailboxes.receivePaused'))
  } catch (error) {
    ui.error(error?.response?.data?.error || $t('mailboxes.receiveToggleFailed'))
  }
}

function releaseMailbox(mailbox) {
  ui.showConfirm(
    $t('mailboxes.releaseTitle'),
    $t('mailboxes.releaseConfirm', { address: mailbox.address }),
    async () => {
      try {
        await mailboxAPI.delete(mailbox.id)
        mailboxes.value = mailboxes.value.filter((item) => item.id !== mailbox.id)
        ui.success($t('mailboxes.released'))
        if (mailboxes.value.length === 0) {
          router.replace('/onboarding')
        }
      } catch (error) {
        ui.error(error?.response?.data?.error || $t('mailboxes.releaseFailed'))
      }
    },
    { confirmText: $t('mailboxes.releaseConfirmBtn') }
  )
}

onBeforeUnmount(() => {
  clearTimeout(checkTimer)
})

onMounted(async () => {
  try {
    const response = await domainAPI.list()
    domains.value = Array.isArray(response.data) ? response.data : []
    if (availableDomains.value.length > 0) {
      const defaultDomain = availableDomains.value.find((domain) => domain.is_default)
      newDomainId.value = (defaultDomain || availableDomains.value[0]).id
    }
  } catch {
    domains.value = []
  }
  await loadMailboxes()
})
</script>
