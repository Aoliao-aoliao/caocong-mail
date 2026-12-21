<template>
  <div class="flex-1 overflow-y-auto p-4 md:p-6 lg:p-8">
    <div class="max-w-6xl mx-auto space-y-6">
      <div class="flex flex-col gap-4 md:flex-row md:items-center md:justify-between">
        <div>
          <h1 class="text-2xl font-bold tracking-tight">工单管理</h1>
          <p class="text-sm text-muted-foreground mt-1">查看用户工单、编写回复、调整优先级，并记录内部处理备注。</p>
        </div>
        <div class="flex items-center gap-2">
          <button @click="resetFilters" class="btn btn-outline btn-sm">重置</button>
          <button @click="loadData" class="btn btn-outline btn-sm">刷新</button>
        </div>
      </div>

      <div class="bg-card border border-border rounded-lg shadow-sm p-4 md:p-5 space-y-4">
        <div class="grid gap-4 md:grid-cols-2 xl:grid-cols-4">
          <label class="space-y-2 xl:col-span-2">
            <span class="text-sm font-medium text-foreground">搜索</span>
            <input v-model.trim="filters.q" type="text" class="input w-full" placeholder="主题、内容、用户名、内部备注" @keyup.enter="loadData">
          </label>
          <label class="space-y-2">
            <span class="text-sm font-medium text-foreground">状态</span>
            <select v-model="filters.status" class="input w-full">
              <option value="">全部状态</option>
              <option value="open">待处理</option>
              <option value="processing">处理中</option>
              <option value="pending">等待中</option>
              <option value="resolved">已解决</option>
              <option value="closed">已关闭</option>
            </select>
          </label>
          <label class="space-y-2">
            <span class="text-sm font-medium text-foreground">优先级</span>
            <select v-model="filters.priority" class="input w-full">
              <option value="">全部优先级</option>
              <option value="low">低</option>
              <option value="normal">普通</option>
              <option value="high">高</option>
              <option value="urgent">紧急</option>
            </select>
          </label>
        </div>

        <div class="flex flex-wrap items-center gap-3">
          <button @click="loadData" class="btn btn-primary btn-sm">应用筛选</button>
          <p class="text-sm text-muted-foreground">当前显示 {{ tickets.length }} 条工单{{ activeFilterCount ? `，已启用 ${activeFilterCount} 个筛选条件` : '' }}。</p>
        </div>
      </div>

      <div class="bg-card border border-border rounded-lg overflow-hidden shadow-sm">
        <div v-if="loading" class="p-8 text-center text-muted-foreground">正在加载工单...</div>
        <div v-else-if="tickets.length === 0" class="p-12 text-center text-muted-foreground">当前筛选条件下没有匹配的工单。</div>

        <div v-else class="divide-y divide-border">
          <div v-for="t in tickets" :key="t.id" class="group">
            <div class="flex flex-col md:flex-row md:items-center justify-between p-4 hover:bg-accent/30 transition-colors cursor-pointer gap-4" @click="toggleExpand(t)">
              <div class="flex min-w-0 items-start md:items-center gap-4">
                <div class="w-10 h-10 rounded-full flex items-center justify-center font-bold flex-shrink-0" :class="t.status === 'resolved' || t.status === 'closed' ? 'bg-green-100 text-green-700 dark:bg-green-900/30 dark:text-green-400' : 'bg-orange-100 text-orange-700 dark:bg-orange-900/30 dark:text-orange-400'">
                  {{ t.status === 'resolved' || t.status === 'closed' ? '✓' : '!' }}
                </div>
                <div class="min-w-0 flex-1">
                  <div class="flex flex-wrap items-center gap-2 mb-1">
                    <span class="font-semibold text-foreground truncate max-w-[200px] md:max-w-md">{{ t.subject }}</span>
                    <span class="px-1.5 py-0.5 text-[10px] uppercase font-bold rounded flex-shrink-0" :class="statusClass(t.status)">{{ t.status }}</span>
                    <span class="px-1.5 py-0.5 text-[10px] uppercase font-bold rounded flex-shrink-0" :class="priorityClass(t.priority)">{{ t.priority || 'normal' }}</span>
                  </div>
                  <div class="text-xs text-muted-foreground mb-1">{{ t.username || '未知用户' }} · {{ t.type || 'other' }}</div>
                  <div class="text-xs text-muted-foreground line-clamp-1 break-all">{{ t.content }}</div>
                </div>
              </div>
              <div class="flex items-center gap-4 flex-shrink-0 ml-14 md:ml-0">
                <div class="text-left md:text-right">
                  <div class="text-sm font-medium">{{ formatDate(t.created_at) }}</div>
                  <div class="text-xs text-muted-foreground">更新于 {{ formatDate(t.updated_at) }}</div>
                </div>
              </div>
            </div>

            <transition name="slide">
              <div v-if="expandedTicket?.id === t.id" class="px-4 pb-4 md:px-14 bg-accent/10 border-t border-border overflow-hidden">
                <div class="mt-4 space-y-4">
                  <div class="bg-card border border-border p-4 rounded-md">
                    <div class="text-xs text-muted-foreground font-semibold uppercase tracking-wider mb-2">原始内容</div>
                    <div class="text-sm whitespace-pre-wrap leading-relaxed">{{ t.content }}</div>
                  </div>

                  <div class="grid gap-4 xl:grid-cols-2">
                    <div class="bg-card border border-border p-4 rounded-md shadow-sm space-y-4">
                      <div class="text-xs text-primary font-semibold uppercase tracking-wider">处理回复</div>
                      <div class="space-y-2">
                        <label class="text-sm font-medium">状态</label>
                        <select v-model="editForm.status" class="input w-full">
                          <option value="open">待处理</option>
                          <option value="processing">处理中</option>
                          <option value="pending">等待中</option>
                          <option value="resolved">已解决</option>
                          <option value="closed">已关闭</option>
                        </select>
                      </div>
                      <div class="space-y-2">
                        <label class="text-sm font-medium">优先级</label>
                        <select v-model="editForm.priority" class="input w-full">
                          <option value="low">低</option>
                          <option value="normal">普通</option>
                          <option value="high">高</option>
                          <option value="urgent">紧急</option>
                        </select>
                      </div>
                      <div class="space-y-2">
                        <label class="text-sm font-medium">管理员回复</label>
                        <textarea v-model="editForm.reply" rows="5" placeholder="写给用户的回复..." class="w-full px-3 py-3 text-sm bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-ring resize-y"></textarea>
                      </div>
                    </div>

                    <div class="bg-card border border-border p-4 rounded-md shadow-sm space-y-4">
                      <div class="text-xs text-muted-foreground font-semibold uppercase tracking-wider">内部处理</div>
                      <div class="space-y-2">
                        <label class="text-sm font-medium">内部备注</label>
                        <textarea v-model="editForm.internal_note" rows="8" placeholder="记录跟进、原因分析或下一步动作..." class="w-full px-3 py-3 text-sm bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-ring resize-y"></textarea>
                      </div>
                    </div>
                  </div>

                  <div class="flex justify-end gap-3">
                    <button @click.stop="deleteTicket(t.id)" :disabled="deletingId === t.id" class="px-4 py-2 text-sm border border-destructive/40 text-destructive rounded-md hover:bg-destructive/10 transition-colors">
                      {{ deletingId === t.id ? '删除中...' : '删除工单' }}
                    </button>
                    <button @click="expandedTicket = null" class="px-4 py-2 text-sm border border-border rounded-md hover:bg-accent transition-colors">关闭</button>
                    <button @click="saveTicket(t.id)" :disabled="saving" class="px-5 py-2 text-sm bg-primary text-primary-foreground font-medium rounded-md hover:bg-primary/90 transition-colors">保存工单</button>
                  </div>
                </div>
              </div>
            </transition>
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
const saving = ref(false)
const deletingId = ref('')
const tickets = ref([])
const expandedTicket = ref(null)

