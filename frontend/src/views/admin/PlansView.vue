<template>
  <div class="flex-1 flex flex-col h-full">
    <div class="border-b border-border px-4 md:px-6 py-4 flex items-center justify-between">
      <h1 class="text-xl font-semibold">套餐与支付</h1>
      <button @click="openCreate()" class="px-3 py-2 bg-primary text-primary-foreground rounded-md hover:opacity-90 text-sm">+ 新建套餐</button>
    </div>

    <div class="flex-1 overflow-y-auto p-4 md:p-6 space-y-6">
      <!-- Enterprise / payment settings -->
      <div class="max-w-5xl mx-auto bg-card border border-border rounded-lg p-4">
        <h2 class="text-lg font-semibold mb-3">企业 / 支付设置</h2>
        <div class="grid gap-3 md:grid-cols-3">
          <label class="text-sm">创建组织最低等级<input v-model.number="cfg.org_create_min_level" type="number" min="0" max="4" class="mt-1 w-full px-3 py-2 border border-input rounded-md bg-background" /><span class="text-xs text-muted-foreground">0–4，对应系统配额等级</span></label>
          <label class="text-sm">每个用户最多创建组织数<input v-model.number="cfg.org_max_per_user" type="number" min="0" max="100000" class="mt-1 w-full px-3 py-2 border border-input rounded-md bg-background" /><span class="text-xs text-muted-foreground">0=不限；平台管理员不受此限制</span></label>
          <label class="text-sm">欠费宽限天数<input v-model.number="cfg.org_grace_days" type="number" class="mt-1 w-full px-3 py-2 border border-input rounded-md bg-background" /></label>
          <label class="text-sm">退订保留天数<input v-model.number="cfg.org_retention_days" type="number" class="mt-1 w-full px-3 py-2 border border-input rounded-md bg-background" /></label>
          <label class="text-sm">超出每日配额后发信消耗能量/收件人<input v-model.number="cfg.email_cost_points" type="number" min="0" class="mt-1 w-full px-3 py-2 border border-input rounded-md bg-background" /><span class="text-xs text-muted-foreground">配额内发信始终免费；0=超出配额后禁止发信，仅平台共享域名用户</span></label>
          <label class="text-sm">邮箱转让消耗能量/次<input v-model.number="cfg.transfer_cost_points" type="number" min="0" class="mt-1 w-full px-3 py-2 border border-input rounded-md bg-background" /><span class="text-xs text-muted-foreground">0=免费，管理员免费；被拒绝或撤回时退还</span></label>
        </div>

        <h3 class="font-medium mt-5 mb-2">NodeLoc 能量支付</h3>
        <div class="grid gap-3 md:grid-cols-3">
          <label class="text-sm">Payment ID<input v-model.trim="cfg.nodeloc_payment_id" class="mt-1 w-full px-3 py-2 border border-input rounded-md bg-background" placeholder="pay_xxx" /></label>
          <label class="text-sm">Token (tk_xxx)<input v-model.trim="cfg.nodeloc_payment_token" type="password" class="mt-1 w-full px-3 py-2 border border-input rounded-md bg-background" placeholder="tk_xxx" /></label>
          <label class="text-sm">Secret Key<input v-model.trim="cfg.nodeloc_payment_secret" type="password" class="mt-1 w-full px-3 py-2 border border-input rounded-md bg-background" /></label>
        </div>
        <p class="text-xs text-muted-foreground mt-2">
          回调地址请在 NodeLoc 支付应用中填写：<code class="font-mono">{{ url('/api/v1/payment/callback') }}</code>
        </p>

        <h3 class="font-medium mt-5 mb-2">易支付（支付宝 / 微信，人民币）</h3>
        <label class="flex items-center gap-2 text-sm mb-2"><input v-model="cfg.epay_enabled" type="checkbox" /> 启用易支付</label>
        <div class="grid gap-3 md:grid-cols-2">
          <label class="text-sm">接口地址<input v-model.trim="cfg.epay_api_url" class="mt-1 w-full px-3 py-2 border border-input rounded-md bg-background" placeholder="https://p.ma3fu.com" /></label>
          <label class="text-sm">商户 PID<input v-model.trim="cfg.epay_pid" class="mt-1 w-full px-3 py-2 border border-input rounded-md bg-background" /></label>
          <label class="text-sm">商户密钥 KEY<input v-model.trim="cfg.epay_key" type="password" class="mt-1 w-full px-3 py-2 border border-input rounded-md bg-background" /></label>
          <label class="text-sm">支付方式（逗号分隔）<input v-model.trim="cfg.epay_pay_types" class="mt-1 w-full px-3 py-2 border border-input rounded-md bg-background" placeholder="alipay,wxpay" /></label>
        </div>
        <p class="text-xs text-muted-foreground mt-2">
          异步通知：<code class="font-mono">{{ url('/api/v1/payment/epay/notify') }}</code>，
          同步跳转：<code class="font-mono">{{ url('/api/v1/payment/epay/return') }}</code>（下单时自动提交，无需在商户后台配置）
        </p>

        <h3 class="font-medium mt-5 mb-2">BEpusdt（USDT / 加密货币）</h3>
        <label class="flex items-center gap-2 text-sm mb-2"><input v-model="cfg.bepusdt_enabled" type="checkbox" /> 启用 USDT 支付</label>
        <div class="grid gap-3 md:grid-cols-2">
          <label class="text-sm">接口地址<input v-model.trim="cfg.bepusdt_api_url" class="mt-1 w-full px-3 py-2 border border-input rounded-md bg-background" placeholder="https://u.ma3fu.com" /></label>
          <label class="text-sm">对接令牌 Token<input v-model.trim="cfg.bepusdt_token" type="password" class="mt-1 w-full px-3 py-2 border border-input rounded-md bg-background" /></label>
        </div>
        <p class="text-xs text-muted-foreground mt-2">
          回调地址：<code class="font-mono">{{ url('/api/v1/payment/bepusdt/notify') }}</code>
        </p>

        <h3 class="font-medium mt-5 mb-2">品牌</h3>
        <div class="grid gap-3 md:grid-cols-2">
          <label class="text-sm">平台 Logo 地址（可留空）<input v-model.trim="cfg.brand_logo_url" class="mt-1 w-full px-3 py-2 border border-input rounded-md bg-background" placeholder="https://.../logo.png" /></label>
          <label class="flex items-end gap-2 text-sm pb-2"><input v-model="cfg.org_branding_enabled" type="checkbox" /> 允许企业使用自有 Logo（按访问域名生效）</label>
        </div>

        <div class="mt-4 text-right">
          <button @click="saveCfg" :disabled="busy" class="px-4 py-2 bg-primary text-primary-foreground rounded-md disabled:opacity-50">保存设置</button>
        </div>
      </div>

      <!-- Plans table -->
      <div class="max-w-5xl mx-auto space-y-3">
        <div class="flex items-center gap-2">
          <button v-for="s in scopes" :key="s.key" @click="scope = s.key"
            :class="['px-3 py-1.5 text-sm rounded-md', scope === s.key ? 'bg-primary text-primary-foreground' : 'hover:bg-muted border border-border']">
            {{ s.label }}
          </button>
          <span class="text-xs text-muted-foreground ml-2">{{ scopeHint }}</span>
        </div>
        <table class="w-full text-sm bg-card border border-border rounded-lg overflow-hidden">
          <thead class="text-muted-foreground bg-muted/40">
            <tr class="text-left">
              <th class="px-3 py-2">名称</th><th class="px-3 py-2">人民币</th><th class="px-3 py-2">能量价</th><th class="px-3 py-2">周期</th>
              <th class="px-3 py-2">域名</th><th class="px-3 py-2">邮箱</th><th class="px-3 py-2">存储</th><th class="px-3 py-2">日收件人</th>
              <th class="px-3 py-2">状态</th><th class="px-3 py-2"></th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="p in visiblePlans" :key="p.id" class="border-t border-border/50">
              <td class="px-3 py-2 font-medium">{{ p.name }}</td>
              <td class="px-3 py-2">{{ p.price_cny_cents > 0 ? '¥' + yuan(p.price_cny_cents) : '—' }}</td>
              <td class="px-3 py-2">{{ p.price_points > 0 ? p.price_points : '—' }}</td>
              <td class="px-3 py-2">{{ p.period_days }}天</td>
              <td class="px-3 py-2">{{ p.scope === 'personal' ? '—' : p.max_domains }}</td>
              <td class="px-3 py-2">{{ p.max_mailboxes }}</td>
              <td class="px-3 py-2">{{ p.storage_mb }}MB</td>
              <td class="px-3 py-2">{{ sendLimitLabel(p) }}</td>
              <td class="px-3 py-2">
                <span :class="['text-xs px-2 py-0.5 rounded-full', p.is_active ? 'bg-green-500/15 text-green-600 dark:text-green-400' : 'bg-muted text-muted-foreground']">
                  {{ p.is_active ? '启用' : '停用' }}
                </span>
              </td>
              <td class="px-3 py-2 text-right space-x-2">
                <button @click="openCreate(p)" class="text-xs hover:underline">编辑</button>
                <button @click="remove(p)" class="text-xs text-destructive hover:underline">删除</button>
              </td>
            </tr>
            <tr v-if="visiblePlans.length === 0"><td colspan="10" class="px-3 py-6 text-center text-muted-foreground">还没有套餐</td></tr>
          </tbody>
        </table>
      </div>

      <!-- Manual subscription grant -->
      <div class="max-w-5xl mx-auto bg-card border border-border rounded-lg p-4 space-y-4">
        <div>
          <h2 class="text-lg font-semibold mb-3">手动开通 / 续期企业订阅</h2>
          <p class="text-sm text-muted-foreground mb-3">按组织 ID 手动开通或延长企业套餐。可在下方组织列表点「开通」自动填入。</p>
          <div class="grid gap-2 md:grid-cols-[1fr_200px_140px_auto]">
            <input v-model.trim="grant.org_id" placeholder="组织 ID (UUID)" class="px-3 py-2 border border-input rounded-md bg-background" />
            <select v-model="grant.plan_id" class="px-3 py-2 border border-input rounded-md bg-background">
              <option value="" disabled>选择企业套餐</option>
              <option v-for="p in businessPlans" :key="p.id" :value="p.id">{{ p.name }}</option>
            </select>
            <input v-model.number="grant.period_days" type="number" min="0" placeholder="天数(默认套餐)" class="px-3 py-2 border border-input rounded-md bg-background" />
            <button @click="grantSub" :disabled="!grant.org_id || !grant.plan_id || busy" class="px-4 py-2 bg-primary text-primary-foreground rounded-md disabled:opacity-50">开通</button>
          </div>
        </div>

        <div class="border-t border-border pt-4">
          <h2 class="text-lg font-semibold mb-3">手动开通 / 取消个人 Pro</h2>
          <p class="text-sm text-muted-foreground mb-3">按用户 ID 手动开通个人套餐（补单、赠送）。Pro 配额与用户等级配额取较高值。</p>
          <div class="grid gap-2 md:grid-cols-[1fr_200px_140px_auto_auto]">
            <input v-model.trim="userGrant.user_id" placeholder="用户 ID (UUID)" class="px-3 py-2 border border-input rounded-md bg-background" />
            <select v-model="userGrant.plan_id" class="px-3 py-2 border border-input rounded-md bg-background">
              <option value="" disabled>选择个人套餐</option>
              <option v-for="p in personalPlans" :key="p.id" :value="p.id">{{ p.name }}</option>
            </select>
            <input v-model.number="userGrant.period_days" type="number" min="0" placeholder="天数(默认套餐)" class="px-3 py-2 border border-input rounded-md bg-background" />
            <button @click="grantUserSub" :disabled="!userGrant.user_id || !userGrant.plan_id || busy" class="px-4 py-2 bg-primary text-primary-foreground rounded-md disabled:opacity-50">开通</button>
            <button @click="revokeUserSub" :disabled="!userGrant.user_id || busy" class="px-4 py-2 border border-border text-destructive rounded-md disabled:opacity-50">取消订阅</button>
          </div>
        </div>
      </div>

      <!-- Organizations overview -->
      <div class="max-w-5xl mx-auto bg-card border border-border rounded-lg p-4">
        <div class="flex items-center justify-between mb-3">
          <h2 class="text-lg font-semibold">组织列表</h2>
          <button @click="loadOrgs" class="text-sm underline text-muted-foreground hover:text-foreground">刷新</button>
        </div>
        <div class="flex flex-wrap gap-2 mb-3">
          <input v-model.trim="orgQuery" @keyup.enter="searchOrgs" placeholder="搜索组织名 / 所有者 / 组织ID"
            class="flex-1 min-w-48 px-3 py-2 border border-input rounded-md bg-background text-sm" />
          <select v-model="orgStatusFilter" @change="searchOrgs" class="px-3 py-2 border border-input rounded-md bg-background text-sm">
            <option value="">全部订阅状态</option>
            <option value="active">生效中</option>
            <option value="grace">宽限期</option>
            <option value="expired">已过期</option>
            <option value="none">无套餐</option>
          </select>
          <button @click="searchOrgs" class="px-4 py-2 bg-primary text-primary-foreground rounded-md text-sm">搜索</button>
        </div>
        <table class="w-full text-sm">
          <thead class="text-muted-foreground bg-muted/40">
            <tr class="text-left">
              <th class="px-3 py-2">组织</th><th class="px-3 py-2">所有者</th>
              <th class="px-3 py-2">成员/邮箱/域名</th><th class="px-3 py-2">套餐</th>
              <th class="px-3 py-2">订阅</th><th class="px-3 py-2">到期</th><th class="px-3 py-2"></th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="o in orgs" :key="o.id" class="border-t border-border/50">
              <td class="px-3 py-2">
                <div class="font-medium">{{ o.name }}</div>
                <code class="text-[10px] text-muted-foreground font-mono">{{ o.id }}</code>
              </td>
              <td class="px-3 py-2">{{ o.owner || '—' }}</td>
              <td class="px-3 py-2">{{ o.members }}/{{ o.mailboxes }}/{{ o.domains }}</td>
              <td class="px-3 py-2">{{ o.plan_name || '—' }}</td>
              <td class="px-3 py-2">
                <span :class="['text-xs px-2 py-0.5 rounded-full', subClass(o.subscription_status)]">
                  {{ subLabel(o.subscription_status) }}
                </span>
              </td>
              <td class="px-3 py-2 text-xs">{{ o.subscription_expires_at ? fmtDate(o.subscription_expires_at) : '—' }}</td>
              <td class="px-3 py-2 text-right whitespace-nowrap space-x-2">
                <button @click="prefillGrant(o)" class="text-xs text-primary hover:underline">开通/续期</button>
                <button @click="deleteOrg(o)" class="text-xs text-destructive hover:underline">删除</button>
              </td>
            </tr>
            <tr v-if="orgs.length === 0"><td colspan="7" class="px-3 py-6 text-center text-muted-foreground">{{ orgQuery || orgStatusFilter ? '没有匹配的组织' : '还没有组织' }}</td></tr>
          </tbody>
        </table>
        <div class="flex items-center justify-between mt-3 text-sm">
          <span class="text-muted-foreground">共 {{ orgTotal }} 个组织</span>
          <div class="flex items-center gap-2">
            <button @click="orgPage--; loadOrgs()" :disabled="orgPage <= 1"
              class="px-3 py-1.5 border border-border rounded-md disabled:opacity-40">上一页</button>
            <span class="text-muted-foreground">{{ orgPage }} / {{ orgPages }}</span>
            <button @click="orgPage++; loadOrgs()" :disabled="orgPage >= orgPages"
              class="px-3 py-1.5 border border-border rounded-md disabled:opacity-40">下一页</button>
          </div>
        </div>
      </div>
    </div>

    <!-- Create/edit modal -->
    <div v-if="modal.open" class="fixed inset-0 bg-black/40 flex items-center justify-center z-50 p-4" @click.self="modal.open = false">
      <div class="bg-card border border-border rounded-lg p-6 w-full max-w-lg space-y-3 max-h-[90vh] overflow-y-auto">
        <h3 class="text-lg font-semibold">{{ modal.id ? '编辑套餐' : '新建套餐' }}</h3>
        <div class="grid gap-3 md:grid-cols-2">
          <label class="text-sm">类型
            <select v-model="modal.form.scope" class="mt-1 w-full px-3 py-2 border border-input rounded-md bg-background">
              <option value="personal">个人 Pro</option>
              <option value="business">企业 Business</option>
            </select>
          </label>
          <label class="text-sm">名称<input v-model.trim="modal.form.name" class="mt-1 w-full px-3 py-2 border border-input rounded-md bg-background" /></label>
          <label class="text-sm md:col-span-2">简介（展示在定价页）<input v-model.trim="modal.form.description" class="mt-1 w-full px-3 py-2 border border-input rounded-md bg-background" /></label>
          <label class="text-sm">人民币价格(元)
            <input v-model.number="modal.form.price_cny" type="number" min="0" step="0.01" class="mt-1 w-full px-3 py-2 border border-input rounded-md bg-background" />
            <span class="text-xs text-muted-foreground">0=不支持人民币支付</span>
          </label>
          <label class="text-sm">能量价(积分)
            <input v-model.number="modal.form.price_points" type="number" min="0" class="mt-1 w-full px-3 py-2 border border-input rounded-md bg-background" />
            <span class="text-xs text-muted-foreground">0=不支持能量支付</span>
          </label>
          <label class="text-sm">周期(天)<input v-model.number="modal.form.period_days" type="number" class="mt-1 w-full px-3 py-2 border border-input rounded-md bg-background" /></label>
          <label class="text-sm">排序<input v-model.number="modal.form.sort_order" type="number" class="mt-1 w-full px-3 py-2 border border-input rounded-md bg-background" /></label>
          <label v-if="modal.form.scope === 'business'" class="text-sm">域名数上限<input v-model.number="modal.form.max_domains" type="number" class="mt-1 w-full px-3 py-2 border border-input rounded-md bg-background" /></label>
          <label class="text-sm">邮箱数上限<input v-model.number="modal.form.max_mailboxes" type="number" class="mt-1 w-full px-3 py-2 border border-input rounded-md bg-background" /></label>
          <label class="text-sm">总存储(MB)<input v-model.number="modal.form.storage_mb" type="number" class="mt-1 w-full px-3 py-2 border border-input rounded-md bg-background" /></label>
          <label class="text-sm">每日发信收件人
            <input v-model.number="modal.form.send_per_day" type="number" min="0" max="10000000" class="mt-1 w-full px-3 py-2 border border-input rounded-md bg-background" />
            <span class="text-xs text-muted-foreground">{{ modal.form.scope === 'business' ? '0=组织不限量' : '0=不提高账号基础额度' }}</span>
          </label>
        </div>
        <label class="flex items-center gap-2 text-sm"><input v-model="modal.form.is_active" type="checkbox" /> 启用</label>
        <div class="flex justify-end gap-2 pt-2">
          <button @click="modal.open = false" class="px-4 py-2 border border-border rounded-md">取消</button>
          <button @click="save" :disabled="!modal.form.name || busy" class="px-4 py-2 bg-primary text-primary-foreground rounded-md disabled:opacity-50">保存</button>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import { adminAPI, adminPlanAPI, orgAPI } from '@/api'
