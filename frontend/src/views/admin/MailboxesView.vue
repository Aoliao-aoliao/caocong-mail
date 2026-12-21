<template>
  <div class="flex-1 overflow-y-auto p-4 md:p-6 lg:p-8">
    <div class="max-w-6xl mx-auto space-y-6">
      <div class="flex flex-col md:flex-row md:items-center justify-between gap-4">
        <div>
          <h1 class="text-2xl font-bold tracking-tight">邮箱管理</h1>
          <p class="text-sm text-muted-foreground mt-1">统一搜索平台内所有邮箱，并直接调整投递相关设置。</p>
        </div>
        <div class="flex items-center gap-2">
          <div class="relative">
            <svg class="absolute left-2.5 top-2.5 h-4 w-4 text-muted-foreground" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M21 21l-6-6m2-5a7 7 0 11-14 0 7 7 0 0114 0z"/></svg>
            <input v-model="searchQuery" @keyup.enter="loadData" type="text" placeholder="搜索邮箱地址或所属用户..." class="pl-9 pr-4 py-2 text-sm bg-background border border-input rounded-md focus:ring-1 focus:ring-primary focus:outline-none w-full md:w-72">
          </div>
          <button @click="loadData" class="btn btn-outline btn-sm">刷新</button>
        </div>
      </div>

      <div class="bg-card border border-border rounded-lg overflow-hidden shadow-sm">
        <div v-if="loading" class="p-12 text-center text-muted-foreground flex flex-col justify-center items-center gap-3">
          <svg class="animate-spin h-6 w-6 text-primary" xmlns="http://www.w3.org/2000/svg" fill="none" viewBox="0 0 24 24"><circle class="opacity-25" cx="12" cy="12" r="10" stroke="currentColor" stroke-width="4"></circle><path class="opacity-75" fill="currentColor" d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4zm2 5.291A7.962 7.962 0 014 12H0c0 3.042 1.135 5.824 3 7.938l3-2.647z"></path></svg>
          <span class="text-sm">正在加载邮箱列表...</span>
        </div>

        <div v-else-if="mailboxes.length === 0" class="p-12 text-center text-muted-foreground">
          当前筛选条件下没有匹配的邮箱。
        </div>

        <div v-else class="divide-y divide-border">
          <div v-for="mb in mailboxes" :key="mb.id" class="group">
            <div class="flex items-center justify-between p-4 hover:bg-accent/30 transition-colors cursor-pointer" @click="toggleExpand(mb)">
              <div class="flex min-w-0 items-center gap-4">
                <div class="w-10 h-10 rounded-lg border border-border bg-accent/50 flex items-center justify-center text-primary font-bold flex-shrink-0">@</div>
                <div class="min-w-0 flex-1">
                  <div class="flex items-center gap-2 mb-1 flex-wrap">
                    <span class="font-semibold text-foreground truncate">{{ mb.address }}</span>
                    <span v-if="mb.is_archived" class="px-1.5 py-0.5 text-[10px] uppercase font-bold text-amber-700 bg-amber-100 dark:text-amber-400 dark:bg-amber-900/30 rounded">已归档</span>
                    <span v-if="mb.protocolEnabled" class="px-1.5 py-0.5 text-[10px] uppercase font-bold text-green-700 bg-green-100 dark:text-green-400 dark:bg-green-900/30 rounded">协议已开</span>
                    <span v-else class="px-1.5 py-0.5 text-[10px] uppercase font-bold text-gray-700 bg-gray-100 dark:text-gray-400 dark:bg-gray-800 rounded">协议已关</span>
                  </div>
                  <div class="text-xs text-muted-foreground truncate">
                    用户 <button v-if="mb.username" @click.stop="goToUser(mb.username)" class="text-primary hover:underline font-medium" title="查看该用户">{{ mb.username }}</button><span v-else>-</span> · 邮件 {{ mb.mail_count }} 封 · 已用 {{ formatBytes(mb.used_bytes) }}
                  </div>
                </div>
              </div>
              <div class="flex items-center gap-4 flex-shrink-0">
                <div class="hidden md:block text-right">
                  <div class="text-xs text-muted-foreground mb-0.5">创建时间</div>
                  <div class="text-sm font-medium pr-2">{{ formatDate(mb.created_at) }}</div>
                </div>
                <button class="w-8 h-8 rounded hover:bg-accent flex items-center justify-center transition-transform duration-300">
                  <svg :class="{'rotate-180': expandedMailbox?.id === mb.id}" class="w-4 h-4 text-muted-foreground transition-transform" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2"><path stroke-linecap="round" stroke-linejoin="round" d="M19 9l-7 7-7-7"/></svg>
                </button>
              </div>
            </div>

            <transition name="slide">
              <div v-if="expandedMailbox?.id === mb.id" class="px-4 pb-4 md:px-14 bg-accent/5 border-t border-border overflow-hidden">
                <div class="mt-4 bg-card border border-border p-5 rounded-md space-y-6 shadow-sm">
                  <div class="grid grid-cols-1 lg:grid-cols-2 gap-8">
                    <div class="space-y-4">
                      <div>
                        <label class="block text-xs text-muted-foreground mb-1.5">显示名称</label>
                        <input v-model="editForm.display_name" type="text" class="w-full px-3 py-2 text-sm bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-ring">
                      </div>
                      <div>
                        <label class="block text-xs text-muted-foreground mb-1.5">转发到</label>
                        <input v-model="editForm.forward_to" type="text" placeholder="可选的外部邮箱地址" class="w-full px-3 py-2 text-sm bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-ring">
                      </div>
                      <div class="grid grid-cols-1 sm:grid-cols-3 gap-3">
                        <label class="flex items-center justify-between p-3 rounded border border-border hover:bg-accent/50 cursor-pointer">
                          <span class="text-sm font-medium">接收邮件</span>
                          <input v-model="editForm.receiveEnabled" type="checkbox" class="w-4 h-4 rounded border-input text-primary focus:ring-primary">
                        </label>
                        <label class="flex items-center justify-between p-3 rounded border border-border hover:bg-accent/50 cursor-pointer">
                          <span class="text-sm font-medium">协议访问</span>
                          <input v-model="editForm.protocolEnabled" type="checkbox" class="w-4 h-4 rounded border-input text-primary focus:ring-primary">
                        </label>
                        <label class="flex items-center justify-between p-3 rounded border border-border hover:bg-accent/50 cursor-pointer">
                          <span class="text-sm font-medium">归档</span>
                          <input v-model="editForm.is_archived" type="checkbox" class="w-4 h-4 rounded border-input text-primary focus:ring-primary">
                        </label>
                      </div>
                    </div>

                    <div class="bg-background rounded border border-border p-4 space-y-3">
                      <h3 class="text-sm font-medium text-muted-foreground">邮箱概况</h3>
                      <div class="grid grid-cols-2 gap-3 text-sm">
                        <div>
                          <div class="text-xs text-muted-foreground mb-1">所属用户</div>
                          <div class="font-medium"><button v-if="expandedMailbox.username" @click="goToUser(expandedMailbox.username)" class="text-primary hover:underline" title="查看该用户">{{ expandedMailbox.username }}</button><span v-else>-</span></div>
                        </div>
                        <div>
                          <div class="text-xs text-muted-foreground mb-1">域名</div>
                          <div class="font-medium">{{ expandedMailbox.domain }}</div>
                        </div>
                        <div>
                          <div class="text-xs text-muted-foreground mb-1">本地部分</div>
                          <div class="font-medium">{{ expandedMailbox.local_part }}</div>
                        </div>
                        <div>
                          <div class="text-xs text-muted-foreground mb-1">邮件数量</div>
                          <div class="font-medium">{{ expandedMailbox.mail_count }}</div>
                        </div>
                      </div>
                      <div class="flex justify-between text-xs"><span class="text-muted-foreground">已用存储</span><span class="font-mono">{{ formatBytes(expandedMailbox.used_bytes) }}</span></div>
                    </div>
                  </div>

                  <div class="pt-4 border-t border-border flex justify-end gap-3">
                    <button @click="expandedMailbox = null" class="px-4 py-2 text-sm border border-border rounded-md hover:bg-accent transition-colors">关闭</button>
                    <button @click="saveMailbox(expandedMailbox.id)" :disabled="saving" class="px-5 py-2 text-sm bg-primary text-primary-foreground font-medium rounded-md hover:bg-primary/90 transition-colors flex items-center gap-2 shadow-sm">
                      <svg v-if="saving" class="animate-spin h-3.5 w-3.5 text-white" fill="none" viewBox="0 0 24 24"><circle class="opacity-25" cx="12" cy="12" r="10" stroke="currentColor" stroke-width="4"></circle><path class="opacity-75" fill="currentColor" d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4zm2 5.291A7.962 7.962 0 014 12H0c0 3.042 1.135 5.824 3 7.938l3-2.647z"></path></svg>
                      保存修改
                    </button>
                  </div>
                </div>
              </div>
            </transition>
          </div>
        </div>

        <div v-if="totalPages > 1" class="border-t border-border p-3 flex justify-center items-center gap-4 bg-card">
          <button @click="prevPage" :disabled="page <= 1" class="p-1 rounded hover:bg-accent disabled:opacity-50 transition-colors"><svg class="w-5 h-5 text-muted-foreground" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M15 19l-7-7 7-7"/></svg></button>
          <span class="text-sm text-muted-foreground font-mono">{{ page }} / {{ totalPages }}</span>
          <button @click="nextPage" :disabled="page >= totalPages" class="p-1 rounded hover:bg-accent disabled:opacity-50 transition-colors"><svg class="w-5 h-5 text-muted-foreground" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M9 5l7 7-7 7"/></svg></button>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { adminAPI } from '@/api'
