<template>
  <div class="p-4 md:p-6">
    <div class="mb-5 flex flex-wrap items-center justify-between gap-3">
      <div>
        <h1 class="text-xl font-semibold">系统公告</h1>
        <p class="mt-1 text-sm text-muted-foreground">
          公告会出现在用户右上角的通知里。可以发布多条，也可以只投放给某个企业。
        </p>
      </div>
      <button type="button" class="btn btn-primary px-4" @click="openCreate">新建公告</button>
    </div>

    <div v-if="loading" class="rounded-lg border border-border bg-card p-10 text-center text-sm text-muted-foreground">
      加载中...
    </div>

    <div v-else-if="!list.length" class="rounded-lg border border-border bg-card p-12 text-center">
      <p class="text-sm text-muted-foreground">还没有公告，点击「新建公告」发布第一条。</p>
    </div>

    <div v-else class="overflow-hidden rounded-lg border border-border bg-card">
      <table class="w-full text-sm">
        <thead class="bg-accent/30 text-left text-xs text-muted-foreground">
          <tr>
            <th class="px-4 py-2.5 font-medium">标题</th>
            <th class="px-4 py-2.5 font-medium">投放范围</th>
            <th class="px-4 py-2.5 font-medium">状态</th>
            <th class="px-4 py-2.5 font-medium">已读</th>
            <th class="px-4 py-2.5 font-medium">创建时间</th>
            <th class="px-4 py-2.5 text-right font-medium">操作</th>
          </tr>
        </thead>
        <tbody class="divide-y divide-border">
          <tr v-for="a in list" :key="a.id" class="hover:bg-accent/20">
            <td class="px-4 py-3">
              <div class="font-medium">{{ a.title }}</div>
              <div class="mt-0.5 line-clamp-1 text-xs text-muted-foreground">{{ a.body }}</div>
            </td>
            <td class="px-4 py-3 text-muted-foreground">
              <span v-if="a.audience !== 'orgs'">{{ audienceLabel(a.audience) }}</span>
              <span v-else :title="(a.orgNames || []).join('、')">
                {{ (a.orgNames || []).slice(0, 2).join('、') || '指定企业' }}
                <span v-if="(a.orgNames || []).length > 2">等 {{ a.orgNames.length }} 家企业</span>
              </span>
            </td>
            <td class="px-4 py-3">
              <span :class="['rounded px-2 py-0.5 text-xs',
                             a.isPublished ? 'bg-emerald-500/10 text-emerald-600 dark:text-emerald-400'
                                           : 'bg-accent text-muted-foreground']">
                {{ a.isPublished ? '已发布' : '草稿' }}
              </span>
            </td>
            <td class="px-4 py-3 text-muted-foreground">{{ a.readCount }}</td>
            <td class="px-4 py-3 text-xs text-muted-foreground">{{ when(a.createdAt) }}</td>
            <td class="px-4 py-3">
              <div class="flex justify-end gap-2">
                <button type="button" class="text-xs text-primary hover:underline" @click="openEdit(a)">编辑</button>
                <button type="button" class="text-xs text-destructive hover:underline" @click="remove(a)">删除</button>
              </div>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <!-- 新建 / 编辑 -->
    <div v-if="editing" class="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4" @click.self="editing = null">
      <div class="flex max-h-[90vh] w-full max-w-lg flex-col rounded-lg border border-border bg-card shadow-xl">
        <div class="flex-shrink-0 border-b border-border px-5 py-3">
          <h2 class="text-base font-semibold">{{ editing.id ? '编辑公告' : '新建公告' }}</h2>
        </div>

        <!-- The audience picker makes this form tall; scroll the body so the
             footer buttons stay reachable on short screens. -->
        <div class="min-h-0 flex-1 space-y-4 overflow-y-auto p-5">
          <div>
            <label class="mb-1.5 block text-sm font-medium">标题</label>
            <input v-model="editing.title" type="text" maxlength="200" placeholder="例如：计划维护通知"
                   class="w-full rounded-md border border-input bg-background px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-ring" />
          </div>

          <div>
            <label class="mb-1.5 block text-sm font-medium">内容</label>
            <textarea v-model="editing.body" rows="6" placeholder="支持 Markdown"
                      class="w-full resize-y rounded-md border border-input bg-background px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-ring"></textarea>
          </div>

          <div>
            <label class="mb-1.5 block text-sm font-medium">投放范围</label>
            <div class="space-y-2">
              <label v-for="opt in audienceOptions" :key="opt.value"
                     class="flex cursor-pointer items-start gap-2.5 rounded-md border border-input p-2.5 text-sm hover:bg-accent/30">
                <input v-model="editing.audience" type="radio" :value="opt.value" class="mt-0.5" />
                <span>
                  <span class="block font-medium">{{ opt.label }}</span>
                  <span class="block text-xs text-muted-foreground">{{ opt.hint }}</span>
                </span>
              </label>
            </div>

            <div v-if="editing.audience === 'orgs'" class="mt-3">
              <div class="mb-1.5 flex items-center justify-between">
                <span class="text-sm font-medium">选择企业（可多选）</span>
                <span class="text-xs text-muted-foreground">已选 {{ editing.orgIds.length }} 个</span>
              </div>
              <input v-model="orgFilter" type="text" placeholder="搜索企业名称"
                     class="mb-2 w-full rounded-md border border-input bg-background px-3 py-1.5 text-sm focus:outline-none focus:ring-2 focus:ring-ring" />
              <div class="max-h-40 overflow-y-auto rounded-md border border-input">
                <p v-if="!filteredOrgs.length" class="px-3 py-3 text-xs text-muted-foreground">
                  {{ orgs.length ? '没有匹配的企业' : '暂无企业' }}
                </p>
                <label v-for="o in filteredOrgs" :key="o.id"
                       class="flex cursor-pointer items-center gap-2 px-3 py-2 text-sm hover:bg-accent/30">
                  <input v-model="editing.orgIds" type="checkbox" :value="o.id" class="rounded border-input" />
                  <span class="truncate">{{ o.name }}</span>
                </label>
              </div>
            </div>
          </div>

          <label class="flex items-center gap-2 text-sm">
            <input v-model="editing.isPublished" type="checkbox" class="rounded border-input" />
            <span>立即发布</span>
          </label>
          <p class="text-xs text-muted-foreground">草稿不会出现在用户的通知里，可以先写好再发布。</p>
        </div>

        <div class="flex flex-shrink-0 justify-end gap-2 border-t border-border px-5 py-3">
          <button type="button" class="btn btn-secondary px-4" @click="editing = null">取消</button>
          <button type="button" class="btn btn-primary px-4" :disabled="saving" @click="save">
            {{ saving ? '保存中...' : '保存' }}
          </button>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup>