import { useUIStore } from '@/stores/ui'

const ui = useUIStore()
const plans = ref([])
const orgs = ref([])
const busy = ref(false)
const grant = reactive({ org_id: '', plan_id: '', period_days: 0 })
const userGrant = reactive({ user_id: '', plan_id: '', period_days: 0 })

const scopes = [
  { key: 'personal', label: '个人 Pro' },
  { key: 'business', label: '企业 Business' },
]
const scope = ref('personal')
const scopeHint = computed(() =>
  scope.value === 'personal'
    ? '个人套餐面向单个用户，配额与用户等级配额取较高值'
    : '企业套餐面向组织，决定域名 / 成员邮箱 / 总存储 / 每日发信收件人上限')
const visiblePlans = computed(() => plans.value.filter((p) => (p.scope || 'business') === scope.value))
const personalPlans = computed(() => plans.value.filter((p) => p.scope === 'personal'))
const businessPlans = computed(() => plans.value.filter((p) => (p.scope || 'business') === 'business'))

function yuan(cents) { return (cents / 100).toFixed(2).replace(/\.00$/, '') }
function sendLimitLabel(plan) {
  if (Number(plan.send_per_day) > 0) return plan.send_per_day
  return plan.scope === 'personal' ? '继承基础额度' : '不限'
}
function url(path) { return `${window.location.origin}${path}` }

