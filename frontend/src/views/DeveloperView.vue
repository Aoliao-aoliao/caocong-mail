<template>
  <div class="flex-1 flex flex-col h-full">
    <!-- Header -->
    <div class="border-b border-border px-6 py-4">
      <div class="flex items-center justify-between">
        <h1 class="text-xl font-semibold">{{ $t('nav.developer') }}</h1>
        <router-link to="/manage/developer/docs" class="btn btn-outline btn-sm flex items-center gap-1.5">
          <svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2">
            <path stroke-linecap="round" stroke-linejoin="round" d="M12 6.253v13m0-13C10.832 5.477 9.246 5 7.5 5S4.168 5.477 3 6.253v13C4.168 18.477 5.754 18 7.5 18s3.332.477 4.5 1.253m0-13C13.168 5.477 14.754 5 16.5 5c1.747 0 3.332.477 4.5 1.253v13C19.832 18.477 18.247 18 16.5 18c-1.746 0-3.332.477-4.5 1.253"/>
          </svg>
          {{ $t('developer.apiDocs') }}
        </router-link>
      </div>
    </div>

    <div class="flex-1 overflow-y-auto p-4 md:p-6">
      <div class="max-w-4xl mx-auto space-y-6">

        <!-- API Keys card -->
        <div class="bg-card border border-border rounded-lg">
          <div class="p-4 border-b border-border flex items-center justify-between">
            <h2 class="text-lg font-semibold">{{ $t('developer.apiKeys') }}</h2>
            <button @click="showCreate = true" class="btn btn-primary btn-sm">{{ $t('developer.createKey') }}</button>
          </div>

          <!-- Loading -->
          <div v-if="loading" class="p-8 text-center text-muted-foreground">{{ $t('common.loading') }}</div>

          <!-- Empty -->
          <div v-else-if="keys.length === 0" class="p-8 text-center text-muted-foreground">
            {{ $t('developer.empty') }}
          </div>

          <!-- Key list -->
          <div v-else>
            <!-- Mobile view -->
            <div class="md:hidden divide-y divide-border">
              <div v-for="k in keys" :key="k.id" class="p-4 space-y-2">
                <div class="flex items-center justify-between">
                  <span class="font-medium">{{ k.name }}</span>
                  <span :class="[k.isActive ? 'bg-green-100 text-green-700 dark:bg-green-900/30 dark:text-green-400' : 'bg-gray-100 text-gray-600 dark:bg-gray-800 dark:text-gray-400', 'inline-flex items-center px-2 py-0.5 rounded-full text-xs font-medium']">
                    {{ k.isActive ? $t('developer.statusActive') : $t('developer.statusDisabled') }}
                  </span>
                </div>
                <div class="text-xs text-muted-foreground">
                  <code class="bg-muted px-1.5 py-0.5 rounded">{{ k.keyPrefix }}****</code>
                  <span class="ml-2">{{ $t('developer.requestCount', { n: k.totalRequests ?? 0 }) }}</span>
                </div>
                <div class="flex flex-wrap gap-1">
                  <span
                    v-for="scope in k.scopes"
                    :key="scope"
                    class="inline-flex items-center px-1.5 py-0.5 rounded text-[10px] bg-violet-100 text-violet-700 dark:bg-violet-900/30 dark:text-violet-400"
                  >{{ scope }}</span>
                </div>
                <div class="flex items-center justify-between text-xs text-muted-foreground">
                  <span v-if="k.lastUsedAt">{{ $t('developer.lastUsedAt', { date: formatDate(k.lastUsedAt) }) }}</span>
                  <span v-else>{{ $t('developer.neverUsed') }}</span>
                  <button @click="deleteKey(k)" class="btn btn-soft-danger btn-sm">{{ $t('common.delete') }}</button>
                </div>
              </div>
            </div>

            <!-- Desktop table -->
            <div class="hidden md:block overflow-x-auto">
              <table class="w-full text-sm">
                <thead>
                  <tr class="border-b border-border text-left text-muted-foreground">
                    <th class="px-4 py-3 font-medium">{{ $t('developer.name') }}</th>
                    <th class="px-4 py-3 font-medium">{{ $t('developer.keyPrefix') }}</th>
                    <th class="px-4 py-3 font-medium">{{ $t('developer.permissions') }}</th>
                    <th class="px-4 py-3 font-medium">{{ $t('developer.lastUsed') }}</th>
                    <th class="px-4 py-3 font-medium">{{ $t('developer.requests') }}</th>
                    <th class="px-4 py-3 font-medium">{{ $t('common.status') }}</th>
                    <th class="px-4 py-3 font-medium"></th>
                  </tr>
                </thead>
                <tbody class="divide-y divide-border">
                  <tr v-for="k in keys" :key="k.id" class="hover:bg-accent/50">
                    <td class="px-4 py-3 font-medium">{{ k.name }}</td>
                    <td class="px-4 py-3">
                      <code class="text-xs bg-muted px-1.5 py-0.5 rounded">{{ k.keyPrefix }}****</code>
                    </td>
                    <td class="px-4 py-3">
                      <div class="flex flex-wrap gap-1">
                        <span
                          v-for="scope in k.scopes"
                          :key="scope"
                          class="inline-flex items-center px-1.5 py-0.5 rounded text-xs bg-violet-100 text-violet-700 dark:bg-violet-900/30 dark:text-violet-400"
                        >{{ scope }}</span>
                      </div>
                    </td>
                    <td class="px-4 py-3 text-muted-foreground">
                      <template v-if="k.lastUsedAt">
                        <div>{{ formatDate(k.lastUsedAt) }}</div>
                        <div v-if="k.lastUsedIp" class="text-xs">{{ k.lastUsedIp }}</div>
                      </template>
                      <span v-else>-</span>
                    </td>
                    <td class="px-4 py-3 text-muted-foreground">{{ k.totalRequests ?? 0 }}</td>
                    <td class="px-4 py-3">
                      <span :class="[k.isActive ? 'bg-green-100 text-green-700 dark:bg-green-900/30 dark:text-green-400' : 'bg-gray-100 text-gray-600 dark:bg-gray-800 dark:text-gray-400', 'inline-flex items-center px-2 py-0.5 rounded-full text-xs font-medium']">
                        {{ k.isActive ? $t('developer.statusActive') : $t('developer.statusDisabled') }}
                      </span>
                    </td>
                    <td class="px-4 py-3">
                      <button @click="deleteKey(k)" class="btn btn-soft-danger btn-sm">{{ $t('common.delete') }}</button>
                    </td>
                  </tr>
                </tbody>
              </table>
            </div>
          </div>
        </div>

      </div>
    </div>

    <!-- Create key modal -->
    <div
      v-if="showCreate"
      class="fixed inset-0 bg-black/50 flex items-center justify-center z-50"
      @mousedown.self="showCreate = false"
    >
      <div class="bg-card border border-border rounded-lg p-6 w-full max-w-lg mx-4 shadow-lg max-h-[90vh] overflow-y-auto">
        <h3 class="text-lg font-semibold mb-4">{{ $t('developer.createKeyTitle') }}</h3>
        <div class="space-y-4">
          <!-- Name -->
          <div>
            <label class="block text-sm font-medium mb-1">{{ $t('developer.name') }}</label>
            <input
              v-model="newKey.name"
              type="text"
              :placeholder="$t('developer.namePlaceholder')"
              class="w-full px-3 py-2 border border-input rounded-md bg-background focus:outline-none focus:ring-2 focus:ring-ring"
            />
          </div>

          <!-- Scopes -->
          <div>
            <label class="block text-sm font-medium mb-2">{{ $t('developer.scopes') }}</label>
            <div class="space-y-3">
              <div v-for="group in scopeGroups" :key="group.label">
                <div class="text-xs font-medium text-muted-foreground mb-1">{{ group.label }}</div>
                <div class="flex flex-wrap gap-2">
                  <label
                    v-for="scope in group.scopes"
                    :key="scope"
                    class="inline-flex items-center gap-1.5 text-sm cursor-pointer"
                  >
                    <input type="checkbox" :value="scope" v-model="newKey.scopes" class="rounded" />
                    <span>{{ scope }}</span>
                  </label>
                </div>
              </div>
            </div>
          </div>

          <!-- Expiry -->
          <div>
            <label class="block text-sm font-medium mb-1">{{ $t('developer.expiresAt') }}</label>
            <input
              v-model="newKey.expiresAt"
              type="date"
              class="w-full px-3 py-2 border border-input rounded-md bg-background focus:outline-none focus:ring-2 focus:ring-ring"
            />
          </div>
        </div>

        <div class="flex justify-end gap-2 mt-6">
          <button @click="showCreate = false" class="btn btn-outline btn-sm">{{ $t('common.cancel') }}</button>
          <button
            @click="createKey"
            :disabled="!newKey.name || newKey.scopes.length === 0 || creating"
            class="btn btn-primary btn-sm"
          >{{ creating ? $t('common.creating') : $t('common.create') }}</button>
        </div>
      </div>
    </div>

    <!-- New key display modal -->
    <div v-if="showNewKey" class="fixed inset-0 bg-black/50 flex items-center justify-center z-50">
      <div class="bg-card border border-border rounded-lg p-6 w-full max-w-lg mx-4 shadow-lg">
        <h3 class="text-lg font-semibold mb-4">{{ $t('developer.keyCreated') }}</h3>
        <div class="p-3 rounded-md bg-yellow-50 border border-yellow-200 text-yellow-800 dark:bg-yellow-900/20 dark:border-yellow-800 dark:text-yellow-300 text-sm mb-4">
          {{ $t('developer.keyShownOnce') }}
        </div>
        <div class="flex items-center gap-2">
          <code class="flex-1 text-sm bg-muted px-3 py-2 rounded-md break-all select-all">{{ newKeyValue }}</code>
          <button @click="copyKey" class="btn btn-outline btn-sm whitespace-nowrap">
            {{ copied ? $t('common.copied') : $t('common.copy') }}
          </button>
        </div>
        <div class="flex justify-end mt-6">
          <button @click="showNewKey = false" class="btn btn-primary btn-sm">{{ $t('common.close') }}</button>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup>
