<template>
  <div class="flex-1 overflow-y-auto p-4 md:p-6 lg:p-8">
    <div class="max-w-6xl mx-auto space-y-6">
      <div class="flex flex-col md:flex-row md:items-center justify-between gap-4">
        <div>
          <h1 class="text-2xl font-bold tracking-tight">用户管理</h1>
          <p class="text-sm text-muted-foreground mt-1">查看账号状态、配额覆盖和高风险管理操作。</p>
        </div>
        <div class="flex items-center gap-2">
          <div class="relative">
            <svg class="absolute left-2.5 top-2.5 h-4 w-4 text-muted-foreground" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M21 21l-6-6m2-5a7 7 0 11-14 0 7 7 0 0114 0z"/></svg>
            <input v-model="searchQuery" @keyup.enter="doSearch" type="text" placeholder="搜索用户名或邮箱..." class="pl-9 pr-4 py-2 text-sm bg-background border border-input rounded-md focus:ring-1 focus:ring-primary focus:outline-none w-full md:w-64">
          </div>
          <button @click="doSearch" class="btn btn-outline btn-sm">
            <svg class="w-4 h-4 mr-1.5" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M4 4v5h.582m15.356 2A8.001 8.001 0 004.582 9m0 0H9m11 11v-5h-.581m0 0a8.003 8.003 0 01-15.357-2m15.357 2H15"/></svg>
            刷新
          </button>
        </div>
      </div>

      <div class="bg-card border border-border rounded-lg p-4 shadow-sm">
        <div class="flex flex-col md:flex-row md:items-center gap-3">
          <select v-model="statusFilter" @change="applyFilters" class="px-3 py-2 text-sm bg-background border border-input rounded-md focus:ring-1 focus:ring-primary focus:outline-none">
            <option value="">全部状态</option>
            <option value="active">仅启用</option>
            <option value="disabled">仅禁用</option>
          </select>
          <select v-model="adminFilter" @change="applyFilters" class="px-3 py-2 text-sm bg-background border border-input rounded-md focus:ring-1 focus:ring-primary focus:outline-none">
            <option value="">全部角色</option>
            <option value="true">仅管理员</option>
            <option value="false">仅普通用户</option>
          </select>
          <select v-model="sortBy" @change="applyFilters" class="px-3 py-2 text-sm bg-background border border-input rounded-md focus:ring-1 focus:ring-primary focus:outline-none">
            <option value="created_at">按注册时间</option>
            <option value="username">按用户名</option>
            <option value="email">按邮箱</option>
            <option value="level">按系统配额等级</option>
          </select>
          <button @click="toggleSortOrder" class="btn btn-outline btn-sm">
            {{ sortOrder === 'desc' ? '倒序' : '正序' }}
          </button>
          <select v-model.number="limit" @change="applyFilters" class="px-3 py-2 text-sm bg-background border border-input rounded-md focus:ring-1 focus:ring-primary focus:outline-none">
            <option :value="20">20 / 页</option>
            <option :value="50">50 / 页</option>
            <option :value="100">100 / 页</option>
          </select>
        </div>
      </div>

      <div class="bg-card border border-border rounded-lg overflow-hidden shadow-sm relative">
        <div v-if="loading" class="p-12 text-center text-muted-foreground flex flex-col justify-center items-center gap-3">
          <svg class="animate-spin h-6 w-6 text-primary" xmlns="http://www.w3.org/2000/svg" fill="none" viewBox="0 0 24 24"><circle class="opacity-25" cx="12" cy="12" r="10" stroke="currentColor" stroke-width="4"></circle><path class="opacity-75" fill="currentColor" d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4zm2 5.291A7.962 7.962 0 014 12H0c0 3.042 1.135 5.824 3 7.938l3-2.647z"></path></svg>
          <span class="text-sm">正在加载用户列表...</span>
        </div>

        <div v-else-if="users.length === 0" class="p-12 text-center text-muted-foreground">
          当前筛选条件下没有匹配用户。
        </div>

        <div v-else class="divide-y divide-border">
          <div v-for="u in users" :key="u.id" class="group">
            <div class="flex items-center justify-between p-4 hover:bg-accent/30 transition-colors cursor-pointer" @click="toggleExpand(u)">
              <div class="flex min-w-0 items-center gap-4">
                <div class="w-10 h-10 rounded-full bg-primary/10 flex items-center justify-center text-primary font-bold flex-shrink-0">
                  {{ u.username ? u.username.charAt(0).toUpperCase() : 'U' }}
                </div>
                <div class="min-w-0 flex-1">
                  <div class="flex items-center gap-2 mb-1 flex-wrap">
                    <span class="font-semibold text-foreground truncate">{{ u.username }}</span>
                    <span v-if="u.is_admin" class="px-1.5 py-0.5 text-[10px] uppercase font-bold text-violet-700 bg-violet-100 dark:text-violet-400 dark:bg-violet-900/30 rounded">管理员</span>
                    <span v-if="!u.is_active" class="px-1.5 py-0.5 text-[10px] uppercase font-bold text-red-700 bg-red-100 dark:text-red-400 dark:bg-red-900/30 rounded">已禁用</span>
                    <span class="px-1.5 py-0.5 text-[10px] font-bold text-slate-700 bg-slate-100 dark:text-slate-300 dark:bg-slate-800 rounded">{{ accountIdentityLabel(u) }}</span>
                    <span v-if="nodeLocLevelLabel(u)" class="px-1.5 py-0.5 text-[10px] font-bold text-purple-700 bg-purple-100 dark:text-purple-400 dark:bg-purple-900/30 rounded">{{ nodeLocLevelLabel(u) }}</span>
                    <span v-if="Number.isFinite(Number(u.level)) && Number(u.level) >= 0" class="px-1.5 py-0.5 text-[10px] font-bold text-sky-700 bg-sky-100 dark:text-sky-300 dark:bg-sky-900/30 rounded" title="系统内部使用的配额模板等级">系统配额 {{ formatSystemQuotaLevel(u.level) }}</span>
                    <span class="px-1.5 py-0.5 text-[10px] font-bold text-amber-700 bg-amber-100 dark:text-amber-400 dark:bg-amber-900/30 rounded" title="剩余能量">⚡ {{ u.points_balance ?? 0 }}</span>
                  </div>
                  <div class="text-xs text-muted-foreground truncate">{{ recoveryEmailSummary(u) }} &middot; 时区 {{ u.timezone || '默认' }}</div>
                </div>
              </div>
              <div class="flex items-center gap-4 flex-shrink-0">
                <div class="hidden sm:block text-right">
                  <div class="text-xs text-muted-foreground mb-0.5">创建时间</div>
                  <div class="text-sm font-medium pr-2">{{ formatDate(u.created_at) }}</div>
                </div>
                <button class="w-8 h-8 rounded hover:bg-accent flex items-center justify-center transition-transform duration-300">
                  <svg :class="{ 'rotate-180': expandedUser?.id === u.id }" class="w-4 h-4 text-muted-foreground transition-transform" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2"><path stroke-linecap="round" stroke-linejoin="round" d="M19 9l-7 7-7-7"/></svg>
                </button>
              </div>
            </div>

            <transition name="slide">
              <div v-if="expandedUser?.id === u.id" class="px-4 pb-4 md:px-14 bg-accent/5 border-t border-border overflow-hidden">
                <div class="mt-4 bg-card border border-border p-5 rounded-md space-y-6 shadow-sm">
                  <div class="flex flex-wrap items-center justify-between gap-4 border-b border-border pb-4">
                    <h3 class="text-sm font-medium">管理操作</h3>
                    <div class="flex items-center gap-2 flex-wrap">
                      <button @click="doImpersonate(u.id)" class="px-3 py-1.5 text-xs font-semibold bg-violet-500/10 text-violet-600 dark:text-violet-400 border border-violet-500/20 rounded hover:bg-violet-500/20 transition-colors flex items-center gap-1.5">
                        <svg class="w-3.5 h-3.5" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M15 12a3 3 0 11-6 0 3 3 0 016 0z"/><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M2.458 12C3.732 7.943 7.523 5 12 5c4.478 0 8.268 2.943 9.542 7-1.274 4.057-5.064 7-9.542 7-4.477 0-8.268-2.943-9.542-7z"/></svg>
                        代入登录
                      </button>
                      <button v-if="normalizedProvider(u) === 'local'" @click="openPasswordModal(u.id)" class="px-3 py-1.5 text-xs font-semibold bg-amber-500/10 text-amber-600 dark:text-amber-400 border border-amber-500/20 rounded hover:bg-amber-500/20 transition-colors flex items-center gap-1.5">
                        <svg class="w-3.5 h-3.5" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M15 7a2 2 0 012 2m4 0a6 6 0 01-7.743 5.743L11 17H9v2H7v2H4a1 1 0 01-1-1v-2.586a1 1 0 01.293-.707l5.964-5.964A6 6 0 1121 9z"/></svg>
                        重置密码
                      </button>
                      <span v-else class="px-3 py-1.5 text-xs text-muted-foreground bg-muted/50 border border-border rounded">
                        密码由 {{ providerDisplayName(normalizedProvider(u)) }} 登录平台管理
                      </span>
                      <button @click="doReset2FA(u.id)" class="px-3 py-1.5 text-xs font-semibold bg-secondary text-foreground border border-border rounded hover:bg-accent transition-colors">重置 2FA</button>
                      <button @click="doForceLogout(u.id)" class="px-3 py-1.5 text-xs font-semibold bg-secondary text-foreground border border-border rounded hover:bg-accent transition-colors">强制下线</button>
                      <button @click="openDeleteModal(u.id, u.username)" class="px-3 py-1.5 text-xs font-semibold bg-destructive/10 text-destructive border border-destructive/20 rounded hover:bg-destructive/20 transition-colors flex items-center gap-1.5 ml-2">
                        <svg class="w-3.5 h-3.5" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M19 7l-.867 12.142A2 2 0 0116.138 21H7.862a2 2 0 01-1.995-1.858L5 7m5 4v6m4-6v6m1-10V4a1 1 0 00-1-1h-4a1 1 0 00-1 1v3M4 7h16"/></svg>
                        永久删除
                      </button>
                    </div>
                  </div>

                  <div class="grid grid-cols-1 lg:grid-cols-2 gap-8">
                    <div>
                      <h3 class="text-sm font-medium mb-3 text-muted-foreground">账号控制</h3>
                      <div class="flex flex-col gap-3">
                        <label class="flex items-center justify-between p-2 rounded hover:bg-accent/50 cursor-pointer border border-transparent hover:border-border transition-colors">
                          <span class="text-sm font-medium">账号启用</span>
                          <input v-model="editForm.is_active" type="checkbox" class="w-4 h-4 rounded border-input text-primary focus:ring-primary">
                        </label>
                        <label class="flex items-center justify-between p-2 rounded hover:bg-accent/50 cursor-pointer border border-transparent hover:border-border transition-colors">
                          <span class="text-sm font-medium text-destructive">管理员</span>
                          <input v-model="editForm.is_admin" type="checkbox" class="w-4 h-4 rounded border-input text-primary focus:ring-primary relative z-10">
                        </label>
                        <div class="flex items-center justify-between gap-4 p-2 rounded border border-transparent">
                          <span class="text-sm font-medium">注册来源</span>
                          <span class="text-xs text-muted-foreground text-right">{{ accountIdentityLabel(u) }}</span>
                        </div>
                        <div v-if="hasNodeLocIdentity(u)" class="flex items-center justify-between gap-4 p-2 rounded border border-transparent">
                          <span class="text-sm font-medium">NodeLoc 实际等级</span>
                          <span class="text-xs text-muted-foreground text-right">{{ nodeLocLevelLabel(u) }}</span>
                        </div>
                        <div class="flex items-center justify-between p-2 rounded border border-transparent">
                          <span class="text-sm font-medium">系统配额等级</span>
                          <div class="flex items-center gap-2">
                            <input v-model.number="editForm.level" type="number" min="0" max="4" step="1" class="w-20 px-2 py-1 text-sm bg-background border border-border rounded focus:outline-none focus:ring-1 focus:ring-primary text-center">
                            <span class="text-xs text-muted-foreground">{{ formatSystemQuotaLevel(editForm.level) }}</span>
                          </div>
                        </div>
                      </div>
                    </div>

                    <div class="bg-background rounded border border-border p-4">
                      <h3 class="text-sm font-medium mb-3 text-muted-foreground flex items-center gap-2">
                        <svg class="w-4 h-4 text-green-500 animate-pulse" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M9 19v-6a2 2 0 00-2-2H5a2 2 0 00-2 2v6a2 2 0 002 2h2a2 2 0 002-2zm0 0V9a2 2 0 012-2h2a2 2 0 012 2v10m-6 0a2 2 0 002 2h2a2 2 0 002-2m0 0V5a2 2 0 012-2h2a2 2 0 012 2v14a2 2 0 01-2 2h-2a2 2 0 01-2-2z"/></svg>
                        用量概览
                      </h3>
                      <div v-if="statsLoading" class="text-xs text-muted-foreground flex items-center gap-2 py-2">
                        <svg class="animate-spin h-3 w-3" viewBox="0 0 24 24"><circle class="opacity-25" cx="12" cy="12" r="10" stroke="currentColor" stroke-width="4" fill="none"></circle><path class="opacity-75" fill="currentColor" d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4z"></path></svg>
                        正在加载用量数据...
                      </div>
                      <div v-else-if="userStats" class="space-y-4">
                        <div class="space-y-1">
                          <div class="flex justify-between text-xs"><span>邮箱数</span><span class="font-mono">{{ userStats.mailbox_count }}</span></div>
                          <div class="h-1.5 w-full bg-accent rounded overflow-hidden"><div class="h-full bg-violet-500/80 rounded" :style="{ width: Math.min((userStats.mailbox_count / Math.max(userStats.effective_mailbox_limit || 1, 1)) * 100, 100) + '%' }"></div></div>
                        </div>
                        <div class="space-y-1">
                          <div class="flex justify-between text-xs"><span>已用存储</span><span class="font-mono">{{ formatBytes(userStats.storage_bytes) }}</span></div>
                          <div class="h-1.5 w-full bg-accent rounded overflow-hidden"><div class="h-full bg-purple-500/80 rounded" :style="{ width: Math.min((userStats.storage_bytes / (Math.max(userStats.effective_storage_mb || 1, 1) * 1024 * 1024)) * 100, 100) + '%' }"></div></div>
                        </div>
                        <div class="space-y-1">
                          <div class="flex justify-between text-xs"><span>今日发信收件人</span><span class="font-mono">{{ personalRecipientsSentToday }} / {{ userStats.effective_send_per_day }}</span></div>
                          <div class="h-1.5 w-full bg-accent rounded overflow-hidden"><div class="h-full bg-green-500/80 rounded" :style="{ width: Math.min((personalRecipientsSentToday / Math.max(userStats.effective_send_per_day || 1, 1)) * 100, 100) + '%' }"></div></div>
                        </div>

                        <div class="pt-3 border-t border-border space-y-2">
                          <h4 class="text-xs font-medium flex items-center gap-1.5">⚡ 能量钱包</h4>
                          <div class="grid grid-cols-3 gap-2 text-center">
                            <div><div class="text-[10px] text-muted-foreground">剩余能量</div><div class="text-sm font-bold text-amber-600 dark:text-amber-400">{{ userStats.energy_balance ?? 0 }}</div></div>
                            <div><div class="text-[10px] text-muted-foreground">累计充值</div><div class="text-sm font-bold text-green-600 dark:text-green-400">{{ userStats.energy_topup_total ?? 0 }}</div></div>
                            <div><div class="text-[10px] text-muted-foreground">累计消耗</div><div class="text-sm font-bold text-red-600 dark:text-red-400">{{ userStats.energy_charged_total ?? 0 }}</div></div>
                          </div>
                          <div v-if="(userStats.energy_topups || []).length" class="space-y-1">
                            <div class="text-[11px] font-medium text-muted-foreground">充值记录</div>
                            <div v-for="(t, i) in userStats.energy_topups" :key="'t' + i" class="flex justify-between text-[11px] gap-2">
                              <span class="truncate">{{ formatDate(t.created_at) }} <span :class="t.status === 'completed' ? 'text-green-500' : 'text-muted-foreground'">[{{ topupStatusLabel(t.status) }}]</span></span>
                              <span class="font-mono flex-shrink-0 text-green-600 dark:text-green-400">+{{ t.amount_points }}</span>
                            </div>
                          </div>
                          <div v-if="(userStats.energy_ledger || []).length" class="space-y-1">
                            <div class="text-[11px] font-medium text-muted-foreground">能量明细（最近 20 条）</div>
                            <div v-for="(l, i) in userStats.energy_ledger" :key="'l' + i" class="flex justify-between text-[11px] gap-2">
                              <span class="truncate pr-2">{{ formatDate(l.created_at) }} · {{ l.note || ledgerTypeLabel(l.type) }}</span>
                              <span class="font-mono flex-shrink-0" :class="l.delta >= 0 ? 'text-green-600 dark:text-green-400' : 'text-red-600 dark:text-red-400'">{{ l.delta >= 0 ? '+' : '' }}{{ l.delta }}</span>
                            </div>
                          </div>
                          <div v-if="!(userStats.energy_topups || []).length && !(userStats.energy_ledger || []).length" class="text-[11px] text-muted-foreground">暂无充值或消耗记录</div>
                        </div>
                      </div>
                      <div v-else class="text-xs text-red-500 py-2">加载用量数据失败。</div>
                    </div>
                  </div>

                  <div class="pt-4 border-t border-border">
                    <h3 class="text-sm font-medium mb-3 flex items-center gap-2">
                      配额覆盖
                      <span class="text-[10px] bg-accent px-1.5 py-0.5 rounded text-muted-foreground font-normal">留空则使用系统默认值</span>
                    </h3>
                    <div class="grid grid-cols-1 md:grid-cols-3 gap-4">
                      <div class="space-y-1.5">
                        <label class="text-xs text-muted-foreground">存储上限 (MB)</label>
                        <input v-model.number="editForm.quota_storage_mb_override" type="number" placeholder="不限" class="w-full px-3 py-2 text-sm bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-ring">
                      </div>
                      <div class="space-y-1.5">
                        <label class="text-xs text-muted-foreground">邮箱上限</label>
                        <input v-model.number="editForm.quota_mailboxes_override" type="number" placeholder="不限" class="w-full px-3 py-2 text-sm bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-ring">
                      </div>
                      <div class="space-y-1.5">
                        <label class="text-xs text-muted-foreground">每日发送上限</label>
                        <input v-model.number="editForm.quota_send_per_day_override" type="number" placeholder="不限" class="w-full px-3 py-2 text-sm bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-ring">
                      </div>
                    </div>
                  </div>

                  <div class="pt-4 border-t border-border flex justify-end gap-3">
                    <button @click="expandedUser = null" class="px-4 py-2 text-sm border border-border rounded-md hover:bg-accent transition-colors">关闭</button>
                    <button @click="saveUser(u.id)" :disabled="saving" class="px-5 py-2 text-sm bg-primary text-primary-foreground font-medium rounded-md hover:bg-primary/90 transition-colors flex items-center gap-2 shadow-sm">
                      <svg v-if="saving" class="animate-spin h-3.5 w-3.5 text-white" fill="none" viewBox="0 0 24 24"><circle class="opacity-25" cx="12" cy="12" r="10" stroke="currentColor" stroke-width="4"></circle><path class="opacity-75" fill="currentColor" d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4zm2 5.291A7.962 7.962 0 014 12H0c0 3.042 1.135 5.824 3 7.938l3-2.647z"></path></svg>
                      保存变更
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

    <Teleport to="body">
      <transition name="fade">
        <div v-if="showConfirmModal" class="fixed inset-0 z-[100] flex items-center justify-center bg-background/80 backdrop-blur-sm px-4">
          <div class="bg-card w-full max-w-md rounded-xl shadow-lg ring-1 ring-border p-6 shadow-xl relative" @click.stop>
            <h2 class="text-lg font-bold mb-1">{{ confirmModalConfig.title }}</h2>
            <p class="text-sm text-foreground mb-5 leading-relaxed">{{ confirmModalConfig.message }}</p>
            <div class="flex justify-end gap-3 mt-2">
              <button @click="showConfirmModal = false" class="px-4 py-2 text-sm border border-border rounded-md hover:bg-accent transition-colors">取消</button>
              <button @click="executeConfirmAction" class="px-4 py-2 text-sm bg-primary text-primary-foreground font-medium rounded-md hover:bg-primary/90 transition-colors">{{ confirmModalConfig.confirmText }}</button>
            </div>
          </div>
        </div>
      </transition>

      <transition name="fade">
        <div v-if="showPwdModal" class="fixed inset-0 z-[100] flex items-center justify-center bg-background/80 backdrop-blur-sm px-4">
          <div class="bg-card w-full max-w-md rounded-xl shadow-lg ring-1 ring-border p-6 shadow-xl relative" @click.stop>
            <h2 class="text-lg font-bold mb-1">重置密码</h2>
            <p class="text-xs text-muted-foreground mb-5">Enter a new password for this account. This action takes effect immediately.</p>
            <input v-model="newPassword" type="text" placeholder="请输入至少 8 位的新密码" class="w-full px-3 py-2 text-sm bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-primary mb-6">
            <div class="flex justify-end gap-3 mt-2">
              <button @click="showPwdModal = false" class="px-4 py-2 text-sm border border-border rounded-md hover:bg-accent transition-colors">取消</button>
              <button @click="confirmResetPassword" :disabled="!newPassword || newPassword.length < 8 || isProcessing" class="px-4 py-2 text-sm bg-primary text-primary-foreground font-medium rounded-md hover:bg-primary/90 transition-colors disabled:opacity-50">确认重置</button>
            </div>
          </div>
        </div>
      </transition>

      <transition name="fade">
        <div v-if="showDelModal" class="fixed inset-0 z-[100] flex items-center justify-center bg-background/80 backdrop-blur-sm px-4">
          <div class="bg-card w-full max-w-md rounded-xl shadow-lg ring-1 ring-border p-6 shadow-xl relative" @click.stop>
            <div class="flex items-center gap-3 text-destructive mb-2">
              <svg class="w-6 h-6" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2"><path stroke-linecap="round" stroke-linejoin="round" d="M12 9v2m0 4h.01m-6.938 4h13.856c1.54 0 2.502-1.667 1.732-3L13.732 4c-.77-1.333-2.694-1.333-3.464 0L3.34 16c-.77 1.333.192 3 1.732 3z"/></svg>
              <h2 class="text-lg font-bold">永久删除用户</h2>
            </div>
            <p class="text-sm text-foreground mb-4 font-semibold">你将永久删除 {{ targetDelUsername }}。</p>
            <div class="bg-destructive/10 border border-destructive/20 text-destructive p-3 rounded-md text-xs leading-relaxed mb-5">
              这会永久删除该用户账号及其名下邮箱数据，操作不可撤销。
            </div>
            <div class="flex justify-end gap-3 mt-2">
              <button @click="showDelModal = false" class="px-4 py-2 text-sm border border-border rounded-md hover:bg-accent transition-colors">取消</button>
              <button @click="confirmDeleteUser" class="px-4 py-2 text-sm bg-destructive text-destructive-foreground font-medium rounded-md shadow-xl hover:bg-destructive/90 transition-colors hover:scale-[1.02] active:scale-95 duration-200">删除用户</button>
            </div>
          </div>
        </div>
      </transition>
    </Teleport>
  </div>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue'
