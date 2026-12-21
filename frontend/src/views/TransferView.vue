<template>
  <div class="flex-1 flex flex-col h-full">
    <div class="border-b border-border px-6 py-4">
      <div class="flex items-center justify-between">
        <h1 class="text-xl font-semibold">{{ $t('nav.transfers') }}</h1>
      </div>
    </div>

    <div class="flex-1 overflow-y-auto p-6">
      <div class="max-w-4xl mx-auto space-y-6">
        <div v-if="pendingRequests.length > 0" class="bg-card border border-border rounded-lg">
          <div class="p-4 border-b border-border flex items-center gap-2">
            <span class="w-2 h-2 bg-orange-500 rounded-full animate-pulse"></span>
            <h2 class="text-lg font-semibold">{{ $t('transfer.pendingRequests') }}</h2>
          </div>
          <div class="divide-y divide-border">
            <div v-for="req in pendingRequests" :key="req.id" class="p-4 flex flex-col gap-3">
              <div class="flex flex-wrap items-start justify-between gap-4">
                <div class="space-y-1">
                  <div class="font-medium">{{ req.mailboxAddress }}</div>
                  <div class="text-sm text-muted-foreground">
                    {{ $t('transfer.requestFromPrefix') }}<span class="font-medium text-foreground">{{ req.fromUsername }}</span>{{ $t('transfer.requestFromSuffix') }}
                  </div>
                  <div class="text-sm text-muted-foreground">
                    {{ $t('transfer.typeLabel', { type: req.transferType === 'with_mails' ? $t('transfer.keepMail') : $t('transfer.dropMail') }) }}
                  </div>
                  <div v-if="req.reason" class="text-sm text-muted-foreground">{{ $t('transfer.noteLabel', { note: req.reason }) }}</div>
                  <div class="text-xs text-muted-foreground">{{ formatDate(req.createdAt) }}</div>
                </div>
                <div class="flex items-center gap-2">
                  <button
                    @click="acceptRequest(req)"
                    class="px-4 py-2 bg-primary text-primary-foreground rounded-md hover:opacity-90"
                  >
                    {{ $t('transfer.accept') }}
                  </button>
                  <button
                    @click="openRejectModal(req)"
                    class="px-4 py-2 border border-border rounded-md hover:bg-accent"
                  >
                    {{ $t('transfer.decline') }}
                  </button>
                </div>
              </div>
            </div>
          </div>
        </div>

        <div class="bg-card border border-border rounded-lg p-6">
          <h2 class="text-lg font-semibold mb-4">{{ $t('transfer.start') }}</h2>
          <div class="grid grid-cols-1 gap-4">
            <div>
              <label class="block text-sm font-medium mb-2">{{ $t('transfer.selectMailbox') }}</label>
              <select
                v-model="form.mailboxId"
                class="w-full px-3 py-2 border border-input rounded-md bg-background focus:outline-none focus:ring-2 focus:ring-ring"
              >
                <option value="">{{ $t('sharing.pickMailbox') }}</option>
                <option v-for="mb in mailboxes" :key="mb.id" :value="mb.id">{{ mb.address }}</option>
              </select>
            </div>

            <div>
              <label class="block text-sm font-medium mb-2">{{ $t('transfer.selectRecipient') }}</label>
              <UserSearchInput
                v-model="selectedRecipient"
                :multiple="false"
                :placeholder="$t('transfer.searchUserPlaceholder')"
              />
            </div>

            <div>
              <label class="block text-sm font-medium mb-2">{{ $t('transfer.type') }}</label>
              <div class="space-y-2">
                <label class="flex items-center gap-2">
                  <input type="radio" v-model="form.transferType" value="with_mails" />
                  <span>{{ $t('transfer.keepMailOption') }}</span>
                </label>
                <label class="flex items-center gap-2">
                  <input type="radio" v-model="form.transferType" value="without_mails" />
                  <span>{{ $t('transfer.dropMailOption') }}</span>
                </label>
              </div>
            </div>

            <div>
              <label class="block text-sm font-medium mb-2">{{ $t('transfer.noteOptional') }}</label>
              <textarea
                v-model="form.reason"
                rows="2"
                :placeholder="$t('transfer.notePlaceholder')"
                class="w-full px-3 py-2 border border-input rounded-md bg-background focus:outline-none focus:ring-2 focus:ring-ring"
              ></textarea>
            </div>

            <div v-if="transferCost > 0" class="text-sm rounded-md border border-border bg-accent/40 px-3 py-2">
              <span v-if="isAdmin">{{ $t('transfer.adminFree') }}</span>
              <template v-else>
                {{ $t('transfer.costPrefix') }}<span class="font-medium text-foreground">{{ transferCost }}</span>{{ $t('transfer.costMiddle') }}
                <span class="font-medium text-foreground">{{ walletBalance }}</span>{{ $t('transfer.costSuffix') }}
              </template>
            </div>

            <button
              @click="submitTransfer"
              :disabled="!canSubmit || submitting"
              class="w-full py-2 bg-primary text-primary-foreground rounded-md hover:opacity-90 disabled:opacity-50 disabled:cursor-not-allowed"
            >
              {{ submitting ? $t('common.submitting') : $t('transfer.submitRequest') }}
            </button>
          </div>
        </div>

        <div class="bg-card border border-border rounded-lg">
          <div class="p-4 border-b border-border">
            <h2 class="text-lg font-semibold">{{ $t('transfer.history') }}</h2>
          </div>

          <div v-if="loadingRecords" class="p-8 text-center text-muted-foreground">{{ $t('common.loading') }}</div>
          <div v-else-if="records.length === 0" class="p-8 text-center text-muted-foreground">{{ $t('transfer.empty') }}</div>
          <div v-else class="divide-y divide-border">
            <div
              v-for="rec in records"
              :key="rec.id"
              class="p-4 flex flex-wrap items-start justify-between gap-4 hover:bg-accent/50"
            >
              <div class="space-y-1">
                <div class="font-medium">{{ rec.mailboxAddress }}</div>
                <div class="text-sm text-muted-foreground">
                  <span v-if="rec.fromUserId === currentUserId">
                    {{ $t('transfer.toPrefix') }}<span class="font-medium text-foreground">{{ rec.toUsername }}</span>
                  </span>
                  <span v-else>
                    {{ $t('transfer.fromPrefix') }}<span class="font-medium text-foreground">{{ rec.fromUsername }}</span>
                  </span>
                </div>
                <div class="text-sm text-muted-foreground">
                  {{ rec.transferType === 'with_mails' ? $t('transfer.keepMail') : $t('transfer.dropMail') }}
                  <span v-if="rec.chargedPoints > 0"> · {{ $t('transfer.charged', { points: rec.chargedPoints }) }}</span>
                </div>
                <div v-if="rec.reason" class="text-sm text-muted-foreground">{{ $t('transfer.noteLabel', { note: rec.reason }) }}</div>
                <div class="text-xs text-muted-foreground">{{ formatDate(rec.createdAt) }}</div>
              </div>
              <div class="text-right space-y-2">
                <span :class="[statusBadge(rec.status), 'inline-flex items-center px-2.5 py-1 rounded-full text-xs font-medium']">
                  {{ statusLabel(rec.status) }}
                </span>
                <div class="flex items-center justify-end gap-2">
                  <button
                    v-if="['pending', 'accepted'].includes(rec.status) && rec.canCancel && rec.fromUserId === currentUserId"
                    @click="openCancelModal(rec)"
                    class="btn btn-soft-danger btn-sm"
                  >
                    {{ $t('transfer.withdraw') }}
                  </button>
                </div>
              </div>
            </div>

            <div v-if="total > pageSize" class="p-4 flex items-center justify-center gap-2">
              <button @click="page--" :disabled="page <= 1" class="btn btn-outline btn-sm">{{ $t('common.prevPage') }}</button>
              <span class="px-3 py-1 text-sm text-muted-foreground">{{ page }} / {{ Math.ceil(total / pageSize) }}</span>
              <button @click="page++" :disabled="page >= Math.ceil(total / pageSize)" class="btn btn-outline btn-sm">{{ $t('common.nextPage') }}</button>
            </div>
          </div>
        </div>
      </div>
    </div>

    <div v-if="modal.open" class="fixed inset-0 bg-black/50 flex items-center justify-center z-50">
      <div class="bg-card border border-border rounded-lg p-6 w-full max-w-96 mx-4 shadow-lg">
        <h3 class="text-lg font-semibold mb-4">{{ modal.title }}</h3>
        <textarea
          v-model="modal.reason"
          rows="3"
          :placeholder="modal.placeholder"
          class="w-full px-3 py-2 border border-input rounded-md bg-background focus:outline-none focus:ring-2 focus:ring-ring mb-4"
        ></textarea>
        <div class="flex justify-end gap-2">
          <button @click="modal.open = false" class="btn btn-outline btn-md">{{ $t('common.cancel') }}</button>
          <button @click="confirmModal" :disabled="submitting" class="btn btn-destructive btn-md">
            <span v-if="submitting" class="flex items-center gap-2">
              <svg class="animate-spin h-4 w-4" fill="none" viewBox="0 0 24 24">
                <circle class="opacity-25" cx="12" cy="12" r="10" stroke="currentColor" stroke-width="4"></circle>
                <path class="opacity-75" fill="currentColor" d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4zm2 5.291A7.962 7.962 0 014 12H0c0 3.042 1.135 5.824 3 7.938l3-2.647z"></path>
              </svg>
              {{ $t('ticket.closing') }}
            </span>
            <span v-else>{{ $t('common.confirm') }}</span>
          </button>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup>
