<template>
  <div class="flex-1 overflow-y-auto p-4 md:p-6 lg:p-8">
    <div class="max-w-7xl mx-auto space-y-6">
      <div class="flex flex-col gap-4 md:flex-row md:items-center md:justify-between">
        <div>
          <h1 class="text-2xl font-bold tracking-tight">审计日志</h1>
          <p class="mt-1 text-sm text-muted-foreground">查看平台记录的账号、邮件和后台敏感操作。</p>
        </div>
        <div class="flex items-center gap-3">
          <button @click="resetFilters" class="btn btn-outline">重置</button>
          <button @click="loadData" class="btn btn-outline">刷新日志</button>
        </div>
      </div>

      <div class="bg-card border border-border rounded-lg shadow-sm p-4 md:p-5 space-y-4">
        <div class="grid gap-4 md:grid-cols-2 xl:grid-cols-5">
          <label class="space-y-2">
            <span class="text-sm font-medium text-foreground">搜索</span>
            <input v-model.trim="filters.q" type="text" class="input w-full" placeholder="用户名、动作、IP、元数据" @keyup.enter="loadData">
          </label>
          <label class="space-y-2">
            <span class="text-sm font-medium text-foreground">操作类型</span>
            <select v-model="filters.action" class="input w-full">
              <option value="">全部操作</option>
              <option v-for="action in actionOptions" :key="action" :value="action">{{ action }}</option>
            </select>
          </label>
          <label class="space-y-2">
            <span class="text-sm font-medium text-foreground">开始日期</span>
            <input v-model="filters.date_from" type="date" class="input w-full">
          </label>
          <label class="space-y-2">
            <span class="text-sm font-medium text-foreground">结束日期</span>
            <input v-model="filters.date_to" type="date" class="input w-full">
          </label>
          <label class="space-y-2">
            <span class="text-sm font-medium text-foreground">每页条数</span>
            <select v-model.number="perPage" class="input w-full" @change="goPage(1)">
              <option :value="20">20</option>
              <option :value="50">50</option>
              <option :value="100">100</option>
              <option :value="200">200</option>
            </select>
          </label>
        </div>

        <div class="flex flex-wrap items-center gap-3">
          <button @click="goPage(1)" class="btn btn-primary">应用筛选</button>
          <p class="text-sm text-muted-foreground">共 {{ total }} 条日志{{ activeFilterCount ? `，已启用 ${activeFilterCount} 个筛选条件` : '' }}。</p>
        </div>
      </div>

      <div v-if="loading" class="bg-card border border-border rounded-lg p-12 flex justify-center items-center text-muted-foreground">
        正在加载审计日志...
      </div>

      <div v-else class="bg-card border border-border rounded-lg shadow-sm overflow-hidden">
        <table class="w-full text-sm text-left whitespace-nowrap">
          <thead class="text-xs uppercase bg-accent/50 text-muted-foreground">
            <tr>
              <th class="px-6 py-4 font-semibold">时间</th>
              <th class="px-6 py-4 font-semibold">用户名</th>
              <th class="px-6 py-4 font-semibold">操作</th>
              <th class="px-6 py-4 font-semibold">目标</th>
              <th class="px-6 py-4 font-semibold">元数据</th>
              <th class="px-6 py-4 font-semibold">客户端</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-border">
            <tr v-if="logs.length === 0">
              <td colspan="6" class="px-6 py-12 text-center text-muted-foreground">当前筛选条件下没有匹配的审计日志。</td>
            </tr>
            <tr v-for="log in logs" :key="log.id" class="hover:bg-accent/40 transition-colors">
              <td class="px-6 py-3">
                <div class="font-medium text-foreground">{{ formatDate(log.created_at) }}</div>
                <div class="text-xs text-muted-foreground">{{ log.id }}</div>
              </td>
              <td class="px-6 py-3 font-medium">{{ log.username || '未知/系统' }}</td>
              <td class="px-6 py-3">
                <span :class="badgeClass(log.action)" class="px-2.5 py-1 text-xs font-semibold rounded whitespace-nowrap">{{ log.action }}</span>
              </td>
              <td class="px-6 py-3">
                <div class="font-medium text-foreground">{{ log.target_type || '-' }}</div>
                <div class="text-xs text-muted-foreground">{{ log.target_id || '-' }}</div>
              </td>
              <td class="px-6 py-3 font-mono text-xs max-w-[260px] truncate" :title="stringifyMetadata(log.metadata)">
                <span v-if="log.metadata" class="bg-muted px-2 py-1 inline-block rounded max-w-full overflow-hidden text-ellipsis">{{ stringifyMetadata(log.metadata) }}</span>
                <span v-else class="text-muted-foreground">无</span>
              </td>
              <td class="px-6 py-3">
                <div class="text-sm">{{ log.ip_addr || '未知 IP' }}</div>
                <div class="text-xs text-muted-foreground truncate max-w-[180px]" :title="log.user_agent">{{ log.user_agent || '未知客户端' }}</div>
              </td>
            </tr>
          </tbody>
        </table>
        <div v-if="totalPages > 1" class="flex items-center justify-between gap-3 px-6 py-3 border-t border-border text-sm">
          <span class="text-muted-foreground">第 {{ page }} / {{ totalPages }} 页</span>
          <div class="flex items-center gap-2">
            <button class="btn btn-outline px-3 py-1.5" :disabled="page <= 1 || loading" @click="goPage(page - 1)">上一页</button>
            <button class="btn btn-outline px-3 py-1.5" :disabled="page >= totalPages || loading" @click="goPage(page + 1)">下一页</button>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue'