import { useRoute } from 'vue-router'
import { adminAPI } from '@/api'
import { useUIStore } from '@/stores/ui'
import { appPath } from '@/utils/appUrl'
import {
  findNodeLocBinding,
  hasNodeLocIdentity as userHasNodeLocIdentity,
  nodeLocLevelCode,
  normalizeAccountProvider,
} from '@/utils/accountIdentity'

const ui = useUIStore()
const route = useRoute()
const loading = ref(true)
const saving = ref(false)
const users = ref([])
const totalUsers = ref(0)
const page = ref(1)
const limit = ref(50)
const searchQuery = ref('')
const statusFilter = ref('')
const adminFilter = ref('')
const sortBy = ref('created_at')
const sortOrder = ref('desc')
const totalPages = computed(() => Math.ceil(totalUsers.value / limit.value))
const expandedUser = ref(null)
const userStats = ref(null)
const personalRecipientsSentToday = computed(() => Number(userStats.value?.recipients_sent_today ?? userStats.value?.mails_sent_today ?? 0))
const statsLoading = ref(false)
const showPwdModal = ref(false)
const targetPwdUserId = ref('')
const newPassword = ref('')
const isProcessing = ref(false)
const showConfirmModal = ref(false)
const confirmModalConfig = ref({ title: '', message: '', confirmText: '', action: null })
const showDelModal = ref(false)
const targetDelUserId = ref('')
const targetDelUsername = ref('')
const editForm = ref({ is_active: true, is_admin: false, level: 0, quota_storage_mb_override: null, quota_mailboxes_override: null, quota_send_per_day_override: null })

