<template>
  <div class="h-full flex flex-col p-6 overflow-y-auto w-full transition-all duration-300 animate-in fade-in">
    <div class="flex flex-col gap-4 md:flex-row md:items-center justify-between mb-8 pb-4 border-b border-border">
      <div>
        <h1 class="text-3xl font-bold tracking-tight text-foreground flex items-center gap-3">
          <svg class="w-8 h-8 text-primary" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2">
            <path stroke-linecap="round" stroke-linejoin="round" d="M19 11H5m14 0a2 2 0 012 2v6a2 2 0 01-2 2H5a2 2 0 01-2-2v-6a2 2 0 012-2m14 0V9a2 2 0 00-2-2M5 11V9a2 2 0 012-2m0 0V5a2 2 0 012-2h6a2 2 0 012 2v2M7 7h10"></path>
          </svg>
          邮件流转
        </h1>
        <p class="text-sm text-muted-foreground mt-2">查看最近的收发邮件、发件人与收件人地址、主题，以及筛选结果。</p>
      </div>
      <div class="flex items-center gap-3">
        <button @click="resetFilters" class="btn btn-outline">重置</button>
        <button @click="loadData" class="btn bg-accent text-accent-foreground hover:bg-accent/80 px-4 py-2 rounded-md transition-colors flex items-center gap-2 text-sm font-medium">
          <svg :class="{ 'animate-spin': loading }" class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M4 4v5h.582m15.356 2A8.001 8.001 0 004.582 9m0 0H9m11 11v-5h-.581m0 0a8.003 8.003 0 01-15.357-2m15.357 2H15"></path></svg>
          刷新
        </button>
      </div>
    </div>

    <div class="bg-card border border-border rounded-xl shadow-sm p-4 md:p-5 mb-6 space-y-4">
      <div class="grid gap-4 md:grid-cols-2 xl:grid-cols-6">
        <label class="space-y-2 xl:col-span-2">
          <span class="text-sm font-medium text-foreground">搜索</span>
          <input
            v-model.trim="filters.q"
            type="text"
            class="input w-full"
            placeholder="邮箱、发件人、收件人、主题"
            @keyup.enter="loadData"
          >
        </label>

        <label class="space-y-2">
          <span class="text-sm font-medium text-foreground">方向</span>
          <select v-model="filters.direction" class="input w-full">
            <option value="">全部</option>
            <option value="inbound">收件</option>
            <option value="outbound">发件</option>
          </select>
        </label>

        <label class="space-y-2">
          <span class="text-sm font-medium text-foreground">状态</span>
          <select v-model="filters.status" class="input w-full">
            <option value="">全部</option>
            <option value="clean">正常</option>
            <option value="junk">垃圾</option>
            <option value="deleted">已删除</option>
            <option value="failed">发送失败</option>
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
      </div>

      <div class="flex flex-wrap items-center justify-between gap-3">
        <div class="flex flex-wrap items-center gap-3">
          <label class="space-y-2">
            <span class="text-sm font-medium text-foreground">显示条数</span>
            <select v-model.number="filters.limit" class="input min-w-[120px]">
              <option :value="100">100</option>
              <option :value="150">150</option>
              <option :value="300">300</option>
            </select>
          </label>
          <button @click="loadData" class="btn btn-primary">应用筛选</button>
        </div>
        <p class="text-sm text-muted-foreground">
          当前显示 {{ flows.length }} 条邮件{{ activeFilterCount ? `，已启用 ${activeFilterCount} 个筛选条件` : '' }}。
        </p>
      </div>
    </div>

    <div class="bg-card border border-border rounded-xl shadow-sm overflow-hidden flex-1 flex flex-col">
      <div class="overflow-x-auto flex-1">
        <table class="w-full text-sm text-left">
          <thead class="text-xs text-muted-foreground uppercase bg-muted/40 border-b border-border sticky top-0 z-10">
            <tr>
              <th class="px-6 py-4 font-semibold">方向</th>
              <th class="px-6 py-4 font-semibold">邮箱</th>
              <th class="px-6 py-4 font-semibold">From</th>
              <th class="px-6 py-4 font-semibold">To</th>
              <th class="px-6 py-4 font-semibold">主题 / 大小</th>
              <th class="px-6 py-4 font-semibold">状态</th>
              <th class="px-6 py-4 font-semibold">通道</th>
              <th class="px-6 py-4 font-semibold">时间</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-border relative">
            <tr v-if="loading && flows.length === 0">
              <td colspan="8" class="px-6 py-8 text-center text-muted-foreground">正在加载邮件流转记录...</td>
            </tr>
            <tr v-else-if="flows.length === 0">
              <td colspan="8" class="px-6 py-12 text-center text-muted-foreground">当前筛选条件下没有匹配的邮件记录。</td>
            </tr>
            <tr v-for="item in flows" :key="item.id" class="hover:bg-muted/30 transition-colors group">
              <td class="px-6 py-4 whitespace-nowrap">
                <div v-if="item.is_sent" class="flex items-center gap-2 text-emerald-500 font-medium">
                  <svg class="w-4 h-4" fill="none" stroke="currentColor" stroke-width="2" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" d="M5 10l7-7m0 0l7 7m-7-7v18"></path></svg>
                  发件
                </div>
                <div v-else class="flex items-center gap-2 text-violet-500 font-medium">
                  <svg class="w-4 h-4" fill="none" stroke="currentColor" stroke-width="2" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" d="M19 14l-7 7m0 0l-7-7m7 7V3"></path></svg>
                  收件
                </div>
              </td>
              <td class="px-6 py-4 font-mono text-muted-foreground">{{ item.owner_address }}</td>
              <td class="px-6 py-4 max-w-[220px] truncate" :title="item.from_addr">
                <span class="font-medium text-foreground">{{ item.from_name || item.from_addr }}</span>
                <div class="text-xs text-muted-foreground truncate">{{ item.from_addr }}</div>
              </td>
              <td class="px-6 py-4 max-w-[220px] truncate text-muted-foreground" :title="(item.to_addrs || []).join(', ')">
                {{ (item.to_addrs || []).join(', ') }}
              </td>
              <td class="px-6 py-4 max-w-[260px]">
                <template v-if="item.status === 'failed'">
                  <div class="truncate text-red-600 dark:text-red-400 text-xs" :title="item.message">{{ item.message || '发送失败' }}</div>
                  <div class="text-xs text-muted-foreground">尝试 {{ item.attempt || 1 }} 次</div>
                </template>
                <template v-else>
                  <div class="truncate text-foreground font-medium" :title="item.subject">{{ item.subject || '（无主题）' }}</div>
                  <div class="text-xs text-muted-foreground">{{ formatBytes(item.size_bytes) }}</div>
                </template>
              </td>
              <td class="px-6 py-4">
                <span v-if="item.status === 'failed'" class="inline-flex items-center px-2 py-0.5 rounded text-xs font-medium bg-red-100 text-red-800 dark:bg-red-500/20 dark:text-red-400">发送失败</span>
                <span v-else-if="item.is_deleted" class="inline-flex items-center px-2 py-0.5 rounded text-xs font-medium bg-red-100 text-red-800 dark:bg-red-500/20 dark:text-red-400">已删除</span>
                <span v-else-if="item.is_junk" class="inline-flex items-center px-2 py-0.5 rounded text-xs font-medium bg-amber-100 text-amber-800 dark:bg-amber-500/20 dark:text-amber-400">垃圾</span>
                <span v-else class="inline-flex items-center px-2 py-0.5 rounded text-xs font-medium bg-emerald-100 text-emerald-800 dark:bg-emerald-500/20 dark:text-emerald-400">正常</span>
              </td>
              <td class="px-6 py-4 whitespace-nowrap">
                <span v-if="item.is_sent && item.channel" class="inline-flex items-center px-2 py-0.5 rounded text-xs font-medium bg-muted text-muted-foreground">{{ item.channel }}</span>
                <span v-else class="text-muted-foreground">-</span>
              </td>
              <td class="px-6 py-4 whitespace-nowrap text-muted-foreground text-xs">{{ formatDate(item.received_at) }}</td>
            </tr>
          </tbody>
        </table>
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
const flows = ref([])

