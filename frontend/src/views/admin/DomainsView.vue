<template>
  <div class="flex-1 overflow-y-auto p-4 md:p-6 lg:p-8">
    <div class="max-w-6xl mx-auto space-y-6">
      <div class="flex items-center justify-between">
        <div>
          <h1 class="text-2xl font-bold tracking-tight">域名管理</h1>
          <p class="text-sm text-muted-foreground mt-1">管理收件域名、MX 目标、公开可见性、Catch-All 以及默认域名。</p>
        </div>
        <div class="flex items-center gap-2">
          <button @click="showAddModal = true" class="btn btn-primary btn-sm">添加域名</button>
        </div>
      </div>

      <div class="bg-card border border-border rounded-lg overflow-hidden shadow-sm">
        <div v-if="loading" class="p-8 text-center text-muted-foreground">正在加载域名...</div>
        <div v-else-if="domains.length === 0" class="p-12 text-center text-muted-foreground">当前还没有添加任何收件域名。</div>

        <div v-else class="divide-y divide-border">
          <div v-for="d in domains" :key="d.id" class="p-4 flex items-center justify-between hover:bg-accent/30 transition-colors">
            <div class="flex items-center gap-4">
              <div class="w-10 h-10 rounded-lg border border-border bg-accent/50 flex items-center justify-center text-primary shadow-sm">@</div>
              <div>
                <div class="flex items-center gap-2 mb-1 flex-wrap">
                  <span class="font-semibold text-lg">@{{ d.domain }}</span>
                  <span v-if="d.is_default" class="px-1.5 py-0.5 text-[10px] uppercase font-bold text-violet-700 bg-violet-100 dark:text-violet-400 dark:bg-violet-900/30 rounded">默认</span>
                  <span v-if="d.is_active" class="px-1.5 py-0.5 text-[10px] uppercase font-bold text-green-700 bg-green-100 dark:text-green-400 dark:bg-green-900/30 rounded">Public</span>
                  <span v-else class="px-1.5 py-0.5 text-[10px] uppercase font-bold text-gray-700 bg-gray-100 dark:text-gray-400 dark:bg-gray-800 rounded">Hidden</span>
                  <span v-if="d.is_catchall" class="px-1.5 py-0.5 text-[10px] uppercase font-bold text-purple-700 bg-purple-100 dark:text-purple-400 dark:bg-purple-900/30 rounded">Catch-All</span>
                  <span v-if="d.has_dkim" class="px-1.5 py-0.5 text-[10px] uppercase font-bold text-emerald-700 bg-emerald-100 dark:text-emerald-400 dark:bg-emerald-900/30 rounded">DKIM</span>
                  <span v-else class="px-1.5 py-0.5 text-[10px] uppercase font-bold text-amber-700 bg-amber-100 dark:text-amber-400 dark:bg-amber-900/30 rounded">NO DKIM</span>
                  <span v-if="d.send_disabled" class="px-1.5 py-0.5 text-[10px] uppercase font-bold text-red-700 bg-red-100 dark:text-red-400 dark:bg-red-900/30 rounded">禁止发信</span>
                  <span v-if="!d.allow_registration" class="px-1.5 py-0.5 text-[10px] uppercase font-bold text-orange-700 bg-orange-100 dark:text-orange-400 dark:bg-orange-900/30 rounded">禁止注册</span>
                  <span v-if="d.allow_registration && d.min_level > 0" class="px-1.5 py-0.5 text-[10px] uppercase font-bold text-violet-700 bg-violet-100 dark:text-violet-400 dark:bg-violet-900/30 rounded">L{{ d.min_level }}+</span>
                  <span v-if="d.energy_free" class="px-1.5 py-0.5 text-[10px] uppercase font-bold text-teal-700 bg-teal-100 dark:text-teal-400 dark:bg-teal-900/30 rounded">发信免能量</span>
                </div>
                <div class="text-xs text-muted-foreground">
                  <span class="mr-3">MX target: <span class="font-mono text-foreground">{{ d.mx_host || 'Use global default' }}</span></span>
                  <span class="mr-3">邮箱数：{{ d.mailbox_count || 0 }}</span>
                  <span class="mr-3">注册要求：{{ d.allow_registration ? (d.min_level > 0 ? `系统配额 L${d.min_level}+` : '所有用户') : '已关闭' }}</span>
                  <span>创建时间：{{ new Date(d.created_at).toLocaleDateString() }}</span>
                </div>
              </div>
            </div>

            <div class="flex items-center gap-2 flex-wrap justify-end">
              <button @click="generateDKIM(d)" :title="dkimButtonTitle(d)" class="px-3 py-1.5 text-sm border border-border text-emerald-500 rounded-md hover:bg-emerald-500/10 transition-colors">{{ d.has_dkim ? '轮换 DKIM 密钥' : '生成 DKIM' }}</button>
              <button v-if="!d.is_default" @click="setDefault(d)" class="px-3 py-1.5 text-sm border border-border rounded-md hover:bg-accent transition-colors">设为默认</button>
              <button @click="openHealth(d)" class="px-3 py-1.5 text-sm border border-border text-primary rounded-md hover:bg-primary/10 transition-colors">DNS 检查</button>
              <button @click="startEdit(d)" class="px-3 py-1.5 text-sm border border-border rounded-md hover:bg-accent transition-colors">编辑</button>
              <button @click="removeDomain(d)" class="px-3 py-1.5 text-sm border border-destructive/20 text-destructive rounded-md hover:bg-destructive/10 transition-colors">删除</button>
            </div>
          </div>
        </div>
      </div>

      <div class="bg-card border border-border rounded-lg overflow-hidden shadow-sm">
        <div class="p-4 border-b border-border flex items-center justify-between gap-3">
          <div>
            <h2 class="font-semibold">临时发信权限申请</h2>
            <p class="text-xs text-muted-foreground mt-1">当前所有临时发信权限申请都需要管理员审批。</p>
          </div>
          <button @click="loadPermissionRequests" class="btn btn-outline btn-sm">刷新</button>
        </div>
        <div v-if="permissionRequests.length === 0" class="p-6 text-sm text-muted-foreground">暂无申请。</div>
        <div v-else class="divide-y divide-border">
          <div v-for="req in permissionRequests" :key="req.id" class="p-4 flex flex-col md:flex-row md:items-start md:justify-between gap-4">
            <div class="space-y-1 min-w-0">
              <div class="flex items-center gap-2 flex-wrap">
                <span class="font-medium">{{ req.mailbox }}</span>
                <span class="text-xs text-muted-foreground">@{{ req.domain }}</span>
                <span class="px-1.5 py-0.5 text-[10px] rounded font-bold" :class="permissionStatusClass(req.status)">
                  {{ permissionStatusText(req.status) }}
                </span>
                <span v-if="req.auto_approved" class="text-[10px] text-green-600 dark:text-green-400">自动批准</span>
              </div>
              <div class="text-xs text-muted-foreground">用户：{{ req.username }} · 申请 {{ req.duration_hours }} 小时 · 创建：{{ formatTime(req.created_at) }}</div>
              <div class="text-sm break-words">{{ req.reason }}</div>
              <div v-if="req.approved_until" class="text-xs text-green-600 dark:text-green-400">有效至：{{ formatTime(req.approved_until) }}</div>
              <div v-if="req.decision_note" class="text-xs text-muted-foreground">备注：{{ req.decision_note }}</div>
            </div>
            <div v-if="req.status === 'pending'" class="flex items-center gap-2 shrink-0">
              <button @click="decidePermission(req, 'approved')" class="px-3 py-1.5 text-sm rounded-md bg-primary text-primary-foreground hover:bg-primary/90">通过</button>
              <button @click="decidePermission(req, 'rejected')" class="px-3 py-1.5 text-sm rounded-md border border-destructive/30 text-destructive hover:bg-destructive/10">拒绝</button>
            </div>
          </div>
        </div>
      </div>
    </div>

    <div v-if="showAddModal || editingDomain" class="fixed inset-0 bg-black/50 backdrop-blur-sm flex items-center justify-center z-50 p-4">
      <div class="bg-card rounded-lg border border-border shadow-xl w-full max-w-md overflow-hidden flex flex-col max-h-[90vh]">
        <div class="px-6 py-4 border-b border-border flex items-center justify-between">
          <h3 class="font-semibold text-lg">{{ editingDomain ? '编辑域名' : '添加域名' }}</h3>
          <button @click="closeModal" class="text-muted-foreground hover:text-foreground">关闭</button>
        </div>

        <div class="p-6 space-y-4 overflow-y-auto">
          <div>
            <label class="block text-sm font-medium mb-1.5">域名</label>
            <input v-model="form.domain" :disabled="!!editingDomain" type="text" placeholder="example.com" class="w-full px-3 py-2 bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-ring disabled:opacity-50">
          </div>
          <div>
            <label class="block text-sm font-medium mb-1.5">自定义 MX Host</label>
            <input v-model="form.mx_host" type="text" placeholder="留空则使用全局 MX Host" class="w-full px-3 py-2 bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-ring">
          </div>
          <div class="pt-2">
            <label class="flex items-center gap-3 cursor-pointer">
              <input v-model="form.is_active" type="checkbox" class="w-4 h-4 rounded border-input text-primary focus:ring-primary">
              <div class="flex-1">
                <div class="text-sm font-medium">对用户可见</div>
                <div class="text-xs text-muted-foreground mt-0.5">控制用户创建邮箱时是否可以选择这个域名。</div>
              </div>
            </label>
          </div>
          <div class="pt-2">
            <label class="flex items-center gap-3 cursor-pointer">
              <input v-model="form.is_catchall" type="checkbox" class="w-4 h-4 rounded border-input text-primary focus:ring-primary">
              <div class="flex-1">
                <div class="text-sm font-medium">启用 Catch-All</div>
                <div class="text-xs text-muted-foreground mt-0.5">接受发送到该域名下未知收件人的邮件。</div>
              </div>
            </label>
          </div>
          <div class="pt-2">
            <label class="flex items-center gap-3 cursor-pointer">
              <input v-model="form.send_disabled" type="checkbox" class="w-4 h-4 rounded border-input text-primary focus:ring-primary">
              <div class="flex-1">
                <div class="text-sm font-medium">禁止该域名发信</div>
                <div class="text-xs text-muted-foreground mt-0.5">开启后，该域名邮箱默认不能发信，用户可申请临时发信权限。</div>
              </div>
            </label>
          </div>
          <div class="pt-2">
            <label class="flex items-center gap-3 cursor-pointer">
              <input v-model="form.energy_free" type="checkbox" class="w-4 h-4 rounded border-input text-primary focus:ring-primary">
              <div class="flex-1">
                <div class="text-sm font-medium">该域名发信不需要能量</div>
                <div class="text-xs text-muted-foreground mt-0.5">开启后，使用该域名的邮箱发信不扣取能量，直接发送（忽略「发信消耗能量/收件人」设置）。</div>
              </div>
            </label>
          </div>
          <div class="pt-2">
            <label class="flex items-center gap-3 cursor-pointer">
              <input v-model="form.allow_registration" type="checkbox" class="w-4 h-4 rounded border-input text-primary focus:ring-primary">
              <div class="flex-1">
                <div class="text-sm font-medium">允许用户注册邮箱</div>
                <div class="text-xs text-muted-foreground mt-0.5">关闭后，任何用户都无法在此域名下创建邮箱（管理员不受限制）。</div>
              </div>
            </label>
          </div>
          <div class="pt-2">
            <label class="block text-sm font-medium mb-1.5">最低系统配额等级（L0 = 所有用户）</label>
            <input v-model.number="form.min_level" type="number" min="0" max="4" step="1" placeholder="0" class="w-full px-3 py-2 bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-ring">
            <p class="text-xs text-muted-foreground mt-1">仅允许系统配额等级达到 L0-L4 中指定档位的用户创建邮箱；NodeLoc 等级会先按后台映射换算。</p>
          </div>
        </div>

        <div class="px-6 py-4 border-t border-border flex justify-end gap-3 bg-accent/20">
          <button @click="closeModal" class="px-4 py-2 border border-border rounded-md hover:bg-accent transition-colors text-sm">取消</button>
          <button @click="submitDomain" :disabled="saving" class="px-4 py-2 bg-primary text-primary-foreground rounded-md transition-colors text-sm font-medium hover:bg-primary/90">
            {{ editingDomain ? '保存修改' : '创建域名' }}
          </button>
        </div>
      </div>
    </div>

    <div v-if="showHealthModal" class="fixed inset-0 bg-black/50 backdrop-blur-sm flex items-center justify-center z-50 p-4">
      <div class="bg-card rounded-lg border border-border shadow-xl w-full max-w-2xl overflow-hidden flex flex-col max-h-[90vh]">
        <div class="px-6 py-4 border-b border-border flex items-center justify-between">
          <h3 class="font-semibold text-lg flex items-center gap-2">DNS 健康检查 <span v-if="healthData" class="px-2 py-0.5 text-xs font-mono bg-accent rounded text-muted-foreground">{{ healthData.domain }}</span></h3>
          <button @click="showHealthModal = false" class="text-muted-foreground hover:text-foreground">关闭</button>
        </div>

        <div class="p-6 overflow-y-auto space-y-6">
          <div v-if="healthLoading" class="min-h-[200px] flex flex-col items-center justify-center text-muted-foreground">正在检查 DNS 记录...</div>

          <template v-else-if="healthData">
            <div class="rounded-lg border border-border bg-accent/20 p-4">
              <div class="text-sm font-medium mb-1">推荐 DNS 记录</div>
              <div class="text-xs text-muted-foreground mb-3">添加新域名时优先按这里填写。SPF/DMARC 使用适合新域名预热的保守配置。</div>
              <div class="space-y-3 text-sm">
                <div class="rounded border border-border bg-background p-3">
                  <div class="text-xs text-muted-foreground mb-1">MX 记录，用于收信</div>
                  <div class="font-mono break-all">名称 @，目标 {{ healthData.recommended?.mx_host }}，优先级 10</div>
                </div>
                <div class="rounded border border-border bg-background p-3">
                  <div class="text-xs text-muted-foreground mb-1">SPF TXT，用于声明允许哪些服务器发信</div>
                  <div class="font-mono break-all">名称 @，内容 {{ healthData.recommended?.spf }}</div>
                </div>
                <div class="rounded border border-border bg-background p-3">
                  <div class="text-xs text-muted-foreground mb-1">DMARC TXT，新域名先用观察模式</div>
                  <div class="font-mono break-all">名称 {{ healthData.recommended?.dmarc?.host }}，内容 {{ healthData.recommended?.dmarc?.value }}</div>
                </div>
                <div class="rounded border border-border bg-background p-3">
                  <div class="text-xs text-muted-foreground mb-1">DKIM TXT，用于邮件签名</div>
                  <div class="font-mono break-all">名称 {{ healthData.recommended?.dkim?.host }}，内容 {{ healthData.recommended?.dkim?.value }}</div>
                </div>
                <div class="rounded border border-border bg-background p-3">
                  <div class="text-xs text-muted-foreground mb-1">PTR/rDNS，在服务器商面板设置</div>
                  <div class="font-mono break-all">{{ healthData.recommended?.ptr?.ip || '服务器 IP' }} -> {{ healthData.recommended?.ptr?.value }}</div>
                </div>
              </div>
            </div>

            <div class="space-y-4">
              <div v-for="(label, key) in checks" :key="key" class="p-4 rounded-lg border" :class="healthCardClass(healthData[key])">
                <div class="flex items-start gap-3">
                  <div class="flex-1">
                    <div class="font-medium text-sm flex items-center gap-2">
                      {{ label }}
                      <span class="text-xs font-semibold" :class="statusTextClass(healthData[key])">{{ statusText(healthData[key]) }}</span>
                    </div>
                    <div v-if="healthData[key]?.found_value" class="mt-1 text-xs font-mono bg-background px-2 py-1 rounded inline-block border border-border text-muted-foreground break-all">{{ healthData[key].found_value }}</div>
                    <div v-if="healthData[key]?.advice" class="mt-2 text-sm" :class="adviceTextClass(healthData[key])">{{ healthData[key].advice }}</div>
                  </div>
                </div>
              </div>
            </div>
          </template>
        </div>

        <div class="px-6 py-4 border-t border-border bg-accent/20 flex justify-between items-center">
          <div class="text-xs text-muted-foreground">DNS 变更可能需要几分钟传播。</div>
          <button @click="showHealthModal = false" class="px-4 py-2 border border-border rounded-md hover:bg-accent transition-colors text-sm">关闭</button>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup>
