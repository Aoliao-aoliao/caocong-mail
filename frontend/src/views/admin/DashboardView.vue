<template>
  <div class="dashboard-page">
    <div class="dashboard-head">
      <div>
        <h1>平台概览</h1>
        <p>按概览面板查看账号、邮件和运行状态。</p>
      </div>
      <button @click="loadDashboard" class="refresh-btn">
        <svg :class="{ 'animate-spin': loading }" class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
          <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M4 4v5h.582m15.356 2A8.001 8.001 0 004.582 9m0 0H9m11 11v-5h-.581m0 0a8.003 8.003 0 01-15.357-2m15.357 2H15" />
        </svg>
        刷新
      </button>
    </div>

    <div v-if="loading && !stats" class="dashboard-skeleton">
      <div class="number">
        <div v-for="i in 4" :key="i" class="skeleton-card"></div>
      </div>
      <div class="picture">
        <div class="skeleton-panel"></div>
        <div class="skeleton-panel"></div>
      </div>
      <div class="picture-cs">
        <div class="skeleton-panel"></div>
        <div class="skeleton-panel"></div>
      </div>
    </div>

    <div v-else-if="stats" class="analysis">
      <div class="number">
        <div v-for="card in statCards" :key="card.key" class="number-item">
          <div class="top">
            <div class="left">
              <div>{{ card.title }}</div>
              <div class="stat-value">{{ card.value }}</div>
            </div>
            <div class="right">
              <div class="count-icon">{{ card.icon }}</div>
            </div>
          </div>
          <div class="delete-ratio">
            <div>{{ card.hintLabel }} <span class="normal">{{ card.hintValue }}</span></div>
            <div>{{ card.hintLabel2 }} <span class="deleted">{{ card.hintValue2 }}</span></div>
          </div>
        </div>
      </div>

      <div class="picture">
        <div class="picture-item">
          <div class="title">邮件状态</div>
          <div class="panel-body status-panel">
            <div class="status-ring">
              <svg viewBox="0 0 120 120" class="ring-svg -rotate-90">
                <circle cx="60" cy="60" r="42" stroke="currentColor" stroke-width="12" class="ring-track" />
                <circle cx="60" cy="60" r="42" stroke="#6d4aff" stroke-width="12" fill="none" stroke-linecap="round" :stroke-dasharray="`${mailSuccessStroke} ${mailStrokeGap}`" />
                <circle cx="60" cy="60" r="42" stroke="#ef4444" stroke-width="12" fill="none" stroke-linecap="round" :stroke-dasharray="`${mailFailureStroke} ${mailStrokeGap}`" :stroke-dashoffset="`-${mailSuccessStroke}`" />
              </svg>
              <div class="ring-center">
                <div class="ring-label">今日邮件</div>
                <div class="ring-value">{{ stats.mails_today }}</div>
              </div>
            </div>

            <div class="status-list">
              <div v-for="item in mailStatusItems" :key="item.label" class="status-row">
                <div class="status-row-top">
                  <div class="status-name">
                    <span class="status-dot" :style="{ backgroundColor: item.color }"></span>
                    <span>{{ item.label }}</span>
                  </div>
                  <span class="status-count">{{ item.value }}</span>
                </div>
                <div class="status-bar">
                  <div class="status-bar-inner" :style="{ width: `${item.percent}%`, backgroundColor: item.color }"></div>
                </div>
              </div>
            </div>
          </div>
        </div>

        <div class="picture-item">
          <div class="title">运行状态</div>
          <div class="panel-body runtime-cards runtime-cards-only">
            <div v-for="item in runtimeCards" :key="item.label" class="runtime-card runtime-card-large">
              <div class="runtime-card-title">{{ item.label }}</div>
              <div class="runtime-card-value">{{ item.value }}</div>
              <div class="runtime-card-desc">{{ item.desc }}</div>
            </div>
          </div>
        </div>
      </div>

      <div class="picture-cs">
        <div class="picture-cs-item">
          <div class="title">核心指标对比</div>
          <div class="panel-body compare-panel">
            <div v-for="item in compareItems" :key="item.label" class="compare-row">
              <div class="compare-top">
                <span>{{ item.label }}</span>
                <span>{{ item.value }}</span>
              </div>
              <div class="compare-track">
                <div class="compare-fill" :style="{ width: `${item.percent}%`, background: item.gradient }"></div>
              </div>
            </div>
          </div>
        </div>

        <div class="picture-cs-item">
          <div class="title">今日发件</div>
          <div class="panel-body gauge-panel">
            <div class="gauge-wrap">
              <svg viewBox="0 0 200 120" class="gauge-svg">
                <path d="M 25 110 A 75 75 0 0 1 175 110" fill="none" stroke="rgba(148,163,184,0.45)" stroke-width="12" stroke-linecap="round" />
                <path d="M 25 110 A 75 75 0 0 1 175 110" fill="none" stroke="#6d4aff" stroke-width="12" stroke-linecap="round" :stroke-dasharray="`${gaugeStroke} ${gaugeGap}`" />
                <g v-for="tick in gaugeTicks" :key="tick.value">
                  <line :x1="tick.x1" :y1="tick.y1" :x2="tick.x2" :y2="tick.y2" :stroke="tick.major ? 'rgba(226,232,240,0.8)' : 'rgba(148,163,184,0.45)'" :stroke-width="tick.major ? 2.2 : 1.2" stroke-linecap="round" />
                </g>
                <line x1="100" y1="110" :x2="needle.x" :y2="needle.y" stroke="#8b6cff" stroke-width="4" stroke-linecap="round" />
                <circle cx="100" cy="110" r="6" fill="#8b6cff" />
              </svg>
              <div class="gauge-center">
                <div class="gauge-label">次数</div>
                <div class="gauge-value">{{ stats.mails_today }}</div>
              </div>
            </div>
          </div>
        </div>
      </div>

      <div class="picture-cs top-senders-row">
        <div class="picture-cs-item top-senders-panel">
          <div class="title">今日发件 Top10</div>
          <div class="panel-body top-senders-body">
            <div v-if="topSenders.length === 0" class="top-senders-empty">今日暂无发件记录</div>
            <div v-else class="status-list">
              <div v-for="(item, idx) in topSenders" :key="item.address" class="status-row">
                <div class="status-row-top">
                  <div class="status-name">
                    <span class="sender-rank">{{ idx + 1 }}</span>
                    <span class="sender-addr" :title="item.address">{{ item.address }}</span>
                  </div>
                  <span class="status-count">
                    {{ item.sent }}
                    <span v-if="item.failed" class="sender-failed">失败 {{ item.failed }}</span>
                  </span>
                </div>
                <div class="status-bar">
                  <div class="status-bar-inner" :style="{ width: `${item.percent}%`, backgroundColor: '#6d4aff' }"></div>
                </div>
              </div>
            </div>
          </div>
        </div>
      </div>

      <div class="feature-grid">
        <div v-for="panel in featurePanels" :key="panel.key" class="feature-item">
          <div class="feature-head">
            <span class="feature-icon" :style="{ background: panel.bg, color: panel.color }">{{ panel.icon }}</span>
            <span class="feature-title">{{ panel.title }}</span>
          </div>
          <div class="feature-metrics">
            <div v-for="metric in panel.metrics" :key="metric.label" class="feature-metric">
              <span class="feature-metric-label">{{ metric.label }}</span>
              <span class="feature-metric-value">{{ metric.value }}</span>
            </div>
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
const stats = ref(null)
const DASHBOARD_CACHE_KEY = 'admin_dashboard_cache'
const DASHBOARD_CACHE_TTL = 30 * 1000