const orgQuery = ref('')
const orgStatusFilter = ref('')
const orgPage = ref(1)
const orgTotal = ref(0)
const orgPerPage = 20
const orgPages = computed(() => Math.max(1, Math.ceil(orgTotal.value / orgPerPage)))

async function loadOrgs() {
  try {
    const { data } = await adminPlanAPI.listOrgs({
      q: orgQuery.value || undefined,
      status: orgStatusFilter.value || undefined,
      page: orgPage.value,
      per_page: orgPerPage,
    })
    orgs.value = data.items || []
    orgTotal.value = data.total || 0
  } catch { ui.error('加载组织列表失败') }
}

function searchOrgs() { orgPage.value = 1; loadOrgs() }

function deleteOrg(o) {
  ui.showConfirm('删除组织',
    `确定删除「${o.name}」？其下所有域名、邮箱、邮件、成员、订阅将一并删除，不可恢复！`,
    async () => {
      busy.value = true
      try { await orgAPI.remove(o.id); ui.success('已删除'); await loadOrgs() }
      catch (e) { ui.error(e.response?.data?.error || '删除失败') }
      finally { busy.value = false }
    })
}
function prefillGrant(o) {
  grant.org_id = o.id
  window.scrollTo({ top: 0, behavior: 'smooth' })
}
function subLabel(s) { return ({ active: '生效中', grace: '宽限期', expired: '已过期', cancelled: '已取消', '': '无' })[s] || s }
function subClass(s) {
  return s === 'active' ? 'bg-green-500/15 text-green-600 dark:text-green-400'
    : s === 'grace' ? 'bg-amber-500/15 text-amber-600 dark:text-amber-400'
    : 'bg-muted text-muted-foreground'
}
function fmtDate(d) { return new Date(d).toLocaleDateString() }
const cfg = reactive({
  org_create_min_level: 0, org_max_per_user: 3, org_grace_days: 7, org_retention_days: 30, email_cost_points: 0, transfer_cost_points: 0,
  nodeloc_payment_id: '', nodeloc_payment_token: '', nodeloc_payment_secret: '',
  epay_enabled: false, epay_api_url: '', epay_pid: '', epay_key: '', epay_pay_types: 'alipay,wxpay',
  bepusdt_enabled: false, bepusdt_api_url: '', bepusdt_token: '',
  brand_logo_url: '', org_branding_enabled: true,
})

