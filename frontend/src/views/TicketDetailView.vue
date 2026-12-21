<template>
  <div class="flex-1 overflow-y-auto">
    <div class="max-w-3xl mx-auto p-4 md:p-6 space-y-4">
      <!-- Back link -->
      <router-link to="/manage/tickets" class="inline-flex items-center gap-1 text-sm text-muted-foreground hover:text-foreground transition-colors">
        <svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2">
          <path stroke-linecap="round" stroke-linejoin="round" d="M15 19l-7-7 7-7" />
        </svg>
        {{ $t('ticket.backToList') }}
      </router-link>

      <!-- Loading -->
      <div v-if="loading" class="flex justify-center py-12">
        <svg class="w-6 h-6 animate-spin text-primary" fill="none" viewBox="0 0 24 24">
          <circle cx="12" cy="12" r="10" stroke="currentColor" stroke-width="4" class="opacity-25" />
          <path class="opacity-75" fill="currentColor" d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4z" />
        </svg>
      </div>

      <!-- Not Found -->
      <div v-else-if="!ticket" class="text-center py-16 text-muted-foreground">
        <svg class="w-12 h-12 mx-auto mb-3 opacity-50" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="1.5">
          <path stroke-linecap="round" stroke-linejoin="round" d="M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z" />
        </svg>
        <p>{{ $t('ticket.notFound') }}</p>
        <router-link to="/manage/tickets" class="mt-3 inline-block text-primary hover:underline text-sm">{{ $t('ticket.backToListShort') }}</router-link>
      </div>

      <!-- Ticket detail -->
      <template v-else>
        <!-- Header card -->
        <div class="border border-border rounded-lg p-4">
          <div class="flex items-start justify-between gap-3">
            <div>
              <div class="flex items-center gap-2 mb-1.5">
                <span :class="[typeBadgeClass(ticket.type), 'text-xs px-1.5 py-0.5 rounded font-medium']">
                  {{ typeLabel(ticket.type) }}
                </span>
                <span :class="[statusBadgeClass(ticket.status), 'text-xs px-1.5 py-0.5 rounded font-medium']">
                  {{ statusLabel(ticket.status) }}
                </span>
                <span class="text-xs text-muted-foreground">#{{ ticket.id }}</span>
              </div>
              <h1 class="text-lg font-semibold">{{ ticket.title }}</h1>
              <div class="text-xs text-muted-foreground mt-1">{{ formatDateTime(ticket.createdAt) }}</div>
            </div>
          </div>

          <!-- Actions -->
          <div class="flex items-center gap-2 mt-3 pt-3 border-t border-border">
            <button
              v-if="ticket.status !== 'closed'"
              @click="closeTicket"
              :disabled="closing"
              class="btn btn-outline btn-sm text-xs"
            >
              {{ closing ? $t('ticket.closing') : $t('ticket.close') }}
            </button>
            <button
              v-if="ticket.status === 'closed'"
              @click="reopenTicket"
              :disabled="closing"
              class="btn btn-outline btn-sm text-xs"
            >
              {{ $t('ticket.reopen') }}
            </button>
          </div>
        </div>

        <!-- Messages -->
        <div class="space-y-3">
          <div
            v-for="message in messages"
            :key="message.id"
            :class="[
              'rounded-lg p-4 border',
              message.isAdmin ? 'border-primary/20 bg-primary/5 ml-6' : 'border-border mr-6'
            ]"
          >
            <div class="flex items-center gap-2 mb-2">
              <div :class="[
                'w-6 h-6 rounded-full flex items-center justify-center text-xs font-medium',
                message.isAdmin ? 'bg-primary text-primary-foreground' : 'bg-muted text-muted-foreground'
              ]">
                {{ message.isAdmin ? 'A' : (message.username?.[0]?.toUpperCase() || 'U') }}
              </div>
              <span class="text-sm font-medium">{{ message.isAdmin ? $t('ticket.staff') : (message.username || $t('common.user')) }}</span>
              <span class="text-xs text-muted-foreground">{{ formatDateTime(message.createdAt) }}</span>
            </div>
            <div class="text-sm whitespace-pre-line leading-relaxed pl-8">
              {{ message.content }}
            </div>
          </div>

          <div v-if="messages.length === 0" class="text-center py-8 text-sm text-muted-foreground">
            {{ $t('ticket.noMessages') }}
          </div>
        </div>

        <!-- Reply form (only if not closed) -->
        <div v-if="ticket.status !== 'closed'" class="border border-border rounded-lg overflow-hidden">
          <textarea
            v-model="replyContent"
            :placeholder="$t('ticket.replyPlaceholder')"
            class="w-full px-3 py-2 border-none bg-background focus:outline-none focus:ring-2 focus:ring-ring resize-none"
            rows="4"
          ></textarea>
          <div class="flex items-center justify-end px-3 py-2 border-t border-border bg-muted/20">
            <button
              @click="submitReply"
              :disabled="!replyContent.trim() || replying"
              class="btn btn-primary btn-sm text-xs"
            >
              {{ replying ? $t('ticket.replySending') : $t('compose.send') }}
            </button>
          </div>
        </div>

        <!-- Closed notice -->
        <div v-if="ticket.status === 'closed'" class="rounded-lg border border-border bg-muted/30 p-4 text-center text-sm text-muted-foreground">
          {{ $t('ticket.closedPrefix') }}
          <button @click="reopenTicket" class="text-primary hover:underline">{{ $t('ticket.reopen') }}</button>
          {{ $t('ticket.closedSuffix') }}
        </div>
      </template>
    </div>
  </div>