import { translate as $t, dateLocale } from '@/i18n'
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import UserSearchInput from '@/components/UserSearchInput.vue'
import { mailboxAPI, transferAPI, walletAPI } from '@/api'
import { useUIStore } from '@/stores/ui'
import { useUserStore } from '@/stores/user'

const ui = useUIStore()
const userStore = useUserStore()
const currentUserId = computed(() => userStore.user?.id)
const isAdmin = computed(() => Boolean(userStore.user?.is_admin))
const transferCost = ref(0)
const walletBalance = ref(0)

const mailboxes = ref([])
const pendingRequests = ref([])
const records = ref([])
const loadingRecords = ref(false)
const submitting = ref(false)
const page = ref(1)
const pageSize = ref(20)
const total = ref(0)
const selectedRecipient = ref(null)

const form = ref({
  mailboxId: '',
  transferType: 'with_mails',
  reason: ''
})

const modal = ref({ open: false, title: '', placeholder: '', reason: '', action: '', target: null })

let pollTimer = null
const POLL_INTERVAL = 30000

const canSubmit = computed(() => Boolean(form.value.mailboxId && selectedRecipient.value))

watch(page, () => {
  loadRecords()
})

function formatDate(iso) {
  return iso ? new Date(iso).toLocaleString(dateLocale()) : ''
}