async function loadCfg() {
  try {
    const { data } = await adminAPI.getSettings()
    for (const k of Object.keys(cfg)) {
      if (data && data[k] !== undefined && data[k] !== null) cfg[k] = data[k]
    }
  } catch { /* ignore */ }
}

async function saveCfg() {
  busy.value = true
  try {
    const payload = { ...cfg }
    // Secrets come back blank from the server; only send them when re-entered,
    // otherwise we'd wipe the stored value.
    for (const k of ['nodeloc_payment_token', 'nodeloc_payment_secret', 'epay_key', 'bepusdt_token']) {
      if (!payload[k]) delete payload[k]
    }
    await adminAPI.updateSettings(payload)
    ui.success('设置已保存')
  } catch (e) { ui.error(e.response?.data?.error || '保存失败') } finally { busy.value = false }
}

function emptyForm() {
  return {
    scope: scope.value, name: '', description: '', price_cny: 0, price_points: 0, period_days: 365,
    max_domains: 1, max_mailboxes: 5, storage_mb: 1024, send_per_day: 0, sort_order: 0, is_active: true,
  }
}
const modal = reactive({ open: false, id: null, form: emptyForm() })

async function load() {
  try { plans.value = (await adminPlanAPI.list()).data || [] } catch { ui.error('加载套餐失败') }
}

