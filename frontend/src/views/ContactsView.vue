<template>
  <div class="flex-1 flex flex-col h-full">
    <!-- Header -->
    <div class="border-b border-border px-4 md:px-6 py-4">
      <div class="flex items-center justify-between gap-3">
        <div>
          <h1 class="text-xl font-semibold">{{ $t('nav.contacts') }}</h1>
          <p class="text-sm text-muted-foreground mt-1">{{ $t('contacts.subtitle') }}</p>
        </div>
      </div>
    </div>

    <!-- Scrollable content -->
    <div class="flex-1 overflow-y-auto p-4 md:p-6">
      <div class="max-w-5xl mx-auto space-y-6">

        <!-- Stats -->
        <div class="grid gap-3 md:grid-cols-3">
          <div class="rounded-lg border border-border bg-card p-4">
            <div class="text-sm text-muted-foreground">{{ $t('contacts.current') }}</div>
            <div class="mt-2 text-2xl font-semibold">{{ filtered.length }}</div>
          </div>
          <div class="rounded-lg border border-border bg-card p-4">
            <div class="text-sm text-muted-foreground">{{ $t('contacts.manualContacts') }}</div>
            <div class="mt-2 text-2xl font-semibold">{{ manualCount }}</div>
          </div>
          <div class="rounded-lg border border-border bg-card p-4">
            <div class="text-sm text-muted-foreground">{{ $t('contacts.autoContacts') }}</div>
            <div class="mt-2 text-2xl font-semibold">{{ autoCount }}</div>
          </div>
        </div>

        <!-- Create / Edit form -->
        <div class="bg-card border border-border rounded-lg p-4 md:p-6">
          <div class="flex items-center justify-between gap-3 mb-4">
            <div>
              <h2 class="text-lg font-semibold">{{ form.id ? $t('contacts.edit') : $t('contacts.new') }}</h2>
              <p class="text-sm text-muted-foreground mt-1">{{ $t('contacts.manualNote') }}</p>
            </div>
          </div>
          <div class="grid gap-3 md:grid-cols-[1fr_1.2fr_auto]">
            <div>
              <label class="block text-sm font-medium mb-1.5">{{ $t('contacts.name') }}</label>
              <input
                v-model="form.name"
                type="text"
                :placeholder="$t('contacts.namePlaceholder')"
                class="input"
                @keyup.enter="save"
              />
            </div>
            <div>
              <label class="block text-sm font-medium mb-1.5">{{ $t('common.mailboxAddress') }}</label>
              <input
                v-model="form.email"
                type="email"
                :placeholder="$t('contacts.emailPlaceholder')"
                class="input"
                @keyup.enter="save"
              />
            </div>
            <div class="flex items-end gap-2">
              <button
                type="button"
                class="btn btn-primary btn-md"
                :disabled="saving || !emailValid"
                @click="save"
              >{{ saving ? $t('common.saving') : form.id ? $t('contacts.update') : $t('contacts.create') }}</button>
              <button
                v-if="form.id"
                type="button"
                class="btn btn-outline btn-md"
                @click="resetForm"
              >{{ $t('common.cancel') }}</button>
            </div>
          </div>
        </div>

        <!-- Contact list -->
        <div class="bg-card border border-border rounded-lg">
          <div class="p-4 border-b border-border flex flex-col gap-3 md:flex-row md:items-center md:justify-between">
            <div>
              <h2 class="text-lg font-semibold">{{ $t('contacts.list') }}</h2>
              <p class="text-sm text-muted-foreground mt-1">{{ $t('contacts.listHint') }}</p>
            </div>
            <div class="flex flex-col gap-2 sm:flex-row sm:items-center">
              <div class="relative w-full sm:w-72">
                <svg class="absolute left-2.5 top-1/2 -translate-y-1/2 w-4 h-4 text-muted-foreground pointer-events-none" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                  <circle cx="11" cy="11" r="8"/><line x1="21" y1="21" x2="16.65" y2="16.65"/>
                </svg>
                <input
                  v-model="search"
                  type="text"
                  :placeholder="$t('contacts.searchPlaceholder')"
                  class="w-full pl-8 pr-3 py-2 text-sm border border-input rounded-md bg-background focus:outline-none focus:ring-2 focus:ring-ring"
                />
              </div>
              <select v-model="sourceFilter" class="select w-full sm:w-40">
                <option value="all">{{ $t('contacts.allSources') }}</option>
                <option value="manual">{{ $t('contacts.sourceManualAdd') }}</option>
                <option value="sent">{{ $t('contacts.sourceSent') }}</option>
                <option value="received">{{ $t('contacts.sourceReceived') }}</option>
              </select>
            </div>
          </div>

          <div v-if="loading" class="p-8 text-center text-sm text-muted-foreground">{{ $t('contacts.loading') }}</div>
          <div v-else-if="filtered.length === 0" class="p-8 text-center text-sm text-muted-foreground">
            {{ contacts.length === 0 ? $t('contacts.emptyNone') : $t('contacts.emptyFiltered') }}
          </div>
          <div v-else class="divide-y divide-border">
            <div
              v-for="c in filtered"
              :key="c.id"
              class="p-4 flex flex-col gap-3 md:flex-row md:items-center md:justify-between hover:bg-accent/30 transition-colors"
            >
              <div class="min-w-0 flex items-center gap-3">
                <div class="w-10 h-10 rounded-full bg-primary/10 text-primary flex items-center justify-center font-semibold flex-shrink-0">
                  {{ avatar(c) }}
                </div>
                <div class="min-w-0">
                  <div class="flex items-center gap-2 flex-wrap">
                    <span class="font-medium truncate">{{ c.name || $t('contacts.unnamed') }}</span>
                    <span :class="['text-xs px-2 py-0.5 rounded-full', sourceBadge(c.source)]">{{ sourceLabel(c.source) }}</span>
                  </div>
                  <div class="mt-1 flex items-center gap-2 flex-wrap text-sm text-muted-foreground">
                    <span class="truncate">{{ c.email }}</span>
                    <span>·</span>
                    <span>{{ $t('contacts.lastContact', { date: formatDate(c.lastContactAt || c.updatedAt || c.createdAt) || '-' }) }}</span>
                  </div>
                </div>
              </div>
              <div class="flex items-center gap-2 md:flex-shrink-0">
                <button type="button" class="btn btn-outline btn-sm" @click="copyEmail(c.email)">{{ $t('contacts.copyEmail') }}</button>
                <button type="button" class="btn btn-outline btn-sm" @click="editContact(c)">{{ $t('common.edit') }}</button>
                <button
                  type="button"
                  class="btn btn-soft-danger btn-sm"
                  :disabled="deletingId === c.id"
                  @click="deleteContact(c)"
                >{{ deletingId === c.id ? $t('common.deleting') : $t('common.delete') }}</button>
              </div>
            </div>
          </div>
        </div>

      </div>
    </div>
  </div>
