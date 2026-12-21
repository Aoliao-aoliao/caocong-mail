<template>
  <div class="flex-1 overflow-y-auto">
    <div class="max-w-4xl mx-auto p-4 md:p-6 space-y-6">
      <div class="flex items-center justify-between">
        <h1 class="text-xl font-semibold">{{ $t('ticket.title') }}</h1>
        <button @click="showCreate = true" class="btn btn-primary btn-sm flex items-center gap-1.5">
          <svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2">
            <path stroke-linecap="round" stroke-linejoin="round" d="M12 4v16m8-8H4"></path>
          </svg>
          {{ $t('ticket.submitFeedback') }}
        </button>
      </div>

      <div class="flex gap-1 border-b border-border overflow-x-auto">
        <button v-for="t in tabs" :key="t.value" @click="status = t.value"
                :class="['px-3 py-2 text-sm whitespace-nowrap border-b-2 transition-colors',
                status === t.value ? 'border-primary text-primary font-medium' : 'border-transparent text-muted-foreground hover:text-foreground']">
          {{ t.label }}
          <span v-if="t.count > 0" class="ml-1 text-xs bg-muted px-1.5 py-0.5 rounded-full">{{ t.count }}</span>
        </button>
      </div>

      <div v-if="loading" class="flex justify-center py-12">
        <svg class="w-6 h-6 animate-spin text-primary" fill="none" viewBox="0 0 24 24">
          <circle cx="12" cy="12" r="10" stroke="currentColor" stroke-width="4" class="opacity-25"></circle>
          <path class="opacity-75" fill="currentColor" d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4z"></path>
        </svg>
      </div>
      <div v-else-if="tickets.length === 0" class="text-center py-16 text-muted-foreground">
        <svg class="w-12 h-12 mx-auto mb-3 opacity-50" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="1.5">
          <path stroke-linecap="round" stroke-linejoin="round" d="M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z"></path>
        </svg>
        <p>{{ $t('ticket.empty') }}</p>
        <button @click="showCreate = true" class="mt-3 text-primary hover:underline text-sm">{{ $t('ticket.submitFirst') }}</button>
      </div>
      <div v-else class="space-y-2">
        <router-link v-for="t in tickets" :key="t.id" :to="`/manage/tickets/${t.id}`"
                     class="block border border-border rounded-lg p-4 hover:bg-accent/30 transition-colors">
          <div class="flex items-start justify-between gap-3">
            <div class="min-w-0 flex-1">
              <div class="flex items-center gap-2 mb-1">
                <span :class="[typeColor(t.type), 'text-xs px-1.5 py-0.5 rounded font-medium']">{{ typeName(t.type) }}</span>
                <span :class="[statusColor(t.status), 'text-xs px-1.5 py-0.5 rounded font-medium']">{{ statusName(t.status) }}</span>
              </div>
              <h3 class="font-medium text-sm truncate">{{ t.title }}</h3>
              <div class="flex items-center gap-3 mt-1.5 text-xs text-muted-foreground">
                <span>#{{ t.id }}</span>
                <span>{{ formatDate(t.createdAt) }}</span>
                <span v-if="t.messageCount > 0" class="flex items-center gap-1">
                  <svg class="w-3.5 h-3.5" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2">
                    <path stroke-linecap="round" stroke-linejoin="round" d="M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z"></path>
                  </svg>
                  {{ t.messageCount }}
                </span>
              </div>
            </div>
            <svg class="w-4 h-4 text-muted-foreground flex-shrink-0 mt-1" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2">
              <path stroke-linecap="round" stroke-linejoin="round" d="M9 5l7 7-7 7"></path>
            </svg>
          </div>
        </router-link>

        <div v-if="total > pageSize" class="flex items-center justify-between pt-4">
          <span class="text-sm text-muted-foreground">{{ $t('ticket.totalCount', { n: total }) }}</span>
          <div class="flex gap-2">
            <button @click="offset = Math.max(0, offset - pageSize); load()" :disabled="offset === 0" class="btn btn-outline btn-sm">{{ $t('common.prevPage') }}</button>
            <button @click="offset += pageSize; load()" :disabled="offset + pageSize >= total" class="btn btn-outline btn-sm">{{ $t('common.nextPage') }}</button>
          </div>
        </div>
      </div>
    </div>

    <!-- 提交反馈弹窗 -->
    <div v-if="showCreate" class="fixed inset-0 z-50 flex items-center justify-center bg-black/50 px-4" @click.self="showCreate = false">
      <div class="w-full max-w-lg bg-card border border-border rounded-xl shadow-xl">
        <div class="flex items-center justify-between px-5 py-4 border-b border-border">
          <h2 class="font-semibold">{{ $t('ticket.submitFeedback') }}</h2>
          <button @click="showCreate = false" class="p-1 hover:bg-accent rounded-md">
            <svg class="w-5 h-5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
              <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M6 18L18 6M6 6l12 12"></path>
            </svg>
          </button>
        </div>
        <div class="px-5 py-4 space-y-4 max-h-[70vh] overflow-y-auto">
          <div>
            <label class="block text-sm font-medium mb-1.5">{{ $t('ticket.type') }}</label>
            <div class="flex gap-2 flex-wrap">
              <button v-for="opt in typeOptions" :key="opt.value" @click="form.type = opt.value"
                      :class="['px-3 py-1.5 text-sm rounded-md border transition-colors',
                      form.type === opt.value ? 'border-primary bg-primary/10 text-primary' : 'border-border hover:bg-accent']">
                {{ opt.label }}
              </button>
            </div>
          </div>
          <div>
            <label class="block text-sm font-medium mb-1.5">{{ $t('ticket.subject') }}</label>
            <input v-model="form.title" type="text" maxlength="255" :placeholder="$t('ticket.subjectPlaceholder')"
                   class="w-full px-3 py-2 border border-input rounded-md bg-background text-sm focus:outline-none focus:ring-2 focus:ring-ring" />
          </div>
          <div>
            <label class="block text-sm font-medium mb-1.5">{{ $t('ticket.details') }}</label>
            <!-- Here normally we use RichTextEditor, but fallback to textarea if not fully implemented in tickets, although seeking uses RichTextEditor -->
            <textarea v-model="form.content" :placeholder="$t('ticket.detailsPlaceholder')" rows="6"
                      class="w-full px-3 py-2 border border-input rounded-md bg-background text-sm focus:outline-none focus:ring-2 focus:ring-ring resize-y"></textarea>
          </div>
        </div>
        <div class="flex items-center justify-end gap-2 px-5 py-4 border-t border-border">
          <button @click="showCreate = false" class="btn btn-outline btn-sm">{{ $t('common.cancel') }}</button>
          <button @click="createTicket" :disabled="submitting || !form.title.trim() || !form.content.trim()" class="btn btn-primary btn-sm">
            {{ submitting ? $t('common.submitting') : $t('ticket.submit') }}
          </button>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup>