import { ref, computed, onMounted } from 'vue'
import { announcementAPI, adminPlanAPI } from '@/api'
import { useUIStore } from '@/stores/ui'

const ui = useUIStore()
const list = ref([])
const orgs = ref([])
const loading = ref(true)
const saving = ref(false)
const editing = ref(null)
const orgFilter = ref('')

const audienceOptions = [
  { value: 'all', label: '所有用户', hint: '平台上的每一个用户都会收到。' },
  { value: 'personal', label: '非企业用户', hint: '只发给不属于任何企业的个人用户。' },
  { value: 'orgs', label: '指定企业用户', hint: '只发给所选企业的在职成员，可多选。' }
]

const filteredOrgs = computed(() => {
  const q = orgFilter.value.trim().toLowerCase()
  if (!q) return orgs.value
  return orgs.value.filter((o) => (o.name || '').toLowerCase().includes(q))
})

function audienceLabel(a) {
  return audienceOptions.find((o) => o.value === a)?.label || '所有用户'
}

async function load() {
  loading.value = true
  try {
    const res = await announcementAPI.list()
    list.value = res.data?.announcements ?? []
  } catch (e) {
    ui.error(e.response?.data?.error || '加载公告失败')
  } finally {
    loading.value = false
  }
}

async function loadOrgs() {
  // Org targeting is optional, so a failure here must not block the page.
  try {
    const res = await adminPlanAPI.listOrgs({ per_page: 200 })
    orgs.value = res.data?.items ?? []
  } catch {
    orgs.value = []
  }
}

function openCreate() {
  orgFilter.value = ''
  editing.value = { id: '', title: '', body: '', audience: 'all', orgIds: [], isPublished: true }
}

function openEdit(a) {
  orgFilter.value = ''
  editing.value = {
    id: a.id,
    title: a.title,
    body: a.body,
    audience: a.audience || 'all',
    orgIds: [...(a.orgIds || [])],
    isPublished: a.isPublished
  }
}

async function save() {
  const payload = {
    title: (editing.value.title || '').trim(),
    body: editing.value.body || '',
    audience: editing.value.audience,
    orgIds: editing.value.audience === 'orgs' ? editing.value.orgIds : [],
    isPublished: !!editing.value.isPublished
  }
  if (!payload.title) {
    ui.error('标题不能为空')
    return
  }
  if (payload.audience === 'orgs' && !payload.orgIds.length) {
    ui.error('请至少选择一个企业')
    return
  }
  saving.value = true
  try {
    if (editing.value.id) {
      await announcementAPI.update(editing.value.id, payload)
    } else {
      await announcementAPI.create(payload)
    }
    editing.value = null
    ui.success('已保存')
    await load()
  } catch (e) {
    ui.error(e.response?.data?.error || '保存失败')
  } finally {
    saving.value = false
  }
}

function remove(a) {
  ui.showConfirm('删除公告', `确定删除「${a.title}」吗？已读记录会一并删除。`, async () => {
    try {
      await announcementAPI.remove(a.id)
      ui.success('已删除')
      await load()
    } catch (e) {
      ui.error(e.response?.data?.error || '删除失败')
    }
  })
}

function when(value) {
  return new Date(value).toLocaleString('zh-CN', { hour12: false })
}

onMounted(() => {
  load()
  loadOrgs()
})
</script>