</template>

<script setup>
import { translate as $t, dateLocale } from '@/i18n'
import { ref, computed, watch, onMounted, onBeforeUnmount } from 'vue'
import { contactAPI } from '@/api'
import { useUIStore } from '@/stores/ui'

const ui = useUIStore()
const contacts = ref([])
const loading = ref(false)
const saving = ref(false)
const deletingId = ref(null)
const search = ref('')
const sourceFilter = ref('all')
const form = ref({ id: null, name: '', email: '' })

let searchTimer = null

const emailValid = computed(() => /\S+@\S+\.\S+/.test((form.value.email || '').trim()))

const filtered = computed(() => {
  let list = sourceFilter.value === 'all' ? contacts.value : contacts.value.filter(c => c.source === sourceFilter.value)
  return list
})

const manualCount = computed(() => contacts.value.filter(c => c.source === 'manual').length)
const autoCount = computed(() => contacts.value.filter(c => c.source === 'sent' || c.source === 'received').length)

function avatar(c) {
  return ((c.name || c.email || '?').trim().charAt(0).toUpperCase()) || '?'
}

function sourceLabel(s) {
  switch (s) {
    case 'manual': return $t('contacts.sourceManual')
    case 'sent': return $t('contacts.sourceSent')
    case 'received': return $t('contacts.sourceReceived')
    default: return $t('contacts.sourceUnknown')
  }
}

function sourceBadge(s) {
  switch (s) {
    case 'manual': return 'bg-violet-100 text-violet-700 dark:bg-violet-900/30 dark:text-violet-400'
    case 'sent': return 'bg-emerald-100 text-emerald-700 dark:bg-emerald-900/30 dark:text-emerald-400'
    case 'received': return 'bg-amber-100 text-amber-700 dark:bg-amber-900/30 dark:text-amber-400'
    default: return 'bg-accent text-muted-foreground'
  }
}

function formatDate(iso) {
  if (!iso) return ''
  return new Date(iso).toLocaleString(dateLocale())
}

function resetForm() {
  form.value = { id: null, name: '', email: '' }
}

async function load() {
  loading.value = true
  try {
    const data = await contactAPI.list({ q: search.value.trim(), limit: 200 })
    const list = Array.isArray(data) ? data : (data.data || [])
    contacts.value = list.map((contact) => ({
      ...contact,
      // The persisted backend field is named `type`; keep accepting `source`
      // so older and newer API responses render the same filter/badge.
      source: contact.source || contact.type || 'manual',
      createdAt: contact.createdAt || contact.created_at || '',
      updatedAt: contact.updatedAt || contact.updated_at || ''
    }))
  } catch (e) {
    contacts.value = []
    ui.error(e?.response?.data?.error || e.message || $t('contacts.loadFailed'))
  } finally {
    loading.value = false
  }
}

async function save() {
  const payload = { name: (form.value.name || '').trim(), email: (form.value.email || '').trim() }
  if (!/\S+@\S+\.\S+/.test(payload.email)) { ui.error($t('common.invalidEmail')); return }
  saving.value = true
  try {
    if (form.value.id) {
      await contactAPI.update(form.value.id, payload)
      ui.success($t('contacts.updated'))
    } else {
      await contactAPI.create(payload)
      ui.success($t('contacts.created'))
    }
    resetForm()
    await load()
  } catch (e) {
    ui.error(e?.response?.data?.error || e.message || $t('contacts.saveFailed'))
  } finally {
    saving.value = false
  }
}

function editContact(c) {
  form.value = { id: c.id, name: c.name || '', email: c.email || '' }
}

async function deleteContact(c) {
  if (!confirm($t('contacts.deleteConfirm', { name: c.name || c.email }))) return
  deletingId.value = c.id
  try {
    await contactAPI.delete(c.id)
    if (form.value.id === c.id) resetForm()
    await load()
    ui.success($t('contacts.deleted'))
  } catch (e) {
    ui.error(e?.response?.data?.error || e.message || $t('contacts.deleteFailed'))
  } finally {
    deletingId.value = null
  }
}

async function copyEmail(email) {
  try {
    await navigator.clipboard.writeText(email)
    ui.success($t('common.addressCopied'))
  } catch {
    ui.error($t('common.copyFailed'))
  }
}

watch(search, () => {
  clearTimeout(searchTimer)
  searchTimer = setTimeout(() => load(), 220)
})

onMounted(() => load())
onBeforeUnmount(() => clearTimeout(searchTimer))
</script>