import { translate as $t, dateLocale } from '@/i18n'
import { ref, computed, watch, onMounted } from 'vue'
import { ticketAPI } from '@/api'
import { useUIStore } from '@/stores/ui'

const ui = useUIStore()
const loading = ref(false)
const tickets = ref([])
const total = ref(0)
const openCount = ref(0)
const offset = ref(0)
const status = ref("")
const showCreate = ref(false)
const submitting = ref(false)
const pageSize = 20

const form = ref({ type: "bug", title: "", content: "" })

const typeOptions = [
  { value: "bug", label: $t('ticket.typeBug') },
  { value: "feature", label: $t('ticket.typeFeature') },
  { value: "question", label: $t('ticket.typeQuestion') },
  { value: "other", label: $t('common.other') }
]

const tabs = computed(() => [
  { value: "", label: $t('common.all'), count: total.value },
  { value: "open", label: $t('ticket.statusOpen'), count: 0 },
  { value: "processing", label: $t('ticket.statusInProgress'), count: 0 },
  { value: "resolved", label: $t('ticket.statusReplied'), count: 0 },
  { value: "closed", label: $t('ticket.statusClosed'), count: 0 }
])

function typeName(o) {
  return { bug: $t('ticket.typeBug'), feature: $t('ticket.typeFeatureShort'), question: $t('ticket.typeQuestionShort'), other: $t('common.other') }[o] || o
}

function statusName(o) {
  return { open: $t('ticket.statusOpen'), processing: $t('ticket.statusInProgress'), resolved: $t('ticket.statusReplied'), closed: $t('ticket.statusClosed') }[o] || o
}

function typeColor(o) {
  return {
    bug: "bg-red-100 text-red-700 dark:bg-red-900/30 dark:text-red-400",
    feature: "bg-violet-100 text-violet-700 dark:bg-violet-900/30 dark:text-violet-400",
    question: "bg-amber-100 text-amber-700 dark:bg-amber-900/30 dark:text-amber-400",
    other: "bg-gray-100 text-gray-700 dark:bg-gray-800 dark:text-gray-400"
  }[o] || "bg-gray-100 text-gray-700"
}

function statusColor(o) {
  return {
    open: "bg-orange-100 text-orange-700 dark:bg-orange-900/30 dark:text-orange-400",
    processing: "bg-violet-100 text-violet-700 dark:bg-violet-900/30 dark:text-violet-400",
    resolved: "bg-green-100 text-green-700 dark:bg-green-900/30 dark:text-green-400",
    closed: "bg-gray-100 text-gray-600 dark:bg-gray-800 dark:text-gray-400"
  }[o] || "bg-gray-100 text-gray-700"
}

function formatDate(o) {
  return o ? new Date(o).toLocaleString(dateLocale(), { month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit" }) : ""
}

async function load() {
  loading.value = true
  try {
    const params = { limit: pageSize, offset: offset.value }
    if (status.value) params.status = status.value
    const res = await ticketAPI.list(params)
    const d = res.data || {}
    const items = Array.isArray(d) ? d : (d.tickets || [])
    tickets.value = items
    total.value = Array.isArray(d) ? items.length : (d.total || items.length)
  } catch (err) {
    console.error($t('ticket.loadFailedPrefix'), err)
    ui.toast($t('ticket.loadFailed'), 'error')
  } finally {
    loading.value = false
  }
}

async function createTicket() {
  if (!form.value.title.trim() || !form.value.content.trim()) return
  submitting.value = true
  try {
    await ticketAPI.create({ ...form.value })
    showCreate.value = false
    form.value = { type: 'bug', title: '', content: '' }
    offset.value = 0
    await load()
    ui.toast($t('ticket.submitted'), 'success')
  } catch (err) {
    ui.toast(err.response?.data?.error || err.message || $t('ticket.submitFailed'), 'error')
  } finally {
    submitting.value = false
  }
}

watch(status, () => {
  offset.value = 0
  load()
})

onMounted(() => {
  load()
})
</script>