function openConfirmModal(title, message, confirmText, action) {
  confirmModalConfig.value = { title, message, confirmText, action }
  showConfirmModal.value = true
}

async function executeConfirmAction() {
  if (confirmModalConfig.value.action) await confirmModalConfig.value.action()
  showConfirmModal.value = false
}

const prevPage = () => { if (page.value > 1) { page.value -= 1; loadData() } }
const nextPage = () => { if (page.value < totalPages.value) { page.value += 1; loadData() } }
const doSearch = () => { page.value = 1; loadData() }
const applyFilters = () => { page.value = 1; loadData() }
const toggleSortOrder = () => { sortOrder.value = sortOrder.value === 'desc' ? 'asc' : 'desc'; page.value = 1; loadData() }

async function loadData() {
  try {
    loading.value = true
    const res = await adminAPI.getUsers({
      q: searchQuery.value,
      status: statusFilter.value,
      admin: adminFilter.value,
      sort: sortBy.value,
      order: sortOrder.value,
      limit: limit.value,
      offset: (page.value - 1) * limit.value
    })
    if (res.data && res.data.users) {
      users.value = res.data.users
      totalUsers.value = res.data.total
    } else {
      users.value = res.data || []
      totalUsers.value = users.value.length
    }
  } catch (err) {
    ui.toast('加载用户列表失败', 'error')
  } finally {
    loading.value = false
  }
}