import { onMounted, ref } from 'vue'
import { adminAPI } from '@/api'
import { useUIStore } from '@/stores/ui'

const ui = useUIStore()
const loading = ref(true)
const saving = ref(false)
const domains = ref([])
const showAddModal = ref(false)
const editingDomain = ref(null)
const showHealthModal = ref(false)
const healthLoading = ref(false)
const healthData = ref(null)
const checks = { mx: 'MX 收信记录', spf: 'SPF 发信授权', dmarc: 'DMARC 策略', dkim: 'DKIM 签名', ptr: 'PTR/rDNS 反向解析' }

const form = ref({ domain: '', mx_host: '', is_active: true, is_catchall: false, send_disabled: false, allow_registration: true, min_level: 0, energy_free: false })
const permissionRequests = ref([])

async function loadData() {
  loading.value = true
  try {
    const res = await adminAPI.getDomains()
    domains.value = res.data || []
    await loadPermissionRequests()
  } catch {
    ui.toast('加载域名失败', 'error')
  } finally {
    loading.value = false
  }
}

function startEdit(item) {
  editingDomain.value = item
  form.value = { domain: item.domain, mx_host: item.mx_host || '', is_active: item.is_active, is_catchall: item.is_catchall, send_disabled: !!item.send_disabled, allow_registration: item.allow_registration !== false, min_level: item.min_level || 0, energy_free: !!item.energy_free }
  showAddModal.value = false
}