function statusLabel(status) {
  return {
    pending: $t('transfer.statusPending'),
    accepted: $t('transfer.statusAwaitingRecipient'),
    rejected: $t('transfer.statusDeclined'),
    cancelled: $t('transfer.statusWithdrawn'),
    expired: $t('plan.statusExpired'),
    completed: $t('billing.statusCompleted')
  }[status] || status
}

function statusBadge(status) {
  return {
    pending: 'bg-yellow-100 text-yellow-800 dark:bg-yellow-900/30 dark:text-yellow-300',
    accepted: 'bg-violet-100 text-violet-800 dark:bg-violet-900/30 dark:text-violet-300',
    rejected: 'bg-red-100 text-red-800 dark:bg-red-900/30 dark:text-red-300',
    cancelled: 'bg-gray-100 text-gray-800 dark:bg-gray-800 dark:text-gray-300',
    expired: 'bg-gray-100 text-gray-800 dark:bg-gray-800 dark:text-gray-300',
    completed: 'bg-green-100 text-green-800 dark:bg-green-900/30 dark:text-green-300'
  }[status] || 'bg-gray-100 text-gray-800 dark:bg-gray-800 dark:text-gray-300'
}

async function loadMailboxes() {
  try {
    const res = await mailboxAPI.list()
    const data = res.data
    mailboxes.value = Array.isArray(data) ? data : (data?.items || [])
  } catch {
    mailboxes.value = []
    ui.toast($t('cleanup.loadMailboxesFailed'), 'error')
  }
}