async function toggleExpand(user) {
  if (expandedUser.value?.id === user.id) {
    expandedUser.value = null
    return
  }
  expandedUser.value = user
  userStats.value = null
  statsLoading.value = true
  editForm.value = {
    is_active: user.is_active ?? true,
    is_admin: user.is_admin ?? false,
    level: user.level ?? 0,
    quota_storage_mb_override: user.quota_storage_mb_override,
    quota_mailboxes_override: user.quota_mailboxes_override,
    quota_send_per_day_override: user.quota_send_per_day_override
  }
  try {
    const res = await adminAPI.getUserStats(user.id)
    userStats.value = res.data
  } catch (err) {
    console.warn('Failed fetching user stats', err)
  } finally {
    statsLoading.value = false
  }
}

function doImpersonate(id) {
  openConfirmModal(
    '代入登录用户',
    '这会用目标用户的短期令牌替换你当前的登录状态，仅用于排查该账号的实际状态。',
    '继续',
    async () => {
      try {
        const res = await adminAPI.impersonate(id)
        if (res.data?.user) {
          localStorage.removeItem('access_token')
          if (res.data?.user) localStorage.setItem('user', JSON.stringify(res.data.user))
          ui.toast('已签发代入登录令牌', 'success')
          setTimeout(() => { window.location.href = appPath('/') }, 1000)
        }
      } catch {
        ui.toast('代入登录失败', 'error')
      }
    }
  )
}