function closeModal() {
  showAddModal.value = false
  editingDomain.value = null
  form.value = { domain: '', mx_host: '', is_active: true, is_catchall: false, send_disabled: false, allow_registration: true, min_level: 0, energy_free: false }
}

function formatTime(value) {
  if (!value) return ''
  return new Date(value).toLocaleString('zh-CN', { hour12: false })
}

function permissionStatusText(status) {
  return { pending: '待审批', approved: '已通过', rejected: '已拒绝', expired: '已过期' }[status] || status
}

function permissionStatusClass(status) {
  if (status === 'approved') return 'text-green-700 bg-green-100 dark:text-green-400 dark:bg-green-900/30'
  if (status === 'rejected') return 'text-red-700 bg-red-100 dark:text-red-400 dark:bg-red-900/30'
  return 'text-amber-700 bg-amber-100 dark:text-amber-400 dark:bg-amber-900/30'
}

function healthLevel(item) {
  if (!item) return 'error'
  return item.level || (item.is_valid ? 'healthy' : 'error')
}

function statusText(item) {
  const level = healthLevel(item)
  if (level === 'healthy') return '正常'
  if (level === 'warning') return '建议调整'
  return '需要修复'
}

function healthCardClass(item) {
  const level = healthLevel(item)
  if (level === 'healthy') return 'border-green-500/30 bg-green-50/50 dark:bg-green-900/10'
  if (level === 'warning') return 'border-amber-500/30 bg-amber-50/50 dark:bg-amber-900/10'
  return 'border-red-500/30 bg-red-50/50 dark:bg-red-900/10'
}