import { adminAPI } from '@/api'
import { useUIStore } from '@/stores/ui'

const ui = useUIStore()
const loading = ref(true)
const logs = ref([])
const page = ref(1)
const perPage = ref(50)
const total = ref(0)
const totalPages = computed(() => Math.max(1, Math.ceil(total.value / perPage.value)))

const defaultFilters = () => ({ q: '', action: '', date_from: '', date_to: '' })
const filters = ref(defaultFilters())

const actionOptions = computed(() => [...new Set(logs.value.map(log => log.action).filter(Boolean))].sort())
const activeFilterCount = computed(() => ['q', 'action', 'date_from', 'date_to'].filter((key) => `${filters.value[key] || ''}`.trim() !== '').length)

function formatDate(iso) {
  if (!iso) return '-'
  return new Date(iso).toLocaleString()
}

function stringifyMetadata(metadata) {
  try {
    return JSON.stringify(metadata)
  } catch {
    return ''
  }
}

function badgeClass(action = '') {
  if (action === 'send_mail') return 'bg-violet-100 text-violet-700 dark:bg-violet-900/30 dark:text-violet-400'
  if (action === 'login') return 'bg-green-100 text-green-700 dark:bg-green-900/30 dark:text-green-400'
  if (action.includes('delete') || action.includes('block') || action.includes('quota')) return 'bg-red-100 text-red-700 dark:bg-red-900/30 dark:text-red-400'
  return 'bg-gray-100 text-gray-700 dark:bg-gray-800 dark:text-gray-300'
}

function buildParams() {
  const params = { page: page.value, per_page: perPage.value }
  if (filters.value.q) params.q = filters.value.q
  if (filters.value.action) params.action = filters.value.action
  if (filters.value.date_from) params.date_from = filters.value.date_from
  if (filters.value.date_to) params.date_to = filters.value.date_to
  return params
}

async function loadData() {
  loading.value = true
  try {
    const res = await adminAPI.getAuditLogs(buildParams())
    const data = res.data || {}
    logs.value = Array.isArray(data) ? data : (data.items || [])
    total.value = Array.isArray(data) ? data.length : (data.total || 0)
  } catch {
    ui.toast('加载审计日志失败', 'error')
  } finally {
    loading.value = false
  }
}

function goPage(p) {
  const target = Math.min(Math.max(1, p), totalPages.value)
  page.value = target
  loadData()
}

function resetFilters() {
  filters.value = defaultFilters()
  page.value = 1
  loadData()
}

onMounted(loadData)
</script>