const defaultFilters = () => ({
  q: '',
  direction: '',
  status: '',
  date_from: '',
  date_to: '',
  limit: 150
})

const filters = ref(defaultFilters())

const activeFilterCount = computed(() => {
  return ['q', 'direction', 'status', 'date_from', 'date_to'].filter((key) => `${filters.value[key] || ''}`.trim() !== '').length
})

function buildParams() {
  const params = { limit: filters.value.limit }
  if (filters.value.q) params.q = filters.value.q
  if (filters.value.direction) params.direction = filters.value.direction
  if (filters.value.status) params.status = filters.value.status
  if (filters.value.date_from) params.date_from = filters.value.date_from
  if (filters.value.date_to) params.date_to = filters.value.date_to
  return params
}

const loadData = async () => {
  loading.value = true
  try {
    const res = await adminAPI.getMailFlows(buildParams())
    flows.value = res.data || []
  } catch {
    ui.toast('加载邮件流转失败', 'error')
  } finally {
    loading.value = false
  }
}

function resetFilters() {
  filters.value = defaultFilters()
  loadData()
}

const formatBytes = (bytes) => {
  if (!bytes) return '0 B'
  const k = 1024
  const sizes = ['B', 'KB', 'MB', 'GB', 'TB']
  const i = Math.floor(Math.log(bytes) / Math.log(k))
  return parseFloat((bytes / Math.pow(k, i)).toFixed(2)) + ' ' + sizes[i]
}

const formatDate = (ds) => {
  if (!ds) return '-'
  return new Date(ds).toLocaleString()
}

onMounted(loadData)
</script>