function statusTextClass(item) {
  const level = healthLevel(item)
  if (level === 'healthy') return 'text-green-600 dark:text-green-400'
  if (level === 'warning') return 'text-amber-600 dark:text-amber-400'
  return 'text-red-600 dark:text-red-400'
}

function adviceTextClass(item) {
  const level = healthLevel(item)
  if (level === 'healthy') return 'text-green-800 dark:text-green-300'
  if (level === 'warning') return 'text-amber-800 dark:text-amber-300'
  return 'text-red-800 dark:text-red-300'
}

function dkimButtonTitle(domain) {
  if (domain?.has_dkim) return '仅在密钥泄露、DNS 记录丢失或需要轮换密钥时重新生成。正常情况下不要频繁重生。'
  return '生成 DKIM 后，需要把 TXT 记录添加到 DNS。'
}

async function loadPermissionRequests() {
  try {
    const res = await adminAPI.getSendPermissionRequests({ status: 'all' })
    permissionRequests.value = res.data || []
  } catch {
    permissionRequests.value = []
  }
}

async function decidePermission(req, status) {
  const note = status === 'rejected' ? prompt('拒绝原因（可选）') || '' : ''
  try {
    await adminAPI.updateSendPermissionRequest(req.id, {
      status,
      approved_hours: req.duration_hours,
      note,
    })
    ui.toast(status === 'approved' ? '已通过申请' : '已拒绝申请', 'success')
    await loadPermissionRequests()
  } catch (err) {
    ui.toast(err.response?.data?.error || '处理申请失败', 'error')
  }
}