import { translate as $t, dateLocale } from '@/i18n'
import { ref, onMounted } from 'vue'
import { apiKeyAPI } from '@/api'
import { useUIStore } from '@/stores/ui'

const ui = useUIStore()
const keys = ref([])
const loading = ref(false)
const creating = ref(false)
const showCreate = ref(false)
const showNewKey = ref(false)
const newKeyValue = ref('')
const copied = ref(false)
const newKey = ref({ name: '', scopes: [], expiresAt: '' })

const scopeGroups = [
  { label: $t('nav.mail'), scopes: ['mail:read', 'mail:send', 'mail:manage'] },
  { label: $t('developer.scopeMailboxes'), scopes: ['mailbox:read', 'mailbox:write'] },
  { label: $t('developer.scopeContacts'), scopes: ['contact:read', 'contact:write'] },
  { label: $t('nav.folders'), scopes: ['folder:read', 'folder:write'] },
  { label: $t('nav.labels'), scopes: ['tag:read', 'tag:write'] },
  { label: $t('developer.scopeRules'), scopes: ['filter:read', 'filter:write'] },
  { label: $t('developer.scopeSignatures'), scopes: ['signature:read', 'signature:write'] },
  { label: $t('developer.storage'), scopes: ['storage:read'] },
  { label: $t('developer.scopeAttachments'), scopes: ['attachment:read', 'attachment:write'] }
]

