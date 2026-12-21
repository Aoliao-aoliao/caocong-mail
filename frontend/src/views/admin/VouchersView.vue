<template>
  <div class="flex-1 flex flex-col h-full">
    <div class="border-b border-border px-4 md:px-6 py-4 flex items-center justify-between">
      <h1 class="text-xl font-semibold">兑换码管理</h1>
      <button @click="openCreate()" class="px-3 py-2 bg-primary text-primary-foreground rounded-md hover:opacity-90 text-sm">+ 生成兑换码</button>
    </div>

    <div class="flex-1 overflow-y-auto p-4 md:p-6 space-y-6">
      <div class="max-w-5xl mx-auto space-y-3">
        <p class="text-sm text-muted-foreground">兑换码用于免支付发放个人 Pro 套餐资格，可设置使用次数与有效期限制。</p>
        <div class="flex flex-wrap gap-2">
          <input v-model.trim="query" @keyup.enter="load" placeholder="搜索兑换码 / 备注"
            class="flex-1 min-w-48 px-3 py-2 border border-input rounded-md bg-background text-sm" />
          <button @click="load" class="px-4 py-2 bg-primary text-primary-foreground rounded-md text-sm">搜索</button>
        </div>

        <div class="bg-card border border-border rounded-lg overflow-hidden">
          <table class="w-full text-sm">
            <thead class="text-muted-foreground bg-muted/40">
              <tr class="text-left">
                <th class="px-3 py-2">兑换码</th><th class="px-3 py-2">套餐</th><th class="px-3 py-2">时长</th>
                <th class="px-3 py-2">使用情况</th><th class="px-3 py-2">有效期</th><th class="px-3 py-2">备注</th>
                <th class="px-3 py-2">状态</th><th class="px-3 py-2"></th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="v in vouchers" :key="v.id" class="border-t border-border/50">
                <td class="px-3 py-2">
                  <code class="font-mono text-xs">{{ v.code }}</code>
                  <button @click="copyCode(v.code)" class="ml-1 text-xs text-muted-foreground hover:text-foreground align-middle" title="复制">⧉</button>
                </td>
                <td class="px-3 py-2">{{ v.plan_name || '—' }}</td>
                <td class="px-3 py-2">{{ v.period_days }} 天</td>
                <td class="px-3 py-2">{{ v.used_count }} / {{ v.max_uses }}</td>
                <td class="px-3 py-2 text-xs">{{ v.expires_at ? fmtDate(v.expires_at) : '永久' }}</td>
                <td class="px-3 py-2 text-xs text-muted-foreground">{{ v.note || '—' }}</td>
                <td class="px-3 py-2">
                  <span :class="['text-xs px-2 py-0.5 rounded-full', statusClass(v)]">{{ statusLabel(v) }}</span>
                </td>
                <td class="px-3 py-2 text-right whitespace-nowrap space-x-2">
                  <button @click="toggleActive(v)" class="text-xs hover:underline">{{ v.is_active ? '停用' : '启用' }}</button>
                  <button @click="remove(v)" class="text-xs text-destructive hover:underline">删除</button>
                </td>
              </tr>
              <tr v-if="vouchers.length === 0"><td colspan="8" class="px-3 py-6 text-center text-muted-foreground">{{ query ? '没有匹配的兑换码' : '还没有兑换码' }}</td></tr>
            </tbody>
          </table>
        </div>
      </div>
    </div>

    <!-- Create modal -->
    <div v-if="modal.open" class="fixed inset-0 bg-black/40 flex items-center justify-center z-50 p-4" @click.self="modal.open = false">
      <div class="bg-card border border-border rounded-lg p-6 w-full max-w-lg space-y-3 max-h-[90vh] overflow-y-auto">
        <h3 class="text-lg font-semibold">生成兑换码</h3>
        <div class="grid gap-3 md:grid-cols-2">
          <label class="text-sm md:col-span-2">套餐
            <select v-model="modal.form.plan_id" @change="onPlanChange" class="mt-1 w-full px-3 py-2 border border-input rounded-md bg-background">
              <option value="" disabled>选择个人 Pro 套餐</option>
              <option v-for="p in personalPlans" :key="p.id" :value="p.id">{{ p.name }}</option>
            </select>
          </label>
          <label class="text-sm">授予天数<input v-model.number="modal.form.period_days" type="number" min="1" class="mt-1 w-full px-3 py-2 border border-input rounded-md bg-background" /></label>
          <label class="text-sm">生成数量<input v-model.number="modal.form.quantity" type="number" min="1" max="200" class="mt-1 w-full px-3 py-2 border border-input rounded-md bg-background" /></label>
          <label class="text-sm">每码可用次数<input v-model.number="modal.form.max_uses" type="number" min="1" class="mt-1 w-full px-3 py-2 border border-input rounded-md bg-background" /><span class="text-xs text-muted-foreground">多人共用同一个码时可 &gt; 1</span></label>
          <label class="text-sm">过期时间<input v-model="modal.form.expires_at" type="datetime-local" class="mt-1 w-full px-3 py-2 border border-input rounded-md bg-background" /><span class="text-xs text-muted-foreground">留空为永久有效</span></label>
          <label class="text-sm md:col-span-2">备注<input v-model.trim="modal.form.note" class="mt-1 w-full px-3 py-2 border border-input rounded-md bg-background" placeholder="例如：活动名称" /></label>
        </div>
        <div class="flex justify-end gap-2 pt-2">
          <button @click="modal.open = false" class="px-4 py-2 border border-border rounded-md">取消</button>
          <button @click="save" :disabled="!modal.form.plan_id || busy" class="px-4 py-2 bg-primary text-primary-foreground rounded-md disabled:opacity-50">生成</button>
        </div>
      </div>
    </div>

    <!-- Result modal -->
    <div v-if="result.open" class="fixed inset-0 bg-black/40 flex items-center justify-center z-50 p-4" @click.self="result.open = false">
      <div class="bg-card border border-border rounded-lg p-6 w-full max-w-lg space-y-3 max-h-[90vh] overflow-y-auto">
        <h3 class="text-lg font-semibold">已生成 {{ result.codes.length }} 个兑换码</h3>
        <textarea readonly class="w-full h-40 px-3 py-2 border border-input rounded-md bg-background font-mono text-xs" :value="result.codes.join('\n')"></textarea>
        <div class="flex justify-end gap-2 pt-2">
          <button @click="copyAll" class="px-4 py-2 border border-border rounded-md text-sm">复制全部</button>
          <button @click="result.open = false" class="px-4 py-2 bg-primary text-primary-foreground rounded-md text-sm">关闭</button>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import { adminPlanAPI, adminVoucherAPI } from '@/api'