function doReset2FA(id) {
  openConfirmModal(
    '重置 2FA',
    '这会移除该用户当前的双重验证配置，之后用户可仅凭密码登录，直到再次绑定为止。',
    '重置 2FA',
    async () => {
      try {
        await adminAPI.reset2FA(id)
        ui.toast('双重验证已重置', 'success')
      } catch {
        ui.toast('重置 2FA 失败', 'error')
      }
    }
  )
}

function doForceLogout(id) {
  openConfirmModal(
    '强制下线',
    '这会撤销该用户当前会话，并立即将其登出。',
    '强制下线',
    async () => {
      try {
        await adminAPI.forceLogout(id)
        ui.toast('用户已被强制下线', 'success')
      } catch {
        ui.toast('强制下线失败', 'error')
      }
    }
  )
}

function openPasswordModal(id) {
  targetPwdUserId.value = id
  newPassword.value = generateSecurePassword()
  showPwdModal.value = true
}

function generateSecurePassword(length = 20) {
  const alphabet = 'ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789!@#$%'
  const values = new Uint32Array(length)
  crypto.getRandomValues(values)
  return Array.from(values, (value) => alphabet[value % alphabet.length]).join('')
}

async function confirmResetPassword() {
  if (!newPassword.value || newPassword.value.length < 8) return
  isProcessing.value = true
  try {
    await adminAPI.resetPassword(targetPwdUserId.value, newPassword.value)
    ui.toast('密码重置成功', 'success')
    showPwdModal.value = false
  } catch {
    ui.toast('重置密码失败', 'error')
  } finally {
    isProcessing.value = false
  }
}

