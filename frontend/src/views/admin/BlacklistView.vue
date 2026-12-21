<template>
  <div class="h-full flex flex-col p-6 overflow-y-auto w-full transition-all duration-300 animate-in fade-in">
    <div class="flex flex-col md:flex-row md:items-center justify-between mb-8 pb-4 border-b border-border gap-4">
      <div>
        <h1 class="text-3xl font-bold tracking-tight text-foreground flex items-center gap-3">全局黑名单</h1>
        <p class="text-sm text-muted-foreground mt-2">在平台层面拦截恶意 IP、域名或发件人，避免继续消耗系统资源。</p>
      </div>
      <div class="flex items-center gap-3">
        <button @click="resetFilters" class="btn btn-outline">重置</button>
        <button @click="showAddModal = true" class="btn bg-destructive text-destructive-foreground hover:bg-destructive/90 px-4 py-2 rounded-md transition-colors text-sm font-medium">
          新增拦截规则
        </button>
      </div>
    </div>

    <div class="bg-card border border-border rounded-xl shadow-sm p-4 md:p-5 mb-6 space-y-4">
      <div class="grid gap-4 md:grid-cols-2 xl:grid-cols-4">
        <label class="space-y-2 xl:col-span-2">
          <span class="text-sm font-medium text-foreground">搜索</span>
          <input v-model.trim="filters.q" type="text" class="input w-full" placeholder="匹配规则、备注、来源" @keyup.enter="loadData">
        </label>
        <label class="space-y-2">
          <span class="text-sm font-medium text-foreground">类型</span>
          <select v-model="filters.type" class="input w-full">
            <option value="">全部类型</option>
            <option value="ip">IP</option>
            <option value="domain">域名</option>
            <option value="email">Email</option>
          </select>
        </label>
        <label class="space-y-2">
          <span class="text-sm font-medium text-foreground">状态</span>
          <select v-model="filters.status" class="input w-full">
            <option value="">全部</option>
            <option value="active">生效中</option>
            <option value="expired">已过期</option>
          </select>
        </label>
      </div>

      <div class="flex flex-wrap items-center gap-3">
        <button @click="loadData" class="btn btn-primary">应用筛选</button>
        <p class="text-sm text-muted-foreground">当前显示 {{ lists.length }} 条规则{{ activeFilterCount ? `，已启用 ${activeFilterCount} 个筛选条件` : '' }}。</p>
      </div>
    </div>

    <div class="bg-card border border-border rounded-xl shadow-sm overflow-hidden flex-1 flex flex-col relative">
      <div v-if="loading" class="absolute inset-0 z-50 bg-background/50 flex items-center justify-center backdrop-blur-sm">正在加载...</div>
      <div class="overflow-x-auto flex-1">
        <table class="w-full text-sm text-left">
          <thead class="text-xs text-muted-foreground uppercase bg-muted/40 border-b border-border sticky top-0 z-10">
            <tr>
              <th class="px-6 py-4 font-semibold">类型</th>
              <th class="px-6 py-4 font-semibold">匹配规则</th>
              <th class="px-6 py-4 font-semibold">来源 / 备注</th>
              <th class="px-6 py-4 font-semibold">状态</th>
              <th class="px-6 py-4 font-semibold">创建时间</th>
              <th class="px-6 py-4 font-semibold">过期时间</th>
              <th class="px-6 py-4 font-semibold text-right">操作</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-border">
            <tr v-if="!loading && lists.length === 0">
              <td colspan="7" class="px-6 py-12 text-center text-muted-foreground">当前筛选条件下没有匹配的黑名单规则。</td>
            </tr>
            <tr v-for="item in lists" :key="item.id" class="hover:bg-muted/30 transition-colors group">
              <td class="px-6 py-4 whitespace-nowrap">
                <span class="inline-flex items-center px-2 py-1 rounded text-xs font-bold font-mono tracking-wider" :class="typeClass(item.type)">{{ (item.type || '').toUpperCase() }}</span>
              </td>
              <td class="px-6 py-4">
                <div class="font-medium text-foreground tracking-wide font-mono">{{ item.pattern }}</div>
                <div class="text-xs text-muted-foreground">{{ item.id }}</div>
              </td>
              <td class="px-6 py-4">
                <div class="text-foreground">{{ item.source || '--' }}</div>
                <div class="text-xs text-muted-foreground">{{ item.note || '--' }}</div>
              </td>
              <td class="px-6 py-4">
                <span class="inline-flex items-center px-2 py-1 rounded text-xs font-semibold" :class="item.expired ? 'bg-amber-100 text-amber-800 dark:bg-amber-500/20 dark:text-amber-400' : 'bg-emerald-100 text-emerald-800 dark:bg-emerald-500/20 dark:text-emerald-400'">
                  {{ item.expired ? '已过期' : '生效中' }}
                </span>
              </td>
              <td class="px-6 py-4 text-muted-foreground text-xs whitespace-nowrap">{{ formatDate(item.created_at) }}</td>
              <td class="px-6 py-4 text-muted-foreground text-xs whitespace-nowrap">{{ formatDate(item.expires_at) }}</td>
              <td class="px-6 py-4 text-right">
                <button @click="remove(item.id)" class="text-muted-foreground hover:text-destructive transition-colors p-2 hover:bg-destructive/10 rounded-full" title="删除规则">删除</button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>

    <div v-if="showAddModal" class="fixed inset-0 z-[100] flex items-center justify-center bg-black/50 backdrop-blur-sm p-4 animate-in fade-in">
      <div class="bg-card w-full max-w-md rounded-xl shadow-2xl overflow-hidden ring-1 ring-border" @click.stop>
        <div class="flex items-center justify-between p-6 border-b border-border">
          <h3 class="text-lg font-bold">新增黑名单规则</h3>
          <button @click="showAddModal = false" class="text-muted-foreground hover:text-foreground">关闭</button>
        </div>
        <form @submit.prevent="submitBlock" class="p-6 space-y-4">
          <div class="space-y-1.5">
            <label class="text-sm font-medium">规则类型</label>
            <select v-model="form.type" class="input w-full bg-background border-border">
              <option value="ip">IPv4 / IPv6 地址</option>
              <option value="domain">域名匹配规则</option>
              <option value="email">发件人 / 邮箱匹配规则</option>
            </select>
          </div>
          <div class="space-y-1.5">
            <label class="text-sm font-medium">匹配规则</label>
            <input v-model="form.pattern" required type="text" class="input w-full font-mono placeholder:font-sans" placeholder="例如：123.45.67.89 或 *@spam.com">
          </div>
          <div class="space-y-1.5">
            <label class="text-sm font-medium">来源</label>
            <input v-model="form.source" type="text" class="input w-full" placeholder="人工审核、用户举报、SMTP 诱捕等">
          </div>
          <div class="space-y-1.5">
            <label class="text-sm font-medium">备注</label>
            <input v-model="form.note" type="text" class="input w-full" placeholder="填写添加这条规则的原因">
          </div>
          <div class="space-y-1.5">
            <label class="text-sm font-medium">过期时间</label>
            <input v-model="form.expires_at" type="datetime-local" class="input w-full">
          </div>
          <div class="pt-4 flex justify-end gap-3">
            <button type="button" @click="showAddModal = false" class="btn border border-border hover:bg-accent px-4 py-2 rounded-md">取消</button>
            <button type="submit" :disabled="saving" class="btn bg-destructive text-destructive-foreground hover:bg-destructive/90 px-4 py-2 rounded-md disabled:opacity-50">保存规则</button>
          </div>
        </form>
      </div>
    </div>
  </div>