const readDashboardCache = () => {
  try {
    const raw = sessionStorage.getItem(DASHBOARD_CACHE_KEY)
    if (!raw) return null
    const cached = JSON.parse(raw)
    if (!cached?.data || Date.now() - cached.time > DASHBOARD_CACHE_TTL) return null
    return cached.data
  } catch {
    return null
  }
}

const writeDashboardCache = (data) => {
  try {
    sessionStorage.setItem(DASHBOARD_CACHE_KEY, JSON.stringify({ time: Date.now(), data }))
  } catch {
    // Dashboard still works if browser storage is unavailable.
  }
}

const formatBytes = (bytes) => {
  if (!bytes) return '0 B'
  const k = 1024
  const sizes = ['B', 'KB', 'MB', 'GB', 'TB']
  const i = Math.floor(Math.log(bytes) / Math.log(k))
  return parseFloat((bytes / Math.pow(k, i)).toFixed(2)) + ' ' + sizes[i]
}

const statCards = computed(() => {
  if (!stats.value) return []
  return [
    { key: 'mail', title: '收件数量', value: stats.value.mails_today, icon: '✉', hintLabel: '正常', hintValue: Math.max((stats.value.mails_today || 0) - (stats.value.mails_spam || 0) - (stats.value.mails_deleted || 0), 0), hintLabel2: '删除', hintValue2: stats.value.mails_deleted || 0 },
    { key: 'send', title: '今日发送', value: stats.value.mails_sent_today || 0, icon: '➤', hintLabel: '失败', hintValue: stats.value.mails_failed || 0, hintLabel2: '通道', hintValue2: stats.value.channels_enabled || 0 },
    { key: 'mailboxes', title: '邮箱数量', value: stats.value.mailboxes_count, icon: '@', hintLabel: '正常', hintValue: stats.value.mailboxes_count, hintLabel2: '删除', hintValue2: 0 },
    { key: 'users', title: '用户数量', value: stats.value.users_count, icon: '◌', hintLabel: '正常', hintValue: stats.value.users_count, hintLabel2: '删除', hintValue2: 0 }
  ]
})