</template>

<script setup>
import { translate as $t, dateLocale } from '@/i18n'
import { ref, onMounted } from 'vue'
import { useRoute } from 'vue-router'
import { ticketAPI } from '@/api'
import { useUIStore } from '@/stores/ui'

const route = useRoute()
const ui = useUIStore()

const loading = ref(true)
const closing = ref(false)
const ticket = ref(null)
const messages = ref([])
const replyContent = ref('')
const replying = ref(false)

function typeLabel(type) {
  return { bug: $t('ticket.typeBug'), feature: $t('ticket.typeFeature'), question: $t('ticket.typeQuestion'), other: $t('common.other') }[type] || type
}

function statusLabel(status) {
  return { open: $t('ticket.statusOpen'), pending: $t('ticket.statusOpen'), processing: $t('ticket.statusInProgress'), resolved: $t('ticket.statusReplied'), closed: $t('ticket.statusClosed') }[status] || status
}

function typeBadgeClass(type) {
  return {
    bug: 'bg-red-100 text-red-700 dark:bg-red-900/30 dark:text-red-400',
    feature: 'bg-violet-100 text-violet-700 dark:bg-violet-900/30 dark:text-violet-400',
    question: 'bg-amber-100 text-amber-700 dark:bg-amber-900/30 dark:text-amber-400',
    other: 'bg-gray-100 text-gray-700 dark:bg-gray-800 dark:text-gray-400'
  }[type] || 'bg-gray-100 text-gray-700'
}

function statusBadgeClass(status) {
  return {
    open: 'bg-orange-100 text-orange-700 dark:bg-orange-900/30 dark:text-orange-400',
    pending: 'bg-orange-100 text-orange-700 dark:bg-orange-900/30 dark:text-orange-400',
    processing: 'bg-violet-100 text-violet-700 dark:bg-violet-900/30 dark:text-violet-400',
    resolved: 'bg-green-100 text-green-700 dark:bg-green-900/30 dark:text-green-400',
    closed: 'bg-gray-100 text-gray-600 dark:bg-gray-800 dark:text-gray-400'
  }[status] || 'bg-gray-100 text-gray-700'
}

function formatDateTime(iso) {
  if (!iso) return ''
  return new Date(iso).toLocaleString(dateLocale(), {
    year: 'numeric', month: '2-digit', day: '2-digit',
    hour: '2-digit', minute: '2-digit'
  })
}

async function load() {
  loading.value = true
  try {
    const res = await ticketAPI.get(route.params.id)
    const d = res.data || {}
    ticket.value = d.id ? d : null
    messages.value = d.messages || []
  } catch (e) {
    ui.toast($t('ticket.loadDetailFailed'), 'error')
  } finally {
    loading.value = false
  }
}

async function closeTicket() {
  closing.value = true
  try {
    await ticketAPI.close(route.params.id)
    await load()
    ui.toast($t('ticket.closed'), 'success')
  } catch (e) {
    ui.toast(e.response?.data?.error || $t('common.actionFailed'), 'error')
  } finally {
    closing.value = false
  }
}

async function reopenTicket() {
  closing.value = true
  try {
    // Use the reply endpoint to "reopen" by sending to same /close but with reopen action
    // Backend handler covers: POST /tickets/:id/reopen
    await ticketAPI.reopen(route.params.id)
    await load()
    ui.toast($t('ticket.reopened'), 'success')
  } catch (e) {
    ui.toast(e.response?.data?.error || $t('common.actionFailed'), 'error')
  } finally {
    closing.value = false
  }
}

async function submitReply() {
  if (!replyContent.value.trim()) return
  replying.value = true
  try {
    await ticketAPI.reply(route.params.id, { content: replyContent.value.trim() })
    replyContent.value = ''
    await load()
    ui.toast($t('inbox.replySent'), 'success')
  } catch (e) {
    ui.toast(e.response?.data?.error || $t('ticket.replyFailed'), 'error')
  } finally {
    replying.value = false
  }
}

onMounted(() => {
  load()
})
</script>