async function submitDomain() {
  if (!form.value.domain) {
    ui.toast('域名不能为空', 'error')
    return
  }
  if (!Number.isInteger(form.value.min_level) || form.value.min_level < 0 || form.value.min_level > 4) {
    ui.toast('最低系统配额等级必须是 L0 到 L4', 'error')
    return
  }
  saving.value = true
  try {
    if (editingDomain.value) {
      await adminAPI.updateDomain(editingDomain.value.id, form.value)
      ui.toast('域名已更新', 'success')
    } else {
      await adminAPI.createDomain(form.value)
      ui.toast('域名已创建', 'success')
    }
    closeModal()
    await loadData()
  } catch {
    ui.toast(editingDomain.value ? '更新域名失败' : '创建域名失败', 'error')
  } finally {
    saving.value = false
  }
}

async function setDefault(domainObj) {
  try {
    await adminAPI.setDefaultDomain(domainObj.id)
    ui.toast('默认域名已更新', 'success')
    await loadData()
  } catch {
    ui.toast('设置默认域名失败', 'error')
  }
}

async function removeDomain(domainObj) {
  if (!confirm(`确定要删除域名 ${domainObj.domain} 吗？`)) return
  try {
    await adminAPI.deleteDomain(domainObj.id)
    ui.toast('域名已删除', 'success')
    await loadData()
  } catch (err) {
    ui.toast(err.response?.data?.error || '删除域名失败', 'error')
  }
}