const totalMailStatus = computed(() => Math.max(stats.value?.mails_today || 0, 1))
const mailSuccess = computed(() => Math.max((stats.value?.mails_today || 0) - (stats.value?.mails_failed || 0), 0))
const mailFailure = computed(() => Math.max(stats.value?.mails_failed || 0, 0))
const mailSuccessPercent = computed(() => Math.round((mailSuccess.value / totalMailStatus.value) * 100))
const mailFailurePercent = computed(() => Math.round((mailFailure.value / totalMailStatus.value) * 100))

const circleLength = 2 * Math.PI * 42
const mailSuccessStroke = computed(() => (mailSuccessPercent.value / 100) * circleLength)
const mailFailureStroke = computed(() => (mailFailurePercent.value / 100) * circleLength)
const mailStrokeGap = computed(() => circleLength)

const mailStatusItems = computed(() => [
  { label: '正常邮件', value: mailSuccess.value, percent: mailSuccessPercent.value, color: '#6d4aff' },
  { label: '失败 / 垃圾', value: mailFailure.value, percent: mailFailurePercent.value, color: '#ef4444' }
])

const runtimeCards = computed(() => {
  if (!stats.value) return []
  return [
    { label: 'Goroutines', value: stats.value.sys_goroutines, desc: '当前并发工作协程' },
    { label: 'Heap Alloc', value: `${stats.value.sys_mem_alloc_mb} MB`, desc: '正在使用的堆内存' },
    { label: '附件存储', value: formatBytes(stats.value.storage_used), desc: '上传目录磁盘占用' }
  ]
})

const compareItems = computed(() => {
  if (!stats.value) return []
  const source = [
    { label: '注册用户数', value: stats.value.users_count, gradient: 'linear-gradient(90deg, #6d4aff, #9b83ff)' },
    { label: '邮箱数量', value: stats.value.mailboxes_count, gradient: 'linear-gradient(90deg, #7c5cff, #b6a4ff)' },
    { label: '今日处理邮件', value: stats.value.mails_today, gradient: 'linear-gradient(90deg, #5b34f2, #8b6cff)' },
    { label: '今日失败事件', value: stats.value.mails_failed, gradient: 'linear-gradient(90deg, #ef4444, #f97316)' },
    { label: '附件存储', value: Math.max(Math.round((stats.value.storage_used || 0) / 1024), 0), gradient: 'linear-gradient(90deg, #4c2fd6, #8b6cff)' }
  ]
  const max = Math.max(...source.map((item) => item.value), 1)
  return source.map((item) => ({ ...item, percent: Math.max((item.value / max) * 100, item.value > 0 ? 8 : 0) }))
})