</template>

<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import { adminAPI } from '@/api'
import { useUIStore } from '@/stores/ui'

const ui = useUIStore()
const loading = ref(true)
const lists = ref([])
const showAddModal = ref(false)
const saving = ref(false)

const defaultFilters = () => ({ q: '', type: '', status: '' })
const defaultForm = () => ({ type: 'ip', pattern: '', note: '', source: '', expires_at: '' })

const filters = ref(defaultFilters())
const form = reactive(defaultForm())

const activeFilterCount = computed(() => ['q', 'type', 'status'].filter((key) => `${filters.value[key] || ''}`.trim() !== '').length)

const buildParams = () => {
  const params = {}
  if (filters.value.q) params.q = filters.value.q
  if (filters.value.type) params.type = filters.value.type
  if (filters.value.status) params.status = filters.value.status
  return params
}

const loadData = async () => {
  loading.value = true
  try {
    const res = await adminAPI.getBlacklists(buildParams())
    lists.value = res.data || []
  } catch {
    ui.toast('加载黑名单失败', 'error')
  } finally {
    loading.value = false
  }
}

function resetFilters() {
  filters.value = defaultFilters()
  loadData()
}

function resetForm() {
  Object.assign(form, defaultForm())
}

const submitBlock = async () => {
  if (!form.pattern.trim()) return
  saving.value = true
  try {
    await adminAPI.addBlacklist({
      type: form.type,
      pattern: form.pattern.trim(),
      note: form.note.trim(),
      source: form.source.trim(),
      expires_at: form.expires_at ? new Date(form.expires_at).toISOString() : null
    })
    ui.toast('黑名单规则已添加', 'success')
    showAddModal.value = false
    resetForm()
    loadData()
  } catch (e) {
    ui.toast(e.response?.data?.error || '保存黑名单规则失败', 'error')
  } finally {
    saving.value = false
  }
}

const remove = async (id) => {
  if (!confirm('确定要删除这条黑名单规则吗？')) return
  loading.value = true
  try {
    await adminAPI.deleteBlacklist(id)
    ui.toast('黑名单规则已删除', 'success')
    loadData()
  } catch (e) {
    ui.toast(e.response?.data?.error || '删除黑名单规则失败', 'error')
  } finally {
    loading.value = false
  }
}

const formatDate = (ds) => {
  if (!ds) return '--'
  return new Date(ds).toLocaleString()
}

const typeClass = (type) => {
  if (type === 'ip') return 'bg-violet-100 text-violet-800 dark:bg-violet-500/20 dark:text-violet-400'
  if (type === 'domain') return 'bg-orange-100 text-orange-800 dark:bg-orange-500/20 dark:text-orange-400'
  return 'bg-rose-100 text-rose-800 dark:bg-rose-500/20 dark:text-rose-400'
}

onMounted(loadData)
</script>