import { useUIStore } from '@/stores/ui'

const ui = useUIStore()
const vouchers = ref([])
const plans = ref([])
const query = ref('')
const busy = ref(false)

const personalPlans = computed(() => plans.value.filter((p) => p.scope === 'personal'))

function fmtDate(d) { return new Date(d).toLocaleString() }

function statusLabel(v) {
  if (!v.is_active) return '已停用'
  if (v.expires_at && new Date(v.expires_at) < new Date()) return '已过期'
  if (v.used_count >= v.max_uses) return '已用完'
  return '可用'
}
function statusClass(v) {
  const label = statusLabel(v)
  return label === '可用'
    ? 'bg-green-500/15 text-green-600 dark:text-green-400'
    : 'bg-muted text-muted-foreground'
}

function copyCode(code) {
  navigator.clipboard?.writeText(code)
  ui.success('已复制')
}

async function load() {
  try { vouchers.value = (await adminVoucherAPI.list({ q: query.value || undefined })).data || [] }
  catch { ui.error('加载兑换码失败') }
}

async function loadPlans() {
  try { plans.value = (await adminPlanAPI.list({ scope: 'personal' })).data || [] }
  catch { /* ignore */ }
}

function emptyForm() {
  return { plan_id: '', period_days: 365, quantity: 1, max_uses: 1, expires_at: '', note: '' }
}
const modal = reactive({ open: false, form: emptyForm() })
const result = reactive({ open: false, codes: [] })

function openCreate() {
  modal.form = emptyForm()
  if (personalPlans.value.length) modal.form.plan_id = personalPlans.value[0].id
  onPlanChange()
  modal.open = true
}

function onPlanChange() {
  const p = personalPlans.value.find((x) => x.id === modal.form.plan_id)
  if (p) modal.form.period_days = p.period_days
}

async function save() {
  busy.value = true
  try {
    const payload = { ...modal.form }
    payload.expires_at = payload.expires_at ? new Date(payload.expires_at).toISOString() : null
    const { data } = await adminVoucherAPI.create(payload)
    modal.open = false
    result.codes = (data || []).map((v) => v.code)
    result.open = true
    await load()
  } catch (e) { ui.error(e.response?.data?.error || e.response?.data || '生成失败') } finally { busy.value = false }
}

function copyAll() {
  navigator.clipboard?.writeText(result.codes.join('\n'))
  ui.success('已复制')
}

function toggleActive(v) {
  busy.value = true
  adminVoucherAPI.update(v.id, { is_active: !v.is_active })
    .then(() => load())
    .catch(() => ui.error('操作失败'))
    .finally(() => { busy.value = false })
}

function remove(v) {
  ui.showConfirm('删除兑换码', `确定删除「${v.code}」？已被使用的兑换码将改为停用而不会删除，以保留兑换记录。`, async () => {
    busy.value = true
    try { await adminVoucherAPI.remove(v.id); await load() } catch { ui.error('删除失败') } finally { busy.value = false }
  })
}

onMounted(async () => {
  await loadPlans()
  await load()
})
</script>