const topSenders = computed(() => {
  const list = stats.value?.top_senders_today || []
  const max = Math.max(...list.map((s) => s.sent || 0), 1)
  return list.map((s) => ({
    address: s.address,
    sent: s.sent || 0,
    failed: s.failed || 0,
    percent: Math.max(((s.sent || 0) / max) * 100, (s.sent || 0) > 0 ? 8 : 0)
  }))
})

const featurePanels = computed(() => {
  const s = stats.value
  if (!s) return []
  return [
    {
      key: 'channels', title: '发信通道', icon: '⇄', bg: 'rgba(109,74,255,0.12)', color: '#6d4aff',
      metrics: [
        { label: '通道总数', value: s.channels_total || 0 },
        { label: '已启用', value: s.channels_enabled || 0 },
        { label: '近一小时已发', value: s.channels_hourly_sent || 0 },
        { label: '异常(有失败)', value: s.channels_failing || 0 },
        { label: '组织专属通道', value: s.channels_org || 0 }
      ]
    },
    {
      key: 'energy', title: '能量（积分）', icon: '⚡', bg: 'rgba(245,158,11,0.14)', color: '#f59e0b',
      metrics: [
        { label: '每封消耗', value: s.energy_cost_per_email || 0 },
        { label: '用户余额合计', value: s.energy_total_balance || 0 },
        { label: '今日消耗', value: s.energy_charged_today || 0 },
        { label: '累计充值积分', value: s.energy_points_sold || 0 },
        { label: '充值订单数', value: s.energy_topups || 0 }
      ]
    },
    {
      key: 'orgs', title: '企业邮局', icon: '🏢', bg: 'rgba(16,185,129,0.14)', color: '#10b981',
      metrics: [
        { label: '组织总数', value: s.orgs_total || 0 },
        { label: '活跃组织', value: s.orgs_active || 0 },
        { label: '企业邮箱', value: s.org_mailboxes || 0 },
        { label: '生效订阅', value: s.org_subs_active || 0 },
        { label: '活跃成员', value: s.org_members_active || 0 },
        { label: '可用套餐', value: s.plans_active || 0 }
      ]
    }
  ]
})

const gaugeMax = computed(() => Math.max(stats.value?.mails_today || 0, 100))
const gaugePercent = computed(() => Math.min((stats.value?.mails_today || 0) / gaugeMax.value, 1))
const gaugeLength = 236
const gaugeStroke = computed(() => gaugeLength * gaugePercent.value)
const gaugeGap = computed(() => gaugeLength)

const gaugeTicks = computed(() => {
  const ticks = []
  for (let i = 0; i <= 10; i += 1) {
    const angle = Math.PI - (Math.PI * i) / 10
    const outer = 78
    const inner = i % 2 === 0 ? 64 : 69
    const cx = 100
    const cy = 110
    ticks.push({
      value: i,
      major: i % 2 === 0,
      x1: cx + outer * Math.cos(angle),
      y1: cy - outer * Math.sin(angle),
      x2: cx + inner * Math.cos(angle),
      y2: cy - inner * Math.sin(angle)
    })
  }
  return ticks
})

const needle = computed(() => {
  const angle = Math.PI - Math.PI * gaugePercent.value
  const length = 58
  return {
    x: 100 + length * Math.cos(angle),
    y: 110 - length * Math.sin(angle)
  }
})

const loadDashboard = async (options = {}) => {
  if (!options.silent) loading.value = true
  try {
    const res = await adminAPI.getDashboard()
    stats.value = res.data
    writeDashboardCache(res.data)
  } catch {
    if (!options.silent) ui.toast('加载概览失败', 'error')
  } finally {
    if (!options.silent) loading.value = false
  }
}

