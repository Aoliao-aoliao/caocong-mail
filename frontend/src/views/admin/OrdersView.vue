<template>
  <div class="flex-1 flex flex-col h-full">
    <div class="border-b border-border px-4 md:px-6 py-4">
      <h1 class="text-xl font-semibold">订单管理</h1>
    </div>

    <div class="flex-1 overflow-y-auto p-4 md:p-6 space-y-4">
      <div class="max-w-6xl mx-auto space-y-4">
        <div class="flex flex-wrap gap-2">
          <input v-model.trim="query" @keyup.enter="doSearch" placeholder="搜索订单号 / 用户名 / 组织 / 流水号"
            class="flex-1 min-w-56 px-3 py-2 border border-input rounded-md bg-background text-sm" />
          <select v-model="statusFilter" @change="doSearch" class="px-3 py-2 border border-input rounded-md bg-background text-sm">
            <option value="">全部状态</option>
            <option value="pending">待支付</option>
            <option value="completed">已支付</option>
            <option value="cancelled">已取消</option>
            <option value="failed">失败</option>
            <option value="expired">已过期</option>
          </select>
          <select v-model="kindFilter" @change="doSearch" class="px-3 py-2 border border-input rounded-md bg-background text-sm">
            <option value="">全部类型</option>
            <option value="plan">套餐购买</option>
            <option value="wallet_topup">能量充值</option>
          </select>
          <button @click="doSearch" class="px-4 py-2 bg-primary text-primary-foreground rounded-md text-sm">搜索</button>
        </div>

        <div class="bg-card border border-border rounded-lg overflow-hidden">
          <table class="w-full text-sm">
            <thead class="text-muted-foreground bg-muted/40">
              <tr class="text-left">
                <th class="px-3 py-2">订单号</th><th class="px-3 py-2">类型</th><th class="px-3 py-2">买家</th>
                <th class="px-3 py-2">内容</th><th class="px-3 py-2">金额</th><th class="px-3 py-2">支付方式</th>
                <th class="px-3 py-2">状态</th><th class="px-3 py-2">创建时间</th><th class="px-3 py-2"></th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="o in orders" :key="o.order_id" class="border-t border-border/50">
                <td class="px-3 py-2 font-mono text-xs">{{ o.order_id }}</td>
                <td class="px-3 py-2">{{ o.kind === 'wallet_topup' ? '能量充值' : '套餐购买' }}</td>
                <td class="px-3 py-2">{{ o.username || o.org_name || '—' }}</td>
                <td class="px-3 py-2">{{ o.kind === 'wallet_topup' ? '—' : (o.plan_name || '—') }}</td>
                <td class="px-3 py-2">{{ amountLabel(o) }}</td>
                <td class="px-3 py-2">{{ providerLabel(o.provider) }}</td>
                <td class="px-3 py-2">
                  <span :class="['text-xs px-2 py-0.5 rounded-full', statusClass(o.status)]">{{ statusLabel(o.status) }}</span>
                </td>
                <td class="px-3 py-2 text-xs text-muted-foreground whitespace-nowrap">{{ fmtDate(o.created_at) }}</td>
                <td class="px-3 py-2 text-right whitespace-nowrap space-x-2">
                  <button @click="openDetail(o)" class="text-xs hover:underline">详情</button>
                  <button v-if="o.status !== 'completed' && o.status !== 'cancelled'" @click="markPaid(o)" class="text-xs text-primary hover:underline">标记已支付</button>
                </td>
              </tr>
              <tr v-if="orders.length === 0"><td colspan="9" class="px-3 py-6 text-center text-muted-foreground">没有匹配的订单</td></tr>
            </tbody>
          </table>
        </div>

        <div v-if="totalPages > 1" class="flex justify-center items-center gap-4 py-2">
          <button @click="prevPage" :disabled="page <= 1" class="p-1 rounded hover:bg-accent disabled:opacity-50 transition-colors">
            <svg class="w-5 h-5 text-muted-foreground" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M15 19l-7-7 7-7"/></svg>
          </button>
          <span class="text-sm text-muted-foreground font-mono">{{ page }} / {{ totalPages }}</span>
          <button @click="nextPage" :disabled="page >= totalPages" class="p-1 rounded hover:bg-accent disabled:opacity-50 transition-colors">
            <svg class="w-5 h-5 text-muted-foreground" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M9 5l7 7-7 7"/></svg>
          </button>
        </div>
      </div>
    </div>

    <!-- Detail modal -->
    <div v-if="detail.open" class="fixed inset-0 bg-black/40 flex items-center justify-center z-50 p-4" @click.self="detail.open = false">
      <div class="bg-card border border-border rounded-lg p-6 w-full max-w-lg space-y-3 max-h-[90vh] overflow-y-auto">
        <h3 class="text-lg font-semibold">订单详情</h3>
        <dl class="text-sm grid grid-cols-3 gap-y-2">
          <dt class="text-muted-foreground">订单号</dt><dd class="col-span-2 font-mono text-xs break-all">{{ detail.order.order_id }}</dd>
          <dt class="text-muted-foreground">类型</dt><dd class="col-span-2">{{ detail.order.kind === 'wallet_topup' ? '能量充值' : '套餐购买' }}</dd>
          <dt class="text-muted-foreground">买家</dt><dd class="col-span-2">{{ detail.order.username || '—' }}<span v-if="detail.order.org_name"> / {{ detail.order.org_name }}</span></dd>
          <dt class="text-muted-foreground">内容</dt><dd class="col-span-2">{{ detail.order.kind === 'wallet_topup' ? '—' : (detail.order.plan_name || '—') }}</dd>
          <dt class="text-muted-foreground">金额</dt><dd class="col-span-2">{{ amountLabel(detail.order) }}</dd>
          <dt class="text-muted-foreground">支付方式</dt><dd class="col-span-2">{{ providerLabel(detail.order.provider) }}</dd>
          <dt class="text-muted-foreground">状态</dt><dd class="col-span-2"><span :class="['text-xs px-2 py-0.5 rounded-full', statusClass(detail.order.status)]">{{ statusLabel(detail.order.status) }}</span></dd>
          <dt class="text-muted-foreground">流水号</dt><dd class="col-span-2 font-mono text-xs break-all">{{ detail.order.transaction_id || '—' }}</dd>
          <dt class="text-muted-foreground">创建时间</dt><dd class="col-span-2">{{ fmtDate(detail.order.created_at) }}</dd>
          <dt class="text-muted-foreground">支付时间</dt><dd class="col-span-2">{{ detail.order.paid_at ? fmtDate(detail.order.paid_at) : '—' }}</dd>
        </dl>
        <div class="flex justify-end gap-2 pt-2">
          <button v-if="detail.order.status !== 'completed' && detail.order.status !== 'cancelled'" @click="markPaid(detail.order)" class="px-4 py-2 bg-primary text-primary-foreground rounded-md text-sm">标记已支付</button>
          <button @click="detail.open = false" class="px-4 py-2 border border-border rounded-md text-sm">关闭</button>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import { adminOrderAPI } from '@/api'