import { useUIStore } from '@/stores/ui'

const ui = useUIStore()
const router = useRouter()

const goToUser = (username) => {
  if (!username) return
  router.push({ name: 'AdminUsers', query: { q: username } })
}

const loading = ref(true)
const saving = ref(false)
const searchQuery = ref('')
const mailboxes = ref([])
const expandedMailbox = ref(null)
const editForm = ref({ display_name: '', forward_to: '', protocolEnabled: true, receiveEnabled: true, is_archived: false })
const page = ref(1)
const pageSize = 25
const total = ref(0)

const totalPages = computed(() => Math.max(1, Math.ceil(total.value / pageSize)))

function formatDate(value) {
  if (!value) return '-'
  return new Date(value).toLocaleString()
}

function formatBytes(bytes) {
  if (!bytes) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB']
  let size = bytes
  let i = 0
  while (size >= 1024 && i < units.length - 1) {
    size /= 1024
    i += 1
  }
  return `${size.toFixed(i === 0 ? 0 : 1)} ${units[i]}`
}

async function loadData() {
  loading.value = true
  try {
    const { data } = await adminAPI.getMailboxes({ q: searchQuery.value, limit: pageSize, offset: (page.value - 1) * pageSize })
    mailboxes.value = data?.mailboxes || []
    total.value = data?.total || 0
  } catch (err) {
    ui.toast('加载邮箱列表失败', 'error')
  } finally {
    loading.value = false
  }
}