onMounted(() => {
  const cached = readDashboardCache()
  if (cached) {
    stats.value = cached
    loading.value = false
    loadDashboard({ silent: true })
    return
  }
  loadDashboard()
})
</script>

<style scoped>
.dashboard-page {
  height: 100%;
  display: flex;
  flex-direction: column;
  padding: 12px;
  overflow-y: auto;
}

.dashboard-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 12px;
  padding-bottom: 10px;
  border-bottom: 1px solid hsl(var(--border));
  flex-shrink: 0;
}

.dashboard-head h1 {
  font-size: 22px;
  font-weight: 700;
  line-height: 1.2;
}

.dashboard-head p {
  font-size: 13px;
  color: hsl(var(--muted-foreground));
  margin-top: 4px;
}

.refresh-btn {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  padding: 8px 14px;
  border-radius: 10px;
  background: hsl(var(--accent));
  color: hsl(var(--accent-foreground));
  font-size: 13px;
}

.analysis,
.dashboard-skeleton {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.number {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 12px;
  flex-shrink: 0;
}

.number-item,
.picture-item,
.picture-cs-item,
.skeleton-card,
.skeleton-panel {
  border: 1px solid hsl(var(--border));
  background: hsl(var(--card));
  border-radius: 12px;
}

.number-item {
  padding: 16px 18px;
  min-height: 104px;
  display: flex;
  flex-direction: column;
  justify-content: space-between;
}

.top {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
}

.left {
  min-width: 0;
}

.stat-value {
  margin-top: 10px;
  font-size: 20px;
  line-height: 1;
}

.count-icon {
  width: 42px;
  height: 42px;
  border-radius: 10px;
  background: rgba(109, 74, 255, 0.12);
  color: #6d4aff;
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 18px;
}

.delete-ratio {
  display: flex;
  align-items: center;
  gap: 16px;
  font-size: 12px;
  margin-top: 10px;
}

.normal {
  color: #69db5d;
}

.deleted {
  color: #ff5c57;
}

.picture,
.picture-cs {
  display: grid;
  gap: 12px;
  /* the column flex parent is viewport-bound; without this the panels shrink
     below their content and visually overlap the row beneath */
  flex-shrink: 0;
}

.picture {
  grid-template-columns: 0.95fr 1.55fr;
}

.picture-cs {
  grid-template-columns: 1.55fr 0.95fr;
}

.picture-item,
.picture-cs-item {
  padding: 14px 16px;
  min-height: max(220px, min(30vh, 300px));
  display: flex;
  flex-direction: column;
}

.title {
  font-size: 16px;
  font-weight: 600;
  margin-bottom: 10px;
  flex-shrink: 0;
}

.panel-body {
  flex: 1;
  min-height: 0;
}

.status-panel {
  display: flex;
  align-items: center;
  gap: 18px;
}

.status-ring {
  position: relative;
  width: 132px;
  height: 132px;
  flex-shrink: 0;
}

.ring-svg {
  width: 100%;
  height: 100%;
}

.ring-track {
  color: rgba(148, 163, 184, 0.25);
  fill: none;
}

.ring-center {
  position: absolute;
  inset: 0;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
}

.ring-label {
  font-size: 12px;
  color: hsl(var(--muted-foreground));
}

.ring-value {
  font-size: 24px;
  line-height: 1;
  margin-top: 6px;
}

.status-list {
  flex: 1;
  display: flex;
  flex-direction: column;
  justify-content: center;
  gap: 12px;
}

.status-row-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  font-size: 13px;
}

.status-name {
  display: flex;
  align-items: center;
  gap: 8px;
}

.status-dot {
  width: 10px;
  height: 10px;
  border-radius: 999px;
}

.status-count {
  color: hsl(var(--muted-foreground));
}

.status-bar,
.compare-track {
  margin-top: 8px;
  height: 10px;
  border-radius: 999px;
  overflow: hidden;
  background: rgba(148, 163, 184, 0.2);
}