function openDeleteModal(id, username) {
  targetDelUserId.value = id
  targetDelUsername.value = username
  showDelModal.value = true
}

async function confirmDeleteUser() {
  try {
    await adminAPI.deleteUser(targetDelUserId.value)
    ui.toast(`已删除用户 ${targetDelUsername.value}`, 'success')
    showDelModal.value = false
    expandedUser.value = null
    loadData()
  } catch (e) {
    ui.toast(`删除用户失败：${e.response?.data?.error || ''}`, 'error')
  }
}

async function saveUser(id) {
  if (saving.value) return
  const selectedLevel = editForm.value.level
  if (!Number.isInteger(selectedLevel) || selectedLevel < 0 || selectedLevel > 4) {
    ui.toast('系统配额等级必须是 L0 到 L4', 'error')
    return
  }
  saving.value = true
  try {
    const payload = { ...editForm.value, level: selectedLevel }
    for (const key of ['quota_storage_mb_override', 'quota_mailboxes_override', 'quota_send_per_day_override']) {
      if (payload[key] === '' || payload[key] === undefined) payload[key] = null
    }
    await adminAPI.updateUser(id, payload)
    ui.toast('用户设置已保存', 'success')
    expandedUser.value = null
    await loadData()
  } catch (err) {
    ui.toast(`保存失败：${err.response?.data?.error || err.message}`, 'error')
  } finally {
    saving.value = false
  }
}