function toggleExpand(mailbox) {
  if (expandedMailbox.value?.id === mailbox.id) {
    expandedMailbox.value = null
    return
  }
  expandedMailbox.value = mailbox
  editForm.value = {
    display_name: mailbox.display_name || '',
    forward_to: mailbox.forward_to || '',
    protocolEnabled: mailbox.protocolEnabled ?? true,
    receiveEnabled: mailbox.receiveEnabled ?? true,
    is_archived: mailbox.is_archived ?? false,
  }
}

async function saveMailbox(id) {
  saving.value = true
  try {
    await adminAPI.updateMailbox(id, { ...editForm.value })
    ui.toast('邮箱已更新', 'success')
    await loadData()
    expandedMailbox.value = null
  } catch (err) {
    ui.toast(err.response?.data?.error || '更新邮箱失败', 'error')
  } finally {
    saving.value = false
  }
}

function prevPage() {
  if (page.value <= 1) return
  page.value -= 1
  loadData()
}

function nextPage() {
  if (page.value >= totalPages.value) return
  page.value += 1
  loadData()
}

onMounted(loadData)
</script>

<style scoped>
.slide-enter-active,
.slide-leave-active {
  transition: all 0.2s ease;
}
.slide-enter-from,
.slide-leave-to {
  opacity: 0;
  transform: translateY(-6px);
}
</style>