.status-bar-inner,
.compare-fill {
  height: 100%;
  border-radius: 999px;
}

.top-senders-row {
  grid-template-columns: 1fr;
}

.top-senders-panel {
  height: auto;
  min-height: 0;
}

.top-senders-body {
  flex: 1;
  overflow-y: auto;
}

.top-senders-body .status-list {
  justify-content: flex-start;
}

.top-senders-body .status-name {
  flex: 1;
  min-width: 0;
}

.sender-rank {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 20px;
  height: 20px;
  border-radius: 6px;
  flex-shrink: 0;
  background: rgba(109, 74, 255, 0.15);
  color: #6d4aff;
  font-size: 12px;
  font-weight: 700;
}

.sender-addr {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.sender-failed {
  margin-left: 8px;
  color: #ef4444;
  font-weight: 500;
}

.status-count {
  white-space: nowrap;
  flex-shrink: 0;
}

.top-senders-empty {
  color: hsl(var(--muted-foreground));
  font-size: 14px;
  padding: 16px 0;
  text-align: center;
}

.runtime-cards {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 10px;
  height: 100%;
}

.runtime-cards-only {
  align-items: stretch;
}

.runtime-card {
  border: 1px solid hsl(var(--border));
  border-radius: 10px;
  padding: 12px;
  display: flex;
  flex-direction: column;
  justify-content: center;
}

.runtime-card-title {
  font-size: 12px;
  font-weight: 600;
}

.runtime-card-value {
  font-size: 24px;
  line-height: 1.1;
  margin-top: 8px;
}

.runtime-card-desc {
  font-size: 11px;
  color: hsl(var(--muted-foreground));
  margin-top: 6px;
}

.runtime-card-large {
  min-height: 0;
}

.compare-panel {
  display: flex;
  flex-direction: column;
  justify-content: center;
  gap: 12px;
}

.compare-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  font-size: 13px;
}

.gauge-panel {
  display: flex;
  align-items: center;
  justify-content: center;
}

.gauge-wrap {
  position: relative;
  width: 170px;
  height: 170px;
}

.gauge-svg {
  width: 100%;
  height: 100%;
}

.gauge-center {
  position: absolute;
  inset: 0;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: flex-end;
  padding-bottom: 28px;
}

.gauge-label {
  font-size: 12px;
  color: hsl(var(--muted-foreground));
}

.gauge-value {
  font-size: 34px;
  line-height: 1;
  margin-top: 4px;
}

.feature-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 12px;
  flex-shrink: 0;
}

.feature-item {
  border: 1px solid hsl(var(--border));
  background: hsl(var(--card));
  border-radius: 12px;
  padding: 14px 16px;
  display: flex;
  flex-direction: column;
}

.feature-head {
  display: flex;
  align-items: center;
  gap: 10px;
  margin-bottom: 12px;
}

.feature-icon {
  width: 34px;
  height: 34px;
  border-radius: 9px;
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 16px;
  flex-shrink: 0;
}

.feature-title {
  font-size: 15px;
  font-weight: 600;
}

.feature-metrics {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.feature-metric {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  font-size: 13px;
  padding: 6px 0;
  border-bottom: 1px dashed hsl(var(--border));
}

.feature-metric:last-child {
  border-bottom: none;
}

.feature-metric-label {
  color: hsl(var(--muted-foreground));
}

.feature-metric-value {
  font-weight: 600;
  font-variant-numeric: tabular-nums;
}

.skeleton-card {
  min-height: 104px;
}

.skeleton-panel {
  height: min(30vh, 300px);
  min-height: 220px;
  background: hsl(var(--accent) / 0.25);
}

@media (max-width: 1400px) {
  .number,
  .picture,
  .picture-cs,
  .feature-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@media (max-width: 900px) {
  .number,
  .picture,
  .picture-cs,
  .runtime-cards,
  .feature-grid {
    grid-template-columns: 1fr;
  }

  .status-panel {
    flex-direction: column;
    justify-content: center;
  }
}
</style>