async function loadWallet() {
  try {
    const { data } = await walletAPI.get()
    transferCost.value = data?.cost_per_transfer ?? 0
    walletBalance.value = data?.balance ?? 0
  } catch {
    transferCost.value = 0
  }
}

async function loadPending() {
  try {
    const res = await transferAPI.getPendingRequests()
    pendingRequests.value = res.data ?? []
  } catch {
    pendingRequests.value = []
  }
}

async function loadRecords() {
  loadingRecords.value = true
  try {
    const res = await transferAPI.getMyRequests({ page: page.value, pageSize: pageSize.value })
    records.value = res.data?.requests ?? res.data ?? []
    total.value = res.data?.total || 0
  } catch {
    records.value = []
    total.value = 0
  } finally {
    loadingRecords.value = false
  }
}

async function submitTransfer() {
  if (!canSubmit.value || submitting.value) return
  submitting.value = true
  try {
    await transferAPI.createRequest({
      mailboxId: form.value.mailboxId,
      toUserId: selectedRecipient.value?.id,
      toUsername: selectedRecipient.value?.username,
      transferType: form.value.transferType,
      reason: form.value.reason
    })
    ui.toast($t('transfer.requestSent'), 'success')
    form.value = { mailboxId: '', transferType: 'with_mails', reason: '' }
    selectedRecipient.value = null
    await loadRecords()
    await loadWallet()
  } catch (e) {
    ui.toast(e.response?.data?.error || e.message || $t('transfer.requestFailed'), 'error')
  } finally {
    submitting.value = false
  }
}

function acceptRequest(req) {
  const mailsNote = req.transferType === 'with_mails' ? $t('transfer.acceptWithMail') : $t('transfer.acceptWithoutMail')
  ui.showConfirm(
    $t('transfer.acceptTitle'),
    $t('transfer.acceptConfirm', { address: req.mailboxAddress, mailsNote }),
    async () => {
      try {
        await transferAPI.acceptRequest(req.id)
        ui.toast($t('transfer.accepted'), 'success')
        await loadPending()
        await loadRecords()
        await loadMailboxes()
        window.dispatchEvent(new CustomEvent('mailbox-updated'))
      } catch (e) {
        ui.toast(e.response?.data?.error || e.message || $t('common.actionFailed'), 'error')
      }
    },
    { confirmText: $t('transfer.confirmAccept'), type: 'primary' }
  )
}

function openRejectModal(req) {
  modal.value = {
    open: true,
    title: $t('transfer.declineTitle'),
    placeholder: $t('transfer.declineReason'),
    reason: '',
    action: 'reject',
    target: req
  }
}

function openCancelModal(rec) {
  modal.value = {
    open: true,
    title: $t('transfer.withdrawTitle'),
    placeholder: $t('transfer.withdrawReason'),
    reason: '',
    action: 'cancel',
    target: rec
  }
}

async function confirmModal() {
  if (submitting.value) return
  submitting.value = true
  try {
    if (modal.value.action === 'reject') {
      await transferAPI.rejectRequest(modal.value.target.id, modal.value.reason)
      ui.toast($t('transfer.declined'), 'success')
      await loadPending()
    } else if (modal.value.action === 'cancel') {
      await transferAPI.cancelRequest(modal.value.target.id, modal.value.reason)
      ui.toast($t('transfer.withdrawn'), 'success')
    }
    modal.value.open = false
    await loadRecords()
    await loadWallet()
  } catch (e) {
    ui.toast(e.response?.data?.error || e.message || $t('common.actionFailed'), 'error')
  } finally {
    submitting.value = false
  }
}

function poll() {
  if (!document.hidden) {
    loadPending()
    loadRecords()
  }
}

function onVisibility() {
  if (!document.hidden) poll()
}

onMounted(() => {
  document.addEventListener('visibilitychange', onVisibility)
  loadMailboxes()
  loadPending()
  loadRecords()
  loadWallet()
  pollTimer = setInterval(poll, POLL_INTERVAL)
})

onBeforeUnmount(() => {
  document.removeEventListener('visibilitychange', onVisibility)
  clearInterval(pollTimer)
})
</script>