async function generateDKIM(domainObj) {
  if (domainObj.has_dkim && !confirm(`重新生成 DKIM 后，DNS 里的旧 DKIM 记录会失效。确定继续吗？`)) return
  try {
    const res = await adminAPI.generateDomainDKIM(domainObj.id)
    await loadData()
    const healthRes = await adminAPI.checkDomainHealth(domainObj.id)
    healthData.value = healthRes.data
    healthData.value.recommended = healthData.value.recommended || {}
    healthData.value.recommended.dkim = { host: res.data.host, value: res.data.value }
    healthData.value.dkim = { is_valid: false, found_value: '', advice: `请到 DNS 添加 TXT：${res.data.host} -> ${res.data.value}` }
    showHealthModal.value = true
    healthLoading.value = false
    ui.toast('DKIM 已生成，请复制 TXT 到 DNS', 'success')
  } catch {
    ui.toast('生成 DKIM 失败', 'error')
  }
}

async function openHealth(domainObj) {
  showHealthModal.value = true
  healthLoading.value = true
  healthData.value = null
  try {
    const res = await adminAPI.checkDomainHealth(domainObj.id)
    healthData.value = res.data
  } catch {
    ui.toast('域名健康检查失败', 'error')
    showHealthModal.value = false
  } finally {
    healthLoading.value = false
  }
}

onMounted(loadData)
</script>