function formatDate(iso) {
  return iso ? new Date(iso).toLocaleString(dateLocale()) : '-'
}

async function load() {
  loading.value = true
  try {
    const res = await apiKeyAPI.list()
    const d = res.data
    const items = Array.isArray(d) ? d : (d?.items || [])
    keys.value = items.map(normalizeKey)
  } catch {
    ui.error($t('developer.loadFailed'))
    keys.value = []
  } finally {
    loading.value = false
  }
}

function normalizeKey(k) {
  return {
    ...k,
    keyPrefix: k.keyPrefix ?? k.key_prefix ?? '',
    isActive: k.isActive ?? k.is_active ?? true,
    totalRequests: k.totalRequests ?? k.total_requests ?? 0,
    lastUsedAt: k.lastUsedAt ?? k.last_used_at ?? null,
    lastUsedIp: k.lastUsedIp ?? k.last_used_ip ?? '',
    expiresAt: k.expiresAt ?? k.expires_at ?? null,
    scopes: Array.isArray(k.scopes) ? k.scopes : []
  }
}

async function createKey() {
  if (!newKey.value.name || newKey.value.scopes.length === 0) return
  creating.value = true
  try {
    const payload = { name: newKey.value.name, scopes: newKey.value.scopes }
    if (newKey.value.expiresAt) {
      // Convert YYYY-MM-DD → RFC3339 (required by backend)
      payload.expiresAt = new Date(newKey.value.expiresAt + 'T00:00:00').toISOString()
    }
    const res = await apiKeyAPI.create(payload)
    const data = res.data || {}
    showCreate.value = false
    newKeyValue.value = data.key || ''
    showNewKey.value = true
    copied.value = false
    newKey.value = { name: '', scopes: [], expiresAt: '' }
    await load()
  } catch (e) {
    ui.error(e.response?.data?.error || e.message || $t('developer.createFailed'))
  } finally {
    creating.value = false
  }
}

async function copyKey() {
  try {
    await navigator.clipboard.writeText(newKeyValue.value)
    copied.value = true
    setTimeout(() => { copied.value = false }, 2000)
  } catch {
    ui.error($t('developer.copyFailedManual'))
  }
}

function deleteKey(k) {
  ui.showConfirm(
    $t('developer.deleteTitle'),
    $t('developer.deleteConfirm', { name: k.name }),
    async () => {
      try {
        await apiKeyAPI.delete(k.id)
        ui.success($t('developer.deleted'))
        await load()
      } catch (e) {
        ui.error(e.response?.data?.error || e.message || $t('common.deleteFailed'))
      }
    }
  )
}

onMounted(load)
</script>