function openCreate(p) {
  if (p) {
    modal.id = p.id
    // The API stores cents; the form edits yuan.
    modal.form = { ...p, scope: p.scope || 'business', price_cny: (p.price_cny_cents || 0) / 100 }
  } else {
    modal.id = null
    modal.form = emptyForm()
  }
  modal.open = true
}

async function save() {
  busy.value = true
  try {
    const payload = { ...modal.form, price_cny_cents: Math.round((modal.form.price_cny || 0) * 100) }
    delete payload.price_cny
    if (modal.id) await adminPlanAPI.update(modal.id, payload)
    else await adminPlanAPI.create(payload)
    ui.success('已保存')
    modal.open = false
    scope.value = payload.scope
    await load()
  } catch (e) { ui.error(e.response?.data?.error || e.response?.data || '保存失败') } finally { busy.value = false }
}

function remove(p) {
  ui.showConfirm('删除套餐', `确定删除「${p.name}」？被引用时将自动改为停用。`, async () => {
    busy.value = true
    try { await adminPlanAPI.remove(p.id); await load() } catch { ui.error('删除失败') } finally { busy.value = false }
  })
}

async function grantSub() {
  busy.value = true
  try {
    await adminPlanAPI.grantSubscription(grant.org_id, { plan_id: grant.plan_id, period_days: grant.period_days || 0 })
    ui.success('订阅已开通/续期')
    grant.org_id = ''; grant.plan_id = ''; grant.period_days = 0
    await loadOrgs()
  } catch (e) { ui.error(e.response?.data?.error || e.response?.data || '开通失败') } finally { busy.value = false }
}

async function grantUserSub() {
  busy.value = true
  try {
    await adminPlanAPI.grantUserSubscription(userGrant.user_id, { plan_id: userGrant.plan_id, period_days: userGrant.period_days || 0 })
    ui.success('个人套餐已开通/续期')
    userGrant.user_id = ''; userGrant.plan_id = ''; userGrant.period_days = 0
  } catch (e) { ui.error(e.response?.data?.error || e.response?.data || '开通失败') } finally { busy.value = false }
}

function revokeUserSub() {
  ui.showConfirm('取消个人订阅', `确定取消该用户的个人套餐？配额将回落到等级配额。`, async () => {
    busy.value = true
    try {
      await adminPlanAPI.revokeUserSubscription(userGrant.user_id)
      ui.success('已取消')
      userGrant.user_id = ''
    } catch (e) { ui.error(e.response?.data?.error || '取消失败') } finally { busy.value = false }
  }, { confirmText: '确认取消' })
}

onMounted(() => { load(); loadCfg(); loadOrgs() })
</script>