const defaultFilters = () => ({ q: '', status: '', priority: '' })
const filters = ref(defaultFilters())
const editForm = ref({ reply: '', status: 'open', priority: 'normal', internal_note: '' })

const activeFilterCount = computed(() => ['q', 'status', 'priority'].filter((key) => `${filters.value[key] || ''}`.trim() !== '').length)

function buildParams() {
  const params = {}
  if (filters.value.q) params.q = filters.value.q
  if (filters.value.status) params.status = filters.value.status
  if (filters.value.priority) params.priority = filters.value.priority
  return params
}

async function loadData() {
  try {
    loading.value = true
    const res = await adminAPI.getTickets(buildParams())
    tickets.value = res.data || []
  } catch {
    ui.toast('加载工单失败', 'error')
  } finally {
    loading.value = false
  }
}

function resetFilters() {
  filters.value = defaultFilters()
  loadData()
}

function toggleExpand(ticket) {
  if (expandedTicket.value?.id === ticket.id) {
    expandedTicket.value = null
    return
  }
  expandedTicket.value = ticket
  editForm.value = {
    reply: ticket.reply || '',
    status: ticket.status || 'open',
    priority: ticket.priority || 'normal',
    internal_note: ticket.internal_note || ''
  }
}

async function saveTicket(id) {
  if (saving.value) return
  saving.value = true
  try {
    await adminAPI.updateTicket(id, editForm.value)
    ui.toast('工单已更新', 'success')
    expandedTicket.value = null
    await loadData()
  } catch (e) {
    ui.toast(e.response?.data?.error || '保存工单失败', 'error')
  } finally {
    saving.value = false
  }
}