import { useUIStore } from '@/stores/ui'

const ui = useUIStore()
const orders = ref([])
const query = ref('')
const statusFilter = ref('')
const kindFilter = ref('')
const page = ref(1)
const perPage = ref(20)
const total = ref(0)
const busy = ref(false)

const totalPages = computed(() => Math.max(1, Math.ceil(total.value / perPage.value)))

function fmtDate(d) { return new Date(d).toLocaleString() }

function amountLabel(o) {
  return o.currency === 'cny' ? `¥${(o.amount_cents / 100).toFixed(2)}` : `${o.amount_points} 能量`
}

function providerLabel(p) {
  return { epay: '易支付', bepusdt: 'USDT(TRC20)', nodeloc: 'NodeLoc 能量', wallet: '账户余额' }[p] || p || '—'
}

function statusLabel(s) {
  return { pending: '待支付', completed: '已支付', cancelled: '已取消', failed: '失败', expired: '已过期' }[s] || s
}
function statusClass(s) {
  if (s === 'completed') return 'bg-green-500/15 text-green-600 dark:text-green-400'
  if (s === 'pending') return 'bg-amber-500/15 text-amber-600 dark:text-amber-400'
  return 'bg-muted text-muted-foreground'
}

async function load() {
  try {
    const { data } = await adminOrderAPI.list({
      q: query.value || undefined,
      status: statusFilter.value || undefined,
      kind: kindFilter.value || undefined,
      page: page.value,
      per_page: perPage.value,
    })
    orders.value = data.items || []
    total.value = data.total || 0
  } catch { ui.error('加载订单失败') }
}

function doSearch() { page.value = 1; load() }
function prevPage() { if (page.value > 1) { page.value -= 1; load() } }
function nextPage() { if (page.value < totalPages.value) { page.value += 1; load() } }

const detail = reactive({ open: false, order: {} })
function openDetail(o) {
  detail.order = o
  detail.open = true
}

function markPaid(o) {
  ui.showConfirm('标记为已支付', `确定手动将订单「${o.order_id}」标记为已支付？将立即发放对应的套餐权益或能量余额。`, async () => {
    busy.value = true
    try {
      await adminOrderAPI.markPaid(o.order_id)
      ui.success('已标记为已支付')
      detail.open = false
      await load()
    } catch (e) { ui.error(e.response?.data?.error || '操作失败') } finally { busy.value = false }
  })
}

onMounted(load)
</script>