function formatBytes(bytes) {
  if (!bytes) return '0 B'
  const k = 1024
  const sizes = ['B', 'KB', 'MB', 'GB']
  const i = Math.floor(Math.log(bytes) / Math.log(k))
  return `${parseFloat((bytes / Math.pow(k, i)).toFixed(2))} ${sizes[i]}`
}

function formatDate(isoStr) {
  if (!isoStr) return '-'
  return new Intl.DateTimeFormat('en-US', { year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' }).format(new Date(isoStr))
}

function topupStatusLabel(status) {
  return { completed: '已完成', pending: '待支付', failed: '失败', expired: '已过期' }[status] || status
}

function ledgerTypeLabel(type) {
  return { topup: '充值', send_charge: '发信扣费', transfer_charge: '转让扣费', refund: '退费', admin_adjust: '管理员调整' }[type] || type
}

function normalizedProvider(user) {
  return normalizeAccountProvider(user)
}

function nodeLocBindingFor(user) {
  return findNodeLocBinding(user)
}

function hasNodeLocIdentity(user) {
  return userHasNodeLocIdentity(user)
}

function providerLabel(provider) {
  const normalized = String(provider || '').trim().toLowerCase()
  if (!normalized || normalized === 'local') return '普通账号'
  if (normalized === 'nodeloc') return 'NodeLoc 账号'
  if (normalized === 'google') return 'Google 账号'
  if (normalized === 'github') return 'GitHub 账号'
  if (normalized === 'microsoft') return 'Microsoft 账号'
  return `${provider} 账号`
}

function providerDisplayName(provider) {
  const normalized = String(provider || '').trim().toLowerCase()
  if (normalized === 'nodeloc') return 'NodeLoc'
  if (normalized === 'google') return 'Google'
  if (normalized === 'github') return 'GitHub'
  if (normalized === 'microsoft') return 'Microsoft'
  return String(provider || '第三方平台')
}

function accountIdentityLabel(user) {
  return providerLabel(normalizedProvider(user))
}

function formatNodeLocExternalLevel(levelCode) {
  switch (String(levelCode || '').trim().toLowerCase()) {
    case 'tl0':
      return '青铜会员 (TL0)'
    case 'tl1':
      return '白银会员 (TL1)'
    case 'tl2':
      return '黄金会员 (TL2)'
    case 'tl3':
      return '铂金会员 (TL3)'
    case 'tl4':
      return '钻石会员 (TL4)'
    case 'tl5':
      return '王者会员 (TL5)'
    case 'tl6':
      return '无双会员 (TL6)'
    case 'tl7':
      return '荣耀会员 (TL7)'
    case 'tl8':
      return '传奇会员 (TL8)'
    default:
      return String(levelCode || '').trim().toUpperCase()
  }
}

function nodeLocLevelLabel(user) {
  if (!hasNodeLocIdentity(user)) return ''
  const levelCode = nodeLocLevelCode(user)
  return levelCode ? formatNodeLocExternalLevel(levelCode) : '等级待同步'
}

function formatSystemQuotaLevel(level) {
  const normalized = Number(level ?? 0)
  if (!Number.isFinite(normalized)) return 'L0'
  return `L${normalized}`
}

function recoveryEmailSummary(user) {
  const email = String(user?.email || '').trim()
  const provider = normalizedProvider(user)
  if (provider !== 'local') {
    const platform = providerDisplayName(provider)
    return email
      ? `${email}（由 ${platform} 登录平台管理）`
      : `由 ${platform} 登录平台管理`
  }
  if (!email) return '未设置找回邮箱'
  return `${email}（${user?.email_verified === true ? '已验证' : '待验证'}）`
}

onMounted(() => {
  // Allow deep-linking from other admin pages (e.g. mailboxes) to pre-filter a user.
  const q = route.query.q
  if (typeof q === 'string' && q.trim()) {
    searchQuery.value = q.trim()
  }
  loadData()
})
</script>

<style scoped>
.slide-enter-active, .slide-leave-active { transition: all 0.3s cubic-bezier(0.16, 1, 0.3, 1); max-height: 800px; opacity: 1; }
.slide-enter-from, .slide-leave-to { max-height: 0; opacity: 0; }
.fade-enter-active, .fade-leave-active { transition: opacity 0.2s; }
.fade-enter-from, .fade-leave-to { opacity: 0; }
</style>