async function deleteTicket(id) {
  if (deletingId.value) return
  if (!window.confirm('确定删除这个工单吗？删除后不可恢复。')) return
  deletingId.value = id
  try {
    await adminAPI.deleteTicket(id)
    ui.toast('工单已删除', 'success')
    expandedTicket.value = null
    await loadData()
  } catch (e) {
    ui.toast(e.response?.data?.error || '删除工单失败', 'error')
  } finally {
    deletingId.value = ''
  }
}

function formatDate(isoStr) {
  if (!isoStr) return '-'
  return new Date(isoStr).toLocaleString()
}

function statusClass(status = '') {
  if (status === 'resolved' || status === 'closed') return 'text-green-700 bg-green-100 dark:text-green-400 dark:bg-green-900/30'
  if (status === 'pending') return 'text-amber-700 bg-amber-100 dark:text-amber-400 dark:bg-amber-900/30'
  if (status === 'processing') return 'text-violet-700 bg-violet-100 dark:text-violet-400 dark:bg-violet-900/30'
  return 'text-red-700 bg-red-100 dark:text-red-400 dark:bg-red-900/30'
}

function priorityClass(priority = 'normal') {
  if (priority === 'urgent') return 'text-red-700 bg-red-100 dark:text-red-400 dark:bg-red-900/30'
  if (priority === 'high') return 'text-orange-700 bg-orange-100 dark:text-orange-400 dark:bg-orange-900/30'
  if (priority === 'low') return 'text-slate-700 bg-slate-100 dark:text-slate-400 dark:bg-slate-900/30'
  return 'text-violet-700 bg-violet-100 dark:text-violet-400 dark:bg-violet-900/30'
}

onMounted(loadData)
</script>

<style scoped>
.slide-enter-active,
.slide-leave-active {
  transition: all 0.25s ease-in-out;
  max-height: 1200px;
}
.slide-enter-from,
.slide-leave-to {
  max-height: 0;
  opacity: 0;
}
</style>
