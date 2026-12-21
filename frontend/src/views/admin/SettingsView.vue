<template>
  <div class="flex-1 overflow-y-auto p-4 md:p-6 lg:p-8">
    <div class="max-w-4xl mx-auto space-y-6">
      <div class="flex items-center justify-between mb-8">
        <div>
          <h1 class="text-2xl font-bold tracking-tight">系统设置</h1>
          <p class="text-sm text-muted-foreground mt-1">管理注册、配额、协议限制、TLS 以及站点公告。</p>
        </div>
      </div>

      <div v-if="loading" class="bg-card border border-border rounded-lg p-12 flex justify-center items-center text-muted-foreground z-10">
        正在加载系统设置...
      </div>

      <div v-else class="space-y-4">
        <section class="bg-card border border-border rounded-lg overflow-hidden">
          <button @click="toggleSection('basic')" class="w-full p-5 border-b border-border bg-accent/20 flex items-center justify-between text-left">
            <h2 class="text-base font-semibold">基础设置</h2>
            <svg :class="['w-4 h-4 text-muted-foreground transition-transform', openSections.basic ? 'rotate-180' : '']" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M19 9l-7 7-7-7"/></svg>
          </button>
          <div v-if="openSections.basic" class="p-5 space-y-5">
            <div class="flex items-center justify-between">
              <div>
                <div class="text-sm font-medium">开放注册</div>
                <div class="text-xs text-muted-foreground mt-0.5">允许新用户在平台上自行注册账号。</div>
              </div>
              <label class="relative inline-flex items-center cursor-pointer">
                <input type="checkbox" v-model="settings.registration_enabled" class="sr-only peer">
                <div class="w-9 h-5 bg-input rounded-full peer peer-checked:bg-primary after:content-[''] after:absolute after:top-[2px] after:left-[2px] after:bg-white after:border after:rounded-full after:h-4 after:w-4 after:transition-all peer-checked:after:translate-x-full"></div>
              </label>
            </div>
            <div class="flex items-center justify-between">
              <div>
                <div class="text-sm font-medium">发信需要临时申请</div>
                <div class="text-xs text-muted-foreground mt-0.5">开启后，禁止发信域名下的用户需先申请临时发信权限并经管理员审批；关闭后，用户可直接消耗能量发信。</div>
              </div>
              <label class="relative inline-flex items-center cursor-pointer">
                <input type="checkbox" v-model="settings.send_requires_approval" class="sr-only peer">
                <div class="w-9 h-5 bg-input rounded-full peer peer-checked:bg-primary after:content-[''] after:absolute after:top-[2px] after:left-[2px] after:bg-white after:border after:rounded-full after:h-4 after:w-4 after:transition-all peer-checked:after:translate-x-full"></div>
              </label>
            </div>
            <div class="space-y-2">
              <label class="block text-sm font-medium">邮件服务器主机名</label>
              <input type="text" v-model="settings.mail_server_hostname" placeholder="mail.your-domain.com" class="w-full px-3 py-2 bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-ring text-sm">
            </div>
            <div class="space-y-2">
              <label class="block text-sm font-medium">默认域名</label>
              <input type="text" v-model="settings.default_domain" placeholder="your-domain.com" class="w-full px-3 py-2 bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-ring text-sm">
            </div>
            <div class="flex justify-end pt-1">
              <button @click="saveSection('basic', '基础设置')" :disabled="savingSection === 'basic'" class="btn btn-primary px-5">
                {{ savingSection === 'basic' ? '保存中...' : '保存基础设置' }}
              </button>
            </div>
          </div>
        </section>

        <section class="bg-card border border-border rounded-lg overflow-hidden">
          <button @click="toggleSection('signup')" class="w-full p-5 border-b border-border bg-accent/20 flex items-center justify-between text-left">
            <div>
              <h2 class="text-base font-semibold">注册与 SMTP 认证邮件</h2>
              <p class="text-xs text-muted-foreground mt-1">注册验证策略，以及验证码、密码重置和找回邮箱邮件使用的独立 SMTP 通道。</p>
            </div>
            <svg :class="['w-4 h-4 text-muted-foreground transition-transform', openSections.signup ? 'rotate-180' : '']" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M19 9l-7 7-7-7"/></svg>
          </button>
          <div v-if="openSections.signup" class="p-5 space-y-5">
            <div class="flex items-center justify-between">
              <div>
                <div class="text-sm font-medium">邮箱验证后才能注册</div>
                <div class="text-xs text-muted-foreground mt-0.5">开启后，注册需先收取验证码；验证通过才会真正创建账号。关闭后填写表单即注册成功。</div>
              </div>
              <label class="relative inline-flex items-center cursor-pointer">
                <input type="checkbox" v-model="settings.email_verification_enabled" class="sr-only peer">
                <div class="w-9 h-5 bg-input rounded-full peer peer-checked:bg-primary after:content-[''] after:absolute after:top-[2px] after:left-[2px] after:bg-white after:border after:rounded-full after:h-4 after:w-4 after:transition-all peer-checked:after:translate-x-full"></div>
              </label>
            </div>
            <div class="grid grid-cols-1 md:grid-cols-3 gap-4">
              <div class="space-y-2">
                <label class="block text-sm font-medium">验证码有效期（分钟）</label>
                <input type="number" min="1" v-model.number="settings.email_code_ttl_minutes" class="w-full px-3 py-2 bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-ring text-sm">
              </div>
              <div class="space-y-2">
                <label class="block text-sm font-medium">重发间隔（秒）</label>
                <input type="number" min="1" v-model.number="settings.email_code_resend_seconds" class="w-full px-3 py-2 bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-ring text-sm">
              </div>
              <div class="space-y-2">
                <label class="block text-sm font-medium">同一邮箱每日上限</label>
                <input type="number" min="1" v-model.number="settings.email_code_daily_limit" class="w-full px-3 py-2 bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-ring text-sm">
              </div>
            </div>
            <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
              <div class="space-y-2">
                <label class="block text-sm font-medium">同一 IP 每小时注册上限</label>
                <input type="number" min="1" v-model.number="settings.registration_ip_hourly_limit" class="w-full px-3 py-2 bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-ring text-sm">
              </div>
              <div class="space-y-2">
                <label class="block text-sm font-medium">同一 IP 每日注册上限</label>
                <input type="number" min="1" v-model.number="settings.registration_ip_daily_limit" class="w-full px-3 py-2 bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-ring text-sm">
              </div>
            </div>
            <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
              <div class="md:col-span-2 flex items-center justify-between rounded-lg border border-border bg-accent/20 p-4">
                <div>
                  <div class="text-sm font-medium">启用系统 SMTP</div>
                  <div class="text-xs text-muted-foreground mt-0.5">认证邮件只走这里配置的 SMTP；发送失败时不会改用本服务器直发。</div>
                </div>
                <label class="relative inline-flex items-center cursor-pointer">
                  <input type="checkbox" v-model="settings.system_smtp_enabled" class="sr-only peer">
                  <div class="w-9 h-5 bg-input rounded-full peer peer-checked:bg-primary after:content-[''] after:absolute after:top-[2px] after:left-[2px] after:bg-white after:border after:rounded-full after:h-4 after:w-4 after:transition-all peer-checked:after:translate-x-full"></div>
                </label>
              </div>
              <div class="space-y-2">
                <label class="block text-sm font-medium">SMTP 服务器</label>
                <input type="text" v-model.trim="settings.system_smtp_host" placeholder="smtpdm-ap-southeast-1.aliyuncs.com" autocomplete="off" class="w-full px-3 py-2 bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-ring text-sm">
              </div>
              <div class="grid grid-cols-2 gap-3">
                <div class="space-y-2">
                  <label class="block text-sm font-medium">端口</label>
                  <input type="number" min="1" max="65535" v-model.number="settings.system_smtp_port" class="w-full px-3 py-2 bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-ring text-sm">
                </div>
                <div class="space-y-2">
                  <label class="block text-sm font-medium">加密方式</label>
                  <select v-model="settings.system_smtp_security" class="w-full px-3 py-2 bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-ring text-sm">
                    <option value="ssl">SSL/TLS</option>
                    <option value="starttls">STARTTLS</option>
                  </select>
                </div>
              </div>
              <div class="space-y-2">
                <label class="block text-sm font-medium">SMTP 用户名</label>
                <input type="text" v-model.trim="settings.system_smtp_username" placeholder="admin@no-reply.nodk.de" autocomplete="off" class="w-full px-3 py-2 bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-ring text-sm">
              </div>
              <div class="space-y-2">
                <label class="block text-sm font-medium">SMTP 密码</label>
                <input type="password" v-model="settings.system_smtp_password" :placeholder="settings.system_smtp_password_configured ? '已配置，留空则保留原密码' : '填写 SMTP 专用密码'" autocomplete="new-password" class="w-full px-3 py-2 bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-ring text-sm">
                <p class="text-xs text-muted-foreground">{{ settings.system_smtp_password_configured ? '密码已配置并加密保存。' : '尚未配置密码。' }}</p>
              </div>
              <div class="space-y-2">
                <label class="block text-sm font-medium">系统发件人地址</label>
                <input type="email" v-model.trim="settings.system_mail_from" placeholder="admin@no-reply.nodk.de" class="w-full px-3 py-2 bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-ring text-sm">
                <p class="text-xs text-muted-foreground">填写 SMTP 服务商已验证并允许发信的完整地址。</p>
              </div>
              <div class="space-y-2">
                <label class="block text-sm font-medium">发件人显示名</label>
                <input type="text" v-model="settings.system_mail_from_name" placeholder="草丛 Mail" class="w-full px-3 py-2 bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-ring text-sm">
              </div>
              <div class="space-y-2">
                <label class="block text-sm font-medium">品牌名称</label>
                <input type="text" v-model="settings.brand_name" placeholder="草丛 Mail" class="w-full px-3 py-2 bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-ring text-sm">
              </div>
              <div class="space-y-2">
                <label class="block text-sm font-medium">官网地址</label>
                <input type="text" v-model="settings.brand_site_url" placeholder="https://example.com" class="w-full px-3 py-2 bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-ring text-sm">
              </div>
            </div>
            <div class="rounded-lg border border-border bg-accent/20 p-4 space-y-3">
              <div class="text-sm">配置状态：<span :class="systemSMTPConfigured ? 'text-emerald-500' : 'text-amber-500'">{{ systemSMTPConfigured ? '完整' : '未完成' }}</span></div>
              <div class="flex flex-col sm:flex-row gap-3">
                <input type="email" v-model.trim="smtpTestRecipient" placeholder="接收测试邮件的邮箱" class="flex-1 px-3 py-2 bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-ring text-sm">
                <button @click="testSystemSMTP" :disabled="testingSMTP || !systemSMTPConfigured" class="btn btn-secondary px-5">
                  {{ testingSMTP ? '测试并保存中...' : '测试成功后保存' }}
                </button>
              </div>
              <p class="text-xs text-muted-foreground">系统会先用当前表单的候选配置发送测试邮件，只有发送成功后才保存；测试失败不会替换原配置。</p>
            </div>
            <div class="flex justify-end pt-1">
              <button @click="saveSection('signup', '注册与 SMTP 认证邮件')" :disabled="savingSection === 'signup'" class="btn btn-primary px-5">
                {{ savingSection === 'signup' ? '保存中...' : '保存 SMTP 与注册设置' }}
              </button>
            </div>
          </div>
        </section>

        <section class="bg-card border border-border rounded-lg overflow-hidden">
          <button @click="toggleSection('turnstile')" class="w-full p-5 border-b border-border bg-accent/20 flex items-center justify-between text-left">
            <div>
              <h2 class="text-base font-semibold">人机验证 (Cloudflare Turnstile)</h2>
              <p class="text-xs text-muted-foreground mt-1">在登录和注册表单前加一道人机校验，拦截脚本批量注册与密码撞库。</p>
            </div>
            <svg :class="['w-4 h-4 text-muted-foreground transition-transform', openSections.turnstile ? 'rotate-180' : '']" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M19 9l-7 7-7-7"/></svg>
          </button>
          <div v-if="openSections.turnstile" class="p-5 space-y-5">
            <div class="flex items-center justify-between">
              <div>
                <div class="text-sm font-medium">启用人机验证</div>
                <div class="text-xs text-muted-foreground mt-0.5">启用前必须填好两个密钥；配置不完整时登录和注册会安全拒绝并提示管理员。</div>
              </div>
              <label class="relative inline-flex items-center cursor-pointer">
                <input type="checkbox" v-model="settings.turnstile_enabled" class="sr-only peer">
                <div class="w-9 h-5 bg-input rounded-full peer peer-checked:bg-primary after:content-[''] after:absolute after:top-[2px] after:left-[2px] after:bg-white after:border after:rounded-full after:h-4 after:w-4 after:transition-all peer-checked:after:translate-x-full"></div>
              </label>
            </div>
            <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
              <div class="space-y-2">
                <label class="block text-sm font-medium">站点密钥 (Site Key)</label>
                <input type="text" v-model="settings.turnstile_site_key" placeholder="0x4AAAAA..." class="w-full px-3 py-2 bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-ring text-sm">
                <p class="text-xs text-muted-foreground">公开值，会下发到登录页用于渲染验证组件。</p>
              </div>
              <div class="space-y-2">
                <label class="block text-sm font-medium">密钥 (Secret Key)</label>
                <input type="password" v-model="settings.turnstile_secret_key" :placeholder="settings.turnstile_secret_key_configured ? '已配置，留空则保留原密钥' : '0x4AAAAA...'" class="w-full px-3 py-2 bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-ring text-sm">
                <p class="text-xs text-muted-foreground">当前状态：{{ settings.turnstile_secret_key_configured ? '已配置' : '未配置' }}（仅服务端使用，不会返回给浏览器）</p>
              </div>
            </div>
            <div class="rounded-lg border border-border bg-accent/20 p-4 text-xs text-muted-foreground space-y-1">
              <div>密钥在 Cloudflare 控制台 → Turnstile 中创建，站点域名需包含本系统的访问域名。</div>
              <div>若 Cloudflare 不可达，登录会返回 503 而非放行。万一被挡在门外，可在服务器 .env 中设置 <code class="font-mono">TURNSTILE_ENABLED=false</code> 后重启后端解除。</div>
            </div>
            <div class="flex justify-end pt-1">
              <button @click="saveSection('turnstile', '人机验证')" :disabled="savingSection === 'turnstile'" class="btn btn-primary px-5">
                {{ savingSection === 'turnstile' ? '保存中...' : '保存人机验证设置' }}
              </button>
            </div>
          </div>
        </section>

        <section class="bg-card border border-border rounded-lg overflow-hidden">
          <button @click="toggleSection('reservedMailboxes')" class="w-full p-5 border-b border-border bg-accent/20 flex items-center justify-between text-left">
            <div>
              <h2 class="text-base font-semibold">系统保留邮箱名前缀</h2>
              <p class="text-xs text-muted-foreground mt-1">这些前缀不能被普通用户注册，用来防止冒充管理员、运维、安全和系统通知邮箱。</p>
            </div>
            <svg :class="['w-4 h-4 text-muted-foreground transition-transform', openSections.reservedMailboxes ? 'rotate-180' : '']" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M19 9l-7 7-7-7"/></svg>
          </button>
          <div v-if="openSections.reservedMailboxes" class="p-5 space-y-4">
            <div class="flex flex-wrap gap-2">
              <span
                v-for="prefix in reservedMailboxPrefixes"
                :key="prefix"
                class="inline-flex items-center rounded-md border border-border bg-muted px-2.5 py-1 text-xs font-mono text-muted-foreground"
              >
                {{ prefix }}
              </span>
            </div>
            <p class="text-xs text-muted-foreground">
              规则由后端强制执行；邮箱可用性检查、创建邮箱、首次第三方登录自动创建邮箱都会使用同一份列表。
            </p>
          </div>
        </section>

        <section class="bg-card border border-border rounded-lg overflow-hidden">
          <button @click="toggleSection('quotaDefaults')" class="w-full p-5 border-b border-border bg-accent/20 flex items-center justify-between text-left">
            <div>
              <h2 class="text-base font-semibold">默认配额</h2>
              <p class="text-xs text-muted-foreground mt-1">这些值会作为默认值，除非用户单独设置了覆盖配额。</p>
            </div>
            <svg :class="['w-4 h-4 text-muted-foreground transition-transform', openSections.quotaDefaults ? 'rotate-180' : '']" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M19 9l-7 7-7-7"/></svg>
          </button>
          <div v-if="openSections.quotaDefaults" class="p-5 space-y-5">
            <div class="grid grid-cols-1 md:grid-cols-2 gap-6">
              <div class="space-y-2">
                <label class="block text-sm font-medium">存储空间（MB）</label>
                <input type="number" v-model.number="settings.default_quota_storage_mb" class="w-full px-3 py-2 bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-ring text-sm">
              </div>
              <div class="space-y-2">
                <label class="block text-sm font-medium">邮箱数量上限</label>
                <input type="number" v-model.number="settings.default_quota_mailboxes" class="w-full px-3 py-2 bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-ring text-sm">
              </div>
              <div class="space-y-2">
                <label class="block text-sm font-medium">每日发信收件人上限</label>
                <input type="number" min="0" max="10000000" v-model.number="settings.default_quota_send_per_day" class="w-full px-3 py-2 bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-ring text-sm">
              </div>
            </div>
            <div class="flex justify-end pt-1">
              <button @click="saveSection('quotaDefaults', '默认配额')" :disabled="savingSection === 'quotaDefaults'" class="btn btn-primary px-5">
                {{ savingSection === 'quotaDefaults' ? '保存中...' : '保存默认配额' }}
              </button>
            </div>
          </div>
        </section>

        <section class="bg-card border border-border rounded-lg overflow-hidden">
          <button @click="toggleSection('quotaLevels')" class="w-full p-5 border-b border-border bg-accent/20 flex items-center justify-between text-left">
            <div>
              <h2 class="text-base font-semibold">系统配额等级模板</h2>
              <p class="text-xs text-muted-foreground mt-1">所有账号都按本站的 L0-L4 配额档位执行。NodeLoc 的 TL 等级需要先经过下方映射，不能直接视为本站等级。</p>
            </div>
            <svg :class="['w-4 h-4 text-muted-foreground transition-transform', openSections.quotaLevels ? 'rotate-180' : '']" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M19 9l-7 7-7-7"/></svg>
          </button>
          <div v-if="openSections.quotaLevels" class="p-5 space-y-5">
            <div class="rounded-lg border border-border overflow-hidden">
              <div class="hidden md:grid md:grid-cols-[1.1fr,1fr,1fr,1fr] gap-4 px-4 py-3 bg-accent/20 text-xs font-medium text-muted-foreground">
                <div>系统配额等级</div>
                <div>存储空间 (MB)</div>
                <div>邮箱数量上限</div>
                <div>每日发信收件人上限</div>
              </div>
              <div v-for="level in quotaLevels" :key="level.key" class="border-t border-border first:border-t-0 px-4 py-4">
                <div class="grid grid-cols-1 md:grid-cols-[1.1fr,1fr,1fr,1fr] gap-4 items-start">
                  <div class="space-y-1">
                    <div class="text-sm font-medium">{{ level.label }}</div>
                    <div class="text-xs text-muted-foreground">{{ level.desc }}</div>
                  </div>
                  <div class="space-y-2">
                    <label class="block text-xs font-medium text-muted-foreground md:hidden">存储空间 (MB)</label>
                    <input type="number" v-model.number="settings.quota_level_templates[level.key].storage_mb" class="w-full px-3 py-2 bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-ring text-sm">
                  </div>
                  <div class="space-y-2">
                    <label class="block text-xs font-medium text-muted-foreground md:hidden">邮箱数量上限</label>
                    <input type="number" v-model.number="settings.quota_level_templates[level.key].mailboxes" class="w-full px-3 py-2 bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-ring text-sm">
                  </div>
                  <div class="space-y-2">
                    <label class="block text-xs font-medium text-muted-foreground md:hidden">每日发信收件人上限</label>
                    <input type="number" min="0" max="10000000" v-model.number="settings.quota_level_templates[level.key].send_per_day" class="w-full px-3 py-2 bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-ring text-sm">
                  </div>
                </div>
              </div>
            </div>
            <div class="flex justify-end pt-1">
              <button @click="saveSection('quotaLevels', '系统配额等级模板')" :disabled="savingSection === 'quotaLevels'" class="btn btn-primary px-5">
                {{ savingSection === 'quotaLevels' ? '保存中...' : '保存配额模板' }}
              </button>
            </div>
          </div>
        </section>

        <section class="bg-card border border-border rounded-lg overflow-hidden">
          <button @click="toggleSection('externalRules')" class="w-full p-5 border-b border-border bg-accent/20 flex items-center justify-between text-left">
            <div>
              <h2 class="text-base font-semibold">第三方等级规则</h2>
              <p class="text-xs text-muted-foreground mt-1">这块专门控制“普通注册用户”和“绑定第三方等级用户”分别走什么套餐。保持平铺卡片，不需要一路往下翻。</p>
            </div>
            <svg :class="['w-4 h-4 text-muted-foreground transition-transform', openSections.externalRules ? 'rotate-180' : '']" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M19 9l-7 7-7-7"/></svg>
          </button>
          <div v-if="openSections.externalRules" class="p-5 space-y-5">
            <div class="grid grid-cols-1 xl:grid-cols-[1.2fr,0.8fr] gap-5">
              <div class="rounded-lg border border-border p-4 space-y-4">
                <div>
                  <div class="text-sm font-medium">普通注册与映射规则</div>
                  <div class="text-xs text-muted-foreground mt-1">普通注册用户先走默认系统配额等级，绑定 NodeLoc 后再按映射规则换档。</div>
                </div>
                <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
                  <div class="space-y-2">
                    <label class="block text-sm font-medium">默认系统配额等级</label>
                    <select v-model.number="settings.external_level_policy.default_local_level" class="w-full px-3 py-2 bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-ring text-sm">
                      <option v-for="level in quotaLevels" :key="`default-${level.key}`" :value="level.key">{{ level.label }}</option>
                    </select>
                  </div>
                  <div class="space-y-2">
                    <label class="block text-sm font-medium">最低信任等级</label>
                    <select v-model="settings.external_level_policy.min_external_level" class="w-full px-3 py-2 bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-ring text-sm">
                      <option value="">不限制</option>
                      <option v-for="item in externalTrustLevels" :key="`min-${item.key}`" :value="item.key">{{ item.label }}</option>
                    </select>
                    <p class="text-xs text-muted-foreground">仅限制新的 NodeLoc 注册及首次手动/自动绑定；已存在或已绑定账号仍可登录。</p>
                  </div>
                </div>
                <label class="flex items-center justify-between p-3 rounded border border-border hover:bg-accent/40 cursor-pointer">
                  <span class="text-sm font-medium">登录时同步第三方等级</span>
                  <input v-model="settings.external_level_policy.sync_on_login" type="checkbox" class="w-4 h-4 rounded border-input text-primary focus:ring-primary">
                </label>
              </div>

              <div class="rounded-lg border border-border p-4 space-y-3">
                <div>
                  <div class="text-sm font-medium">规则说明</div>
                  <div class="text-xs text-muted-foreground leading-6 mt-1">
                    普通注册用户使用“默认系统配额等级”。首次绑定 NodeLoc 时检查最低信任等级，再按下方映射表换成本站配额等级；已存在或已绑定的 NodeLoc 账号不会因后来提高最低等级而被禁止登录。最终优先级仍然是：单用户覆盖 > 第三方等级映射 > 普通默认等级 > 全局默认配额。
                  </div>
                </div>
                <div class="space-y-2">
                  <div class="text-xs text-muted-foreground">当前来源仅针对 NodeLoc 的 TL0-TL8 等级体系（2026-12-01 起为 9 档）。</div>
                </div>
              </div>
            </div>

            <div class="rounded-lg border border-border overflow-hidden">
              <div class="hidden md:grid md:grid-cols-[1.2fr,1fr,1.3fr] gap-4 px-4 py-3 bg-accent/20 text-xs font-medium text-muted-foreground">
                <div>NodeLoc 等级</div>
                <div>映射到系统配额等级</div>
                <div>说明</div>
              </div>
              <div v-for="item in externalTrustLevels" :key="item.key" class="border-t border-border first:border-t-0 px-4 py-4">
                <div class="grid grid-cols-1 md:grid-cols-[1.2fr,1fr,1.3fr] gap-4 items-start">
                  <div class="space-y-1">
                    <div class="text-sm font-medium">{{ item.label }}</div>
                    <div class="text-xs text-muted-foreground">{{ item.desc }}</div>
                  </div>
                  <div class="space-y-2">
                    <label class="block text-xs font-medium text-muted-foreground md:hidden">映射到系统配额等级</label>
                    <select v-model.number="settings.external_level_policy.mappings[item.key]" class="w-full px-3 py-2 bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-ring text-sm">
                      <option v-for="level in quotaLevels" :key="`${item.key}-${level.key}`" :value="level.key">{{ level.label }}</option>
                    </select>
                  </div>
                  <div class="text-xs text-muted-foreground leading-6">
                    会套用 {{ quotaLevels.find(level => level.key === settings.external_level_policy.mappings[item.key])?.label || '未设置' }} 对应的配额模板。
                  </div>
                </div>
              </div>
            </div>
            <div class="flex justify-end pt-1">
              <button @click="saveSection('externalRules', '第三方等级规则')" :disabled="savingSection === 'externalRules'" class="btn btn-primary px-5">
                {{ savingSection === 'externalRules' ? '保存中...' : '保存第三方规则' }}
              </button>
            </div>
          </div>
        </section>

        <section class="bg-card border border-border rounded-lg overflow-hidden">
          <button @click="toggleSection('imageHost')" class="w-full p-5 border-b border-border bg-accent/20 flex items-center justify-between text-left">
            <div>
              <h2 class="text-base font-semibold">图床默认接口</h2>
              <p class="text-xs text-muted-foreground mt-1">用户没有填写个人图床密钥时，写信里的图片默认走这里。</p>
            </div>
            <svg :class="['w-4 h-4 text-muted-foreground transition-transform', openSections.imageHost ? 'rotate-180' : '']" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M19 9l-7 7-7-7"/></svg>
          </button>
          <div v-if="openSections.imageHost" class="p-5 space-y-5">
            <div class="grid grid-cols-1 md:grid-cols-2 gap-6">
              <div class="space-y-2 md:col-span-2">
                <label class="block text-sm font-medium">上传接口 URL</label>
                <input type="text" v-model="settings.default_image_host_api_url" placeholder="https://image.adbog.com/api/v2/upload" class="w-full px-3 py-2 bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-ring text-sm">
              </div>
              <div class="space-y-2 md:col-span-2">
                <label class="block text-sm font-medium">站点默认 API Key</label>
                <input type="password" v-model="settings.default_image_host_api_key" :placeholder="settings.default_image_host_api_key_configured ? '已配置，留空则保留原 API Key' : '留空则前台会提示未配置图床'" class="w-full px-3 py-2 bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-ring text-sm">
                <p class="text-xs text-muted-foreground">当前状态：{{ settings.default_image_host_api_key_configured ? '已配置' : '未配置' }}</p>
              </div>
              <div class="space-y-2">
                <label class="block text-sm font-medium">默认存储策略 ID</label>
                <input type="text" v-model="settings.default_image_host_strategy_id" placeholder="2" class="w-full px-3 py-2 bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-ring text-sm">
              </div>
              <div class="rounded-lg border border-border bg-accent/20 p-4 text-sm text-muted-foreground">
                <div>草丛图床地址：`https://image.adbog.com`</div>
                <div class="mt-2">默认上传接口：`https://image.adbog.com/api/v2/upload`</div>
                <div class="mt-2">默认国外储存策略一般填：`2`</div>
              </div>
            </div>
            <div class="flex justify-end pt-1">
              <button @click="saveSection('imageHost', '图床默认接口')" :disabled="savingSection === 'imageHost'" class="btn btn-primary px-5">
                {{ savingSection === 'imageHost' ? '保存中..' : '保存图床默认接口' }}
              </button>
            </div>
          </div>
        </section>

        <section class="bg-card border border-border rounded-lg overflow-hidden">
          <button @click="toggleSection('attachmentStorage')" class="w-full p-5 border-b border-border bg-accent/20 flex items-center justify-between text-left">
            <div>
              <h2 class="text-base font-semibold">附件存储</h2>
              <p class="text-xs text-muted-foreground mt-1">可切换本地磁盘或 Backblaze B2 S3，并配置附件自动保留天数。</p>
            </div>
            <svg :class="['w-4 h-4 text-muted-foreground transition-transform', openSections.attachmentStorage ? 'rotate-180' : '']" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M19 9l-7 7-7-7"/></svg>
          </button>
          <div v-if="openSections.attachmentStorage" class="p-5 space-y-5">
            <div class="grid grid-cols-1 md:grid-cols-2 gap-6">
              <div class="space-y-2">
                <label class="block text-sm font-medium">存储方式</label>
                <select v-model="settings.attachment_storage_driver" class="w-full px-3 py-2 bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-ring text-sm">
                  <option value="local">本地磁盘</option>
                  <option value="s3">Backblaze B2 / S3</option>
                </select>
              </div>
              <div class="space-y-2">
                <label class="block text-sm font-medium">附件保留天数</label>
                <input type="number" min="0" v-model.number="settings.attachment_retention_days" placeholder="0 表示不自动删除" class="w-full px-3 py-2 bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-ring text-sm">
              </div>
              <div class="space-y-2 md:col-span-2">
                <label class="block text-sm font-medium">S3 Endpoint</label>
                <input type="text" v-model="settings.attachment_s3_endpoint" placeholder="https://s3.us-west-004.backblazeb2.com" class="w-full px-3 py-2 bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-ring text-sm">
              </div>
              <div class="space-y-2">
                <label class="block text-sm font-medium">Region</label>
                <input type="text" v-model="settings.attachment_s3_region" placeholder="us-west-004" class="w-full px-3 py-2 bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-ring text-sm">
              </div>
              <div class="space-y-2">
                <label class="block text-sm font-medium">Bucket</label>
                <input type="text" v-model="settings.attachment_s3_bucket" placeholder="your-bucket-name" class="w-full px-3 py-2 bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-ring text-sm">
              </div>
              <div class="space-y-2">
                <label class="block text-sm font-medium">Key ID</label>
                <input type="password" v-model="settings.attachment_s3_access_key_id" :placeholder="settings.attachment_s3_access_key_id_configured ? '已配置，留空则保留原 Key ID' : 'Backblaze applicationKeyId'" class="w-full px-3 py-2 bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-ring text-sm">
              </div>
              <div class="space-y-2">
                <label class="block text-sm font-medium">Application Key</label>
                <input type="password" v-model="settings.attachment_s3_secret_access_key" :placeholder="settings.attachment_s3_secret_access_key_configured ? '已配置，留空则保留原密钥' : 'Backblaze applicationKey'" class="w-full px-3 py-2 bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-ring text-sm">
              </div>
              <div class="space-y-2 md:col-span-2">
                <label class="block text-sm font-medium">对象前缀</label>
                <input type="text" v-model="settings.attachment_s3_prefix" placeholder="attachments" class="w-full px-3 py-2 bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-ring text-sm">
              </div>
            </div>
            <div class="rounded-lg border border-amber-500/30 bg-amber-500/10 p-4 text-sm text-amber-700 dark:text-amber-300 leading-6">
              S3 模式下设置保留天数后，系统会在保存时把同名生命周期规则写入 Backblaze B2，并由后台清理任务兜底删除过期附件。本地模式也会由后台清理任务按保留天数删除附件。超过保留期后，邮件仍在，但附件无法再下载。
            </div>
            <div class="flex justify-end pt-1">
              <button @click="saveSection('attachmentStorage', '附件存储')" :disabled="savingSection === 'attachmentStorage'" class="btn btn-primary px-5">
                {{ savingSection === 'attachmentStorage' ? '保存中...' : '保存附件存储设置' }}
              </button>
            </div>
          </div>
        </section>

        <section class="bg-card border border-border rounded-lg overflow-hidden">
          <button @click="toggleSection('telegram')" class="w-full p-5 border-b border-border bg-accent/20 flex items-center justify-between text-left">
            <div>
              <h2 class="text-base font-semibold">Telegram 通知</h2>
              <p class="text-xs text-muted-foreground mt-1">配置全站 Bot Token 后，用户即可在个人设置或引导流程中绑定 Telegram 通知。</p>
            </div>
            <svg :class="['w-4 h-4 text-muted-foreground transition-transform', openSections.telegram ? 'rotate-180' : '']" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M19 9l-7 7-7-7"/></svg>
          </button>
          <div v-if="openSections.telegram" class="p-5 space-y-5">
            <div class="space-y-2">
              <label class="block text-sm font-medium">Bot Token</label>
              <input type="password" v-model="settings.telegram_bot_token" :placeholder="settings.telegram_bot_token_configured ? '已配置，留空则保留原 Token' : '例如 123456:ABC-DEF...'" class="w-full px-3 py-2 bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-ring text-sm">
              <p class="text-xs text-muted-foreground">
                在 Telegram 里通过 @BotFather 创建机器人并复制 Token。保存后，用户绑定时会自动打开机器人并完成 Webhook 配置。
              </p>
            </div>
            <div class="rounded-lg border border-border bg-accent/20 p-4 text-sm text-muted-foreground">
              <div>当前状态：{{ settings.telegram_bot_token_configured ? '已配置' : '未配置' }}</div>
              <div class="mt-2">Token 属于敏感信息，保存后不会再次明文显示。</div>
            </div>
            <div class="flex justify-end pt-1">
              <button @click="saveSection('telegram', 'Telegram 通知')" :disabled="savingSection === 'telegram'" class="btn btn-primary px-5">
                {{ savingSection === 'telegram' ? '保存中...' : '保存 Telegram 设置' }}
              </button>
            </div>
          </div>
        </section>

        <section class="bg-card border border-border rounded-lg overflow-hidden">
          <button @click="toggleSection('sendChannels')" class="w-full p-5 border-b border-border bg-accent/20 flex items-center justify-between text-left">
            <div>
              <h2 class="text-base font-semibold">出站发信通道</h2>
              <p class="text-xs text-muted-foreground mt-1">SMTP Submission 会优先走这里，不用再只靠直连 MX。</p>
            </div>
            <svg :class="['w-4 h-4 text-muted-foreground transition-transform', openSections.sendChannels ? 'rotate-180' : '']" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M19 9l-7 7-7-7"/></svg>
          </button>
          <div v-if="openSections.sendChannels" class="p-5 space-y-5">
            <div class="rounded-lg border border-border p-4 space-y-4">
              <div class="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-4 gap-4">
                <select v-model="newChannelPreset" @change="applySendPreset(newSendChannel, newChannelPreset)" class="w-full px-3 py-2 bg-background border border-input rounded-md text-sm">
                  <option value="custom">自定义 SMTP</option>
                  <option value="resend">Resend</option>
                  <option value="sendflare">SendFlare</option>
                </select>
                <input v-if="newChannelPreset === 'custom'" v-model="newSendChannel.name" type="text" placeholder="名称" class="w-full px-3 py-2 bg-background border border-input rounded-md text-sm">
                <input v-model="newSendChannel.host" type="text" placeholder="smtp.example.com" class="w-full px-3 py-2 bg-background border border-input rounded-md text-sm">
                <input v-model.number="newSendChannel.port" type="number" placeholder="端口" class="w-full px-3 py-2 bg-background border border-input rounded-md text-sm">
                <input v-model.number="newSendChannel.priority" type="number" placeholder="优先级" class="w-full px-3 py-2 bg-background border border-input rounded-md text-sm">
                <input v-model="newSendChannel.username" type="text" placeholder="用户名" class="w-full px-3 py-2 bg-background border border-input rounded-md text-sm">
                <input v-model="newSendChannel.password" type="password" :placeholder="newChannelPreset === 'custom' ? '密码' : 'API Key'" class="w-full px-3 py-2 bg-background border border-input rounded-md text-sm">
                <input v-model="newSendChannel.from_domain" type="text" placeholder="发信域名" class="w-full px-3 py-2 bg-background border border-input rounded-md text-sm">
                <input v-model.number="newSendChannel.daily_limit" type="number" placeholder="每天上限（0=不限）" class="w-full px-3 py-2 bg-background border border-input rounded-md text-sm">
                <input v-model.number="newSendChannel.hourly_limit" type="number" placeholder="每小时上限（0=不限）" class="w-full px-3 py-2 bg-background border border-input rounded-md text-sm">
              </div>
              <p class="text-xs text-muted-foreground">提示：选 Resend / SendFlare 会自动填好主机/端口/用户名（均走 SMTP 中转），密码栏填对应的 API Key 即可（Resend：re_xxx；SendFlare：live_xxx）。发信域名留空=平台全局通道。仅发往微软的邮件会走中转。</p>
              <p class="text-xs text-muted-foreground">额度请按服务商的实际配额填「每天上限」（如 Resend 200、SendFlare 100），用满后该通道自动跳过、邮件转由其它通道或直连发出，不会撞服务商的配额报错。两个上限填 0 表示不限。</p>
              <div class="flex items-center justify-between gap-3">
                <label class="inline-flex items-center gap-2 text-sm">
                  <input v-model="newSendChannel.is_enabled" type="checkbox" class="w-4 h-4 rounded border-input">
                  <span>创建后启用</span>
                </label>
                <div class="flex gap-2">
                  <button @click="createSendChannel" :disabled="savingSection === 'sendChannelsCreate'" class="btn btn-primary px-5">
                    {{ savingSection === 'sendChannelsCreate' ? '保存中..' : '新增通道' }}
                  </button>
                </div>
              </div>
            </div>

            <div v-if="sendChannels.length === 0" class="text-sm text-muted-foreground">还没有配置出站通道。</div>
            <div v-else class="space-y-4">
              <div v-for="channel in sendChannels" :key="channel.id" class="rounded-lg border border-border p-4 space-y-4">
                <div class="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-4 gap-4">
                  <label class="block"><span class="block text-xs text-muted-foreground mb-1">名称</span>
                    <input v-model="channel.name" type="text" class="w-full px-3 py-2 bg-background border border-input rounded-md text-sm"></label>
                  <label class="block"><span class="block text-xs text-muted-foreground mb-1">主机</span>
                    <input v-model="channel.host" type="text" class="w-full px-3 py-2 bg-background border border-input rounded-md text-sm"></label>
                  <label class="block"><span class="block text-xs text-muted-foreground mb-1">端口</span>
                    <input v-model.number="channel.port" type="number" class="w-full px-3 py-2 bg-background border border-input rounded-md text-sm"></label>
                  <label class="block"><span class="block text-xs text-muted-foreground mb-1">优先级（大者优先）</span>
                    <input v-model.number="channel.priority" type="number" class="w-full px-3 py-2 bg-background border border-input rounded-md text-sm"></label>
                  <label class="block"><span class="block text-xs text-muted-foreground mb-1">用户名</span>
                    <input v-model="channel.username" type="text" class="w-full px-3 py-2 bg-background border border-input rounded-md text-sm"></label>
                  <label class="block"><span class="block text-xs text-muted-foreground mb-1">密码 / API Key</span>
                    <input v-model="channel.password" type="password" :placeholder="channel.has_password ? '留空则保留原密码' : '未设置密码'" class="w-full px-3 py-2 bg-background border border-input rounded-md text-sm"></label>
                  <label class="block"><span class="block text-xs text-muted-foreground mb-1">发信域名（留空=全局）</span>
                    <input v-model="channel.from_domain" type="text" class="w-full px-3 py-2 bg-background border border-input rounded-md text-sm"></label>
                  <label class="block"><span class="block text-xs text-muted-foreground mb-1">每天上限（0=不限）</span>
                    <input v-model.number="channel.daily_limit" type="number" class="w-full px-3 py-2 bg-background border border-input rounded-md text-sm"></label>
                  <label class="block"><span class="block text-xs text-muted-foreground mb-1">每小时上限（0=不限）</span>
                    <input v-model.number="channel.hourly_limit" type="number" class="w-full px-3 py-2 bg-background border border-input rounded-md text-sm"></label>
                </div>
                <div class="flex flex-wrap items-center justify-between gap-3">
                  <label class="inline-flex items-center gap-2 text-sm">
                    <input v-model="channel.is_enabled" type="checkbox" class="w-4 h-4 rounded border-input">
                    <span>启用</span>
                  </label>
                  <div class="text-xs text-muted-foreground">
                    今日已发 {{ channel.daily_sent || 0 }} / {{ channel.daily_limit > 0 ? channel.daily_limit : '不限' }}
                    · 本小时 {{ channel.hourly_sent || 0 }} / {{ channel.hourly_limit > 0 ? channel.hourly_limit : '不限' }}
                    · 连续失败 {{ channel.failure_count || 0 }}
                  </div>
                  <div class="flex gap-2">
                    <button @click="testSendChannel(channel)" :disabled="savingSection === `test-${channel.id}`" class="btn btn-outline px-4">{{ savingSection === `test-${channel.id}` ? '测试中..' : '测试' }}</button>
                    <button @click="saveSendChannel(channel)" :disabled="savingSection === `send-${channel.id}`" class="btn btn-primary px-4">{{ savingSection === `send-${channel.id}` ? '保存中..' : '保存' }}</button>
                    <button @click="deleteSendChannel(channel.id)" :disabled="savingSection === `delete-${channel.id}`" class="btn btn-soft-danger px-4">删除</button>
                  </div>
                </div>
              </div>
            </div>
          </div>
        </section>

        <section class="bg-card border border-border rounded-lg overflow-hidden">
          <button @click="toggleSection('protocols')" class="w-full p-5 border-b border-border bg-accent/20 flex items-center justify-between text-left">
            <h2 class="text-base font-semibold">协议限制</h2>
            <svg :class="['w-4 h-4 text-muted-foreground transition-transform', openSections.protocols ? 'rotate-180' : '']" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M19 9l-7 7-7-7"/></svg>
          </button>
          <div v-if="openSections.protocols" class="p-5 space-y-5">
            <div class="grid grid-cols-1 md:grid-cols-2 gap-6">
              <div class="space-y-2">
                <label class="block text-sm font-medium">IMAP 每分钟请求数</label>
                <input type="number" v-model.number="settings.imap_rate_limit_per_minute" class="w-full px-3 py-2 bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-ring text-sm">
              </div>
              <div class="space-y-2">
                <label class="block text-sm font-medium">POP3 每分钟请求数</label>
                <input type="number" v-model.number="settings.pop3_rate_limit_per_minute" class="w-full px-3 py-2 bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-ring text-sm">
              </div>
              <div class="space-y-2">
                <label class="block text-sm font-medium">邮箱冷却阈值</label>
                <input type="number" v-model.number="settings.mailbox_cooldown_threshold" class="w-full px-3 py-2 bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-ring text-sm">
              </div>
              <div class="space-y-2">
                <label class="block text-sm font-medium">垃圾箱与垃圾邮件永久清理天数</label>
                <input type="number" min="1" max="36500" step="1" v-model.number="settings.cleanup_days" class="w-full px-3 py-2 bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-ring text-sm">
                <p class="text-xs text-muted-foreground">至少 1 天；达到期限后会永久删除，无法恢复。</p>
              </div>
            </div>
            <div class="flex justify-end pt-1">
              <button @click="saveSection('protocols', '协议限制')" :disabled="savingSection === 'protocols'" class="btn btn-primary px-5">
                {{ savingSection === 'protocols' ? '保存中...' : '保存协议限制' }}
              </button>
            </div>
          </div>
        </section>

        <section class="bg-card border border-border rounded-lg overflow-hidden">
          <button @click="toggleSection('tls')" class="w-full p-5 border-b border-border bg-accent/20 flex items-center justify-between text-left">
            <div>
              <h2 class="text-base font-semibold">TLS / SSL</h2>
              <p class="text-xs text-muted-foreground mt-1">TLS 开关变更需重启后端；已启用时更换有效证书可热加载。</p>
            </div>
            <div class="flex items-center gap-4">
              <label class="relative inline-flex items-center cursor-pointer" @click.stop>
                <input type="checkbox" v-model="settings.tls_enabled" class="sr-only peer" />
                <div class="w-11 h-6 bg-muted rounded-full peer peer-checked:bg-primary transition-colors after:content-[''] after:absolute after:top-[2px] after:left-[2px] after:w-5 after:h-5 after:bg-white after:rounded-full after:transition-all peer-checked:after:translate-x-full"></div>
              </label>
              <svg :class="['w-4 h-4 text-muted-foreground transition-transform', openSections.tls ? 'rotate-180' : '']" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M19 9l-7 7-7-7"/></svg>
            </div>
          </button>
          <div v-if="openSections.tls" class="p-5 space-y-5">
            <div class="rounded-md border border-violet-500/20 bg-violet-500/10 px-3 py-2 text-xs leading-relaxed text-violet-700 dark:text-violet-300">
              这里的证书用于 IMAP / POP3 / SMTP 客户端连接。若统一让用户使用 mail.example.com 作为服务器地址，只需要证书覆盖 mail.example.com；新增收件域名不需要单独添加证书。只有打算让用户使用 mail.新域名 连接客户端时，才需要把该主机名加入证书。
            </div>
            <div class="rounded-md border border-amber-500/30 bg-amber-500/10 px-3 py-2 text-xs leading-relaxed text-amber-700 dark:text-amber-300">
              从关闭切换为开启，或从开启切换为关闭后，必须重启后端服务才会改变监听端口和 STARTTLS 能力。
            </div>
            <div v-if="settings.tls_enabled" class="grid grid-cols-1 md:grid-cols-2 gap-6">
              <div class="space-y-2">
                <label class="block text-sm font-medium">证书 PEM</label>
                <textarea rows="10" v-model="settings.tls_cert_pem" class="w-full px-3 py-2 font-mono text-xs bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-ring resize-y" placeholder="-----BEGIN CERTIFICATE-----"></textarea>
              </div>
              <div class="space-y-2">
                <label class="block text-sm font-medium">私钥</label>
                <textarea rows="10" v-model="settings.tls_cert_key" class="w-full px-3 py-2 font-mono text-xs bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-ring resize-y" placeholder="-----BEGIN PRIVATE KEY-----"></textarea>
              </div>
            </div>
            <p v-else class="text-sm text-muted-foreground">TLS 当前未启用。开启后再填写证书内容即可。</p>
            <div class="flex justify-end pt-1">
              <button @click="saveSection('tls', 'TLS / SSL')" :disabled="savingSection === 'tls'" class="btn btn-primary px-5">
                {{ savingSection === 'tls' ? '保存中...' : '保存 TLS 设置' }}
              </button>
            </div>
          </div>
        </section>

        <section class="bg-card border border-border rounded-lg overflow-hidden">
          <button @click="toggleSection('antispam')" class="w-full p-5 border-b border-border bg-accent/20 flex items-center justify-between text-left">
            <div>
              <h2 class="text-base font-semibold">反垃圾设置</h2>
              <p class="text-xs text-muted-foreground mt-1">使用 Rspamd 检查收信风险，可自动放入垃圾邮件或按阈值隔离。</p>
            </div>
            <svg :class="['w-4 h-4 text-muted-foreground transition-transform', openSections.antispam ? 'rotate-180' : '']" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M19 9l-7 7-7-7"/></svg>
          </button>
          <div v-if="openSections.antispam" class="p-5 space-y-5">
            <label class="flex items-center justify-between p-3 rounded border border-border hover:bg-accent/40 cursor-pointer">
              <div>
                <div class="text-sm font-medium">启用反垃圾检查</div>
                <div class="text-xs text-muted-foreground mt-0.5">Rspamd 不可用时会放行邮件并记录错误，避免误丢正常邮件。</div>
              </div>
              <input v-model="settings.antispam_enabled" type="checkbox" class="w-4 h-4 rounded border-input text-primary focus:ring-primary">
            </label>
            <div class="grid grid-cols-1 md:grid-cols-3 gap-4">
              <div class="space-y-2 md:col-span-3">
                <label class="block text-sm font-medium">Rspamd 地址</label>
                <input v-model="settings.antispam_rspamd_url" type="text" class="w-full px-3 py-2 bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-ring text-sm" placeholder="http://rspamd:11333">
              </div>
              <div class="space-y-2">
                <label class="block text-sm font-medium">进垃圾箱分数</label>
                <input v-model.number="settings.antispam_junk_score" type="number" step="0.5" min="0" class="w-full px-3 py-2 bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-ring text-sm">
              </div>
              <div class="space-y-2">
                <label class="block text-sm font-medium">隔离分数</label>
                <input v-model.number="settings.antispam_reject_score" type="number" step="0.5" min="0" class="w-full px-3 py-2 bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-ring text-sm">
              </div>
              <label class="flex items-center justify-between gap-3 rounded border border-border p-3">
                <span class="text-sm font-medium">超过隔离分数进入安全隔离区</span>
                <input v-model="settings.antispam_reject_enabled" type="checkbox" class="w-4 h-4 rounded border-input text-primary focus:ring-primary">
              </label>
            </div>
            <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
              <div class="space-y-2">
                <label class="block text-sm font-medium">白名单</label>
                <textarea v-model="settings.antispam_sender_whitelist" rows="5" class="w-full px-3 py-2 bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-ring text-sm resize-y" placeholder="每行一个邮箱、域名、IP 或 CIDR"></textarea>
              </div>
              <div class="space-y-2">
                <label class="block text-sm font-medium">黑名单</label>
                <textarea v-model="settings.antispam_sender_blacklist" rows="5" class="w-full px-3 py-2 bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-ring text-sm resize-y" placeholder="每行一个邮箱、域名、IP 或 CIDR"></textarea>
              </div>
            </div>
            <div class="rounded-md border border-amber-500/20 bg-amber-500/10 px-3 py-2 text-xs text-amber-700 dark:text-amber-300">
              开启后，高风险邮件会完整保存在用户的安全隔离区，不会直接丢失；用户可安全预览、放行到收件箱或永久删除。白名单发件人会跳过隔离。
            </div>
            <div class="flex justify-end pt-1">
              <button @click="saveSection('antispam', '反垃圾设置')" :disabled="savingSection === 'antispam'" class="btn btn-primary px-5">
                {{ savingSection === 'antispam' ? '保存中...' : '保存反垃圾设置' }}
              </button>
            </div>
          </div>
        </section>

        <section class="bg-card border border-border rounded-lg overflow-hidden">
          <div class="p-5 flex items-center justify-between gap-4">
            <div>
              <h2 class="text-base font-semibold">系统公告</h2>
              <p class="text-xs text-muted-foreground mt-1">公告已改为可发布多条，并出现在用户右上角的通知里。</p>
            </div>
            <router-link to="/admin/announcements" class="btn btn-secondary px-4 flex-shrink-0">前往管理</router-link>
          </div>
        </section>
      </div>
    </div>
  </div>
</template>

<script setup>
import { computed, ref, onMounted } from 'vue'
import { adminAPI } from '@/api'
import { useUIStore } from '@/stores/ui'

const ui = useUIStore()
const loading = ref(true)
const loadReady = ref(false)
const savingSection = ref('')
const testingSMTP = ref(false)
const smtpTestRecipient = ref('')
const openSections = ref({
  basic: false,
  signup: false,
  turnstile: false,
  reservedMailboxes: false,
  quotaDefaults: false,
  quotaLevels: false,
  externalRules: false,
  imageHost: false,
  attachmentStorage: false,
  telegram: false,
  sendChannels: false,
  protocols: false,
  tls: false,
  antispam: false,
})
const sendChannels = ref([])
const reservedMailboxPrefixes = ref([])
const newSendChannel = ref({
  name: '',
  provider: 'smtp',
  host: '',
  port: 587,
  username: '',
  password: '',
  from_domain: '',
  priority: 0,
  daily_limit: 0,
  hourly_limit: 0,
  is_enabled: true
})
const newChannelPreset = ref('custom')
const settings = ref({
  registration_enabled: true,
  email_verification_enabled: true,
  email_code_ttl_minutes: 15,
  email_code_resend_seconds: 60,
  email_code_daily_limit: 10,
  registration_ip_hourly_limit: 5,
  registration_ip_daily_limit: 20,
  system_smtp_enabled: false,
  system_smtp_host: '',
  system_smtp_port: 465,
  system_smtp_security: 'ssl',
  system_smtp_username: '',
  system_smtp_password: '',
  system_smtp_password_configured: false,
  system_mail_from: '',
  system_mail_from_name: '草丛 Mail',
  brand_name: '草丛 Mail',
  brand_site_url: '',
  turnstile_enabled: false,
  turnstile_site_key: '',
  turnstile_secret_key: '',
  turnstile_secret_key_configured: false,
  send_requires_approval: true,
  default_domain: '',
  default_quota_storage_mb: 60,
  default_quota_mailboxes: 25,
  default_quota_send_per_day: 50,
  imap_rate_limit_per_minute: 200,
  pop3_rate_limit_per_minute: 150,
  mailbox_cooldown_threshold: 25,
  cleanup_days: 180,
  mail_server_hostname: 'mail.example.com',
  default_image_host_api_url: 'https://image.adbog.com/api/v2/upload',
  default_image_host_api_key: '',
  default_image_host_api_key_configured: false,
  default_image_host_strategy_id: '2',
  attachment_storage_driver: 'local',
  attachment_s3_endpoint: '',
  attachment_s3_region: '',
  attachment_s3_bucket: '',
  attachment_s3_access_key_id: '',
  attachment_s3_access_key_id_configured: false,
  attachment_s3_secret_access_key: '',
  attachment_s3_secret_access_key_configured: false,
  attachment_s3_prefix: 'attachments',
  attachment_retention_days: 0,
  telegram_bot_token: '',
  telegram_bot_token_configured: false,
  tls_enabled: false,
  tls_cert_pem: '',
  tls_cert_key: '',
  antispam_enabled: true,
  antispam_rspamd_url: 'http://rspamd:11333',
  antispam_junk_score: 6,
  antispam_reject_score: 15,
  antispam_reject_enabled: false,
  antispam_sender_whitelist: '',
  antispam_sender_blacklist: '',
  quota_level_templates: {
    0: { storage_mb: 60, mailboxes: 25, send_per_day: 50 },
    1: { storage_mb: 120, mailboxes: 50, send_per_day: 100 },
    2: { storage_mb: 300, mailboxes: 120, send_per_day: 300 },
    3: { storage_mb: 1024, mailboxes: 500, send_per_day: 1000 },
    4: { storage_mb: 2048, mailboxes: 1000, send_per_day: 2000 }
  },
  external_level_policy: {
    default_local_level: 0,
    min_external_level: '',
    sync_on_login: true,
    mappings: {
      tl0: 0,
      tl1: 1,
      tl2: 2,
      tl3: 2,
      tl4: 3,
      tl5: 4,
      tl6: 4,
      tl7: 4,
      tl8: 4
    }
  }
})

const systemSMTPConfigured = computed(() =>
  settings.value.system_smtp_enabled === true &&
  Boolean(settings.value.system_smtp_host) &&
  Number(settings.value.system_smtp_port) > 0 &&
  Boolean(settings.value.system_smtp_username) &&
  (Boolean(settings.value.system_smtp_password) || settings.value.system_smtp_password_configured === true) &&
  Boolean(settings.value.system_mail_from)
)

const boolKeys = new Set(['registration_enabled', 'email_verification_enabled', 'system_smtp_enabled', 'system_smtp_password_configured', 'turnstile_enabled', 'turnstile_secret_key_configured', 'send_requires_approval', 'tls_enabled', 'default_image_host_api_key_configured', 'telegram_bot_token_configured', 'attachment_s3_access_key_id_configured', 'attachment_s3_secret_access_key_configured', 'antispam_enabled', 'antispam_reject_enabled'])
const stringKeys = new Set(['system_smtp_host', 'system_smtp_security', 'system_smtp_username', 'system_smtp_password', 'system_mail_from', 'system_mail_from_name', 'brand_name', 'brand_site_url', 'turnstile_site_key', 'turnstile_secret_key', 'default_domain', 'mail_server_hostname', 'default_image_host_api_url', 'default_image_host_api_key', 'default_image_host_strategy_id', 'telegram_bot_token', 'tls_cert_pem', 'tls_cert_key', 'attachment_storage_driver', 'attachment_s3_endpoint', 'attachment_s3_region', 'attachment_s3_bucket', 'attachment_s3_access_key_id', 'attachment_s3_secret_access_key', 'attachment_s3_prefix', 'antispam_rspamd_url', 'antispam_sender_whitelist', 'antispam_sender_blacklist'])
const intKeys = new Set(['system_smtp_port', 'email_code_ttl_minutes', 'email_code_resend_seconds', 'email_code_daily_limit', 'registration_ip_hourly_limit', 'registration_ip_daily_limit', 'cleanup_days', 'default_quota_storage_mb', 'default_quota_mailboxes', 'default_quota_send_per_day', 'imap_rate_limit_per_minute', 'pop3_rate_limit_per_minute', 'mailbox_cooldown_threshold', 'attachment_retention_days', 'antispam_junk_score', 'antispam_reject_score'])
const sectionFields = {
  basic: ['registration_enabled', 'send_requires_approval', 'mail_server_hostname', 'default_domain'],
  signup: ['email_verification_enabled', 'email_code_ttl_minutes', 'email_code_resend_seconds', 'email_code_daily_limit', 'registration_ip_hourly_limit', 'registration_ip_daily_limit', 'system_smtp_enabled', 'system_smtp_host', 'system_smtp_port', 'system_smtp_security', 'system_smtp_username', 'system_smtp_password', 'system_mail_from', 'system_mail_from_name', 'brand_name', 'brand_site_url'],
  turnstile: ['turnstile_enabled', 'turnstile_site_key', 'turnstile_secret_key'],
  quotaDefaults: ['default_quota_storage_mb', 'default_quota_mailboxes', 'default_quota_send_per_day'],
  quotaLevels: ['quota_level_templates'],
  externalRules: ['external_level_policy'],
  imageHost: ['default_image_host_api_url', 'default_image_host_api_key', 'default_image_host_strategy_id'],
  attachmentStorage: ['attachment_storage_driver', 'attachment_s3_endpoint', 'attachment_s3_region', 'attachment_s3_bucket', 'attachment_s3_access_key_id', 'attachment_s3_secret_access_key', 'attachment_s3_prefix', 'attachment_retention_days'],
  telegram: ['telegram_bot_token'],
  protocols: ['imap_rate_limit_per_minute', 'pop3_rate_limit_per_minute', 'mailbox_cooldown_threshold', 'cleanup_days'],
  tls: ['tls_enabled', 'tls_cert_pem', 'tls_cert_key'],
  antispam: ['antispam_enabled', 'antispam_rspamd_url', 'antispam_junk_score', 'antispam_reject_score', 'antispam_reject_enabled', 'antispam_sender_whitelist', 'antispam_sender_blacklist']
}
const systemSMTPTestFields = [
  'system_smtp_enabled', 'system_smtp_host', 'system_smtp_port', 'system_smtp_security',
  'system_smtp_username', 'system_smtp_password', 'system_mail_from',
  'system_mail_from_name', 'brand_name', 'brand_site_url'
]
const quotaLevels = [
  { key: 0, label: 'L0（基础档）', desc: '本站系统基础配额' },
  { key: 1, label: 'L1（进阶档）', desc: '本站系统配额档位 1' },
  { key: 2, label: 'L2（高级档）', desc: '本站系统配额档位 2' },
  { key: 3, label: 'L3（专业档）', desc: '本站系统配额档位 3' },
  { key: 4, label: 'L4（旗舰档）', desc: '本站系统配额档位 4' }
]
const externalTrustLevels = [
  { key: 'tl0', label: 'TL0（青铜会员）', desc: 'NodeLoc 最低会员等级' },
  { key: 'tl1', label: 'TL1（白银会员）', desc: 'NodeLoc 白银等级' },
  { key: 'tl2', label: 'TL2（黄金会员）', desc: 'NodeLoc 黄金等级' },
  { key: 'tl3', label: 'TL3（铂金会员）', desc: 'NodeLoc 铂金等级' },
  { key: 'tl4', label: 'TL4（钻石会员）', desc: 'NodeLoc 钻石等级' },
  { key: 'tl5', label: 'TL5（王者会员）', desc: 'NodeLoc 王者等级' },
  { key: 'tl6', label: 'TL6（无双会员）', desc: 'NodeLoc 无双等级' },
  { key: 'tl7', label: 'TL7（荣耀会员）', desc: 'NodeLoc 荣耀等级' },
  { key: 'tl8', label: 'TL8（传奇会员）', desc: 'NodeLoc 最高会员等级' }
]

function toggleSection(key) {
  openSections.value[key] = !openSections.value[key]
}

function normalizeString(val) {
  if (val == null) return ''
  return String(val)
}

function normalizeNumber(val) {
  if (typeof val === 'number') return val
  const parsed = Number(val)
  return Number.isFinite(parsed) ? parsed : 0
}

async function loadData() {
  try {
    loading.value = true
    loadReady.value = false
    const [res, channelsRes, reservedRes] = await Promise.all([
      adminAPI.getSettings(),
      adminAPI.getSendChannels(),
      adminAPI.getReservedMailboxPrefixes()
    ])
    if (res.data) {
      for (const [key, val] of Object.entries(res.data)) {
        if (!(key in settings.value)) continue
        if (boolKeys.has(key)) settings.value[key] = val === true
        else if (stringKeys.has(key)) settings.value[key] = normalizeString(val)
        else if (intKeys.has(key)) settings.value[key] = normalizeNumber(val)
        else if (key === 'quota_level_templates' && val && typeof val === 'object') {
          for (const level of quotaLevels) {
            const current = val[level.key] ?? val[String(level.key)] ?? {}
            settings.value.quota_level_templates[level.key] = {
              storage_mb: normalizeNumber(current.storage_mb ?? settings.value.quota_level_templates[level.key].storage_mb),
              mailboxes: normalizeNumber(current.mailboxes ?? settings.value.quota_level_templates[level.key].mailboxes),
              send_per_day: normalizeNumber(current.send_per_day ?? settings.value.quota_level_templates[level.key].send_per_day)
            }
          }
        }
        else if (key === 'external_level_policy' && val && typeof val === 'object') {
          settings.value.external_level_policy.default_local_level = normalizeNumber(val.default_local_level ?? settings.value.external_level_policy.default_local_level)
          settings.value.external_level_policy.min_external_level = normalizeString(val.min_external_level ?? settings.value.external_level_policy.min_external_level)
          settings.value.external_level_policy.sync_on_login = val.sync_on_login !== false
          const mappings = val.mappings && typeof val.mappings === 'object' ? val.mappings : {}
          for (const item of externalTrustLevels) {
            settings.value.external_level_policy.mappings[item.key] = normalizeNumber(
              mappings[item.key] ?? settings.value.external_level_policy.mappings[item.key]
            )
          }
        }
      }
    }
    sendChannels.value = (channelsRes.data || []).map((item) => ({
      ...item,
      password: '',
      port: normalizeNumber(item.port || 587),
      priority: normalizeNumber(item.priority || 0),
      hourly_limit: normalizeNumber(item.hourly_limit ?? 0),
      daily_limit: normalizeNumber(item.daily_limit ?? 0),
      daily_sent: normalizeNumber(item.daily_sent ?? 0),
      is_enabled: item.is_enabled !== false
    }))
    reservedMailboxPrefixes.value = Array.isArray(reservedRes.data?.prefixes)
      ? reservedRes.data.prefixes
      : []
    loadReady.value = true
  } catch (e) {
    ui.toast(e.response?.data?.error || '加载系统设置失败', 'error')
  } finally {
    loading.value = false
  }
}

function buildPayload(sectionKey) {
  const fields = sectionFields[sectionKey]
  if (!fields) return null
  const payload = Object.fromEntries(fields.map((key) => [key, settings.value[key]]))
  if (sectionKey === 'quotaLevels') {
    payload.quota_level_templates = Object.fromEntries(
      quotaLevels.map((level) => [String(level.key), {
        storage_mb: normalizeNumber(settings.value.quota_level_templates[level.key].storage_mb),
        mailboxes: normalizeNumber(settings.value.quota_level_templates[level.key].mailboxes),
        send_per_day: normalizeNumber(settings.value.quota_level_templates[level.key].send_per_day)
      }])
    )
  }
  if (sectionKey === 'externalRules') {
    payload.external_level_policy = {
      default_local_level: normalizeNumber(settings.value.external_level_policy.default_local_level),
      min_external_level: normalizeString(settings.value.external_level_policy.min_external_level),
      sync_on_login: settings.value.external_level_policy.sync_on_login === true,
      mappings: Object.fromEntries(
        externalTrustLevels.map((item) => [item.key, normalizeNumber(settings.value.external_level_policy.mappings[item.key])])
      )
    }
  }
  return payload
}

async function saveSection(sectionKey, sectionLabel) {
  if (savingSection.value) return
  if (!loadReady.value) {
    ui.toast('设置尚未成功加载，请刷新后重试', 'error')
    return
  }
  if (sectionKey === 'protocols') {
    const cleanupDays = Number(settings.value.cleanup_days)
    if (!Number.isInteger(cleanupDays) || cleanupDays < 1 || cleanupDays > 36500) {
      ui.toast('永久清理天数必须是 1 到 36500 之间的整数', 'error')
      return
    }
  }
  const payload = buildPayload(sectionKey)
  if (!payload) {
    ui.toast('未知的设置分区', 'error')
    return
  }
  savingSection.value = sectionKey
  try {
    const response = await adminAPI.updateSettings(payload)
    if (response?.data?.warning) {
      ui.toast(response.data.warning, 'warning')
    } else {
      ui.toast(`${sectionLabel}已保存`, 'success')
    }
    await loadData()
  } catch (e) {
    ui.toast(e.response?.data?.error || `保存${sectionLabel}失败`, 'error')
  } finally {
    savingSection.value = ''
  }
}

async function testSystemSMTP() {
  if (testingSMTP.value) return
  if (!smtpTestRecipient.value || !smtpTestRecipient.value.includes('@')) {
    ui.toast('请输入接收测试邮件的有效邮箱', 'error')
    return
  }
  testingSMTP.value = true
  let testSucceeded = false
  try {
    const payload = buildPayload('signup')
    const candidate = Object.fromEntries(systemSMTPTestFields.map((key) => [key, payload[key]]))
    await adminAPI.testSystemSMTP({ to: smtpTestRecipient.value, settings: candidate })
    testSucceeded = true
    await adminAPI.updateSettings(payload)
    await loadData()
    ui.toast('SMTP 配置已保存，测试邮件已发送，请检查收件箱', 'success')
  } catch (e) {
    const fallback = testSucceeded
      ? 'SMTP 测试成功，但保存配置失败；原配置未被替换'
      : 'SMTP 测试发送失败，原配置未被替换'
    ui.toast(e.response?.data?.error || fallback, 'error')
  } finally {
    testingSMTP.value = false
  }
}

// Provider presets for the outbound send-channel form. Resend uses its SMTP
// relay; SendFlare uses its HTTP API (api.sendflare.com). 'custom' is plain SMTP.
const SEND_CHANNEL_PRESETS = {
  resend:    { name: 'Resend',    provider: 'smtp',      host: 'smtp.resend.com',    port: 587, username: 'resend' },
  sendflare: { name: 'SendFlare', provider: 'sendflare', host: 'smtp.sendflare.com', port: 465, username: 'sendflare' },
}

function applySendPreset(target, preset) {
  if (preset === 'custom') {
    target.provider = 'smtp'
    return
  }
  const p = SEND_CHANNEL_PRESETS[preset]
  if (!p) return
  target.name = p.name
  target.provider = p.provider
  target.host = p.host
  target.port = p.port
  target.username = p.username
  // password stays whatever the admin typed (their API key).
}

async function createSendChannel() {
  if (savingSection.value) return
  savingSection.value = 'sendChannelsCreate'
  try {
    await adminAPI.createSendChannel(newSendChannel.value)
    newSendChannel.value = {
      name: '',
      provider: 'smtp',
      host: '',
      port: 587,
      username: '',
      password: '',
      from_domain: '',
      priority: 0,
      daily_limit: 0,
      hourly_limit: 0,
      is_enabled: true
    }
    newChannelPreset.value = 'custom'
    ui.toast('出站通道已创建', 'success')
    await loadData()
  } catch (e) {
    ui.toast(e.response?.data?.error || '创建出站通道失败', 'error')
  } finally {
    savingSection.value = ''
  }
}

async function saveSendChannel(channel) {
  if (savingSection.value) return
  savingSection.value = `send-${channel.id}`
  try {
    await adminAPI.updateSendChannel(channel.id, channel)
    ui.toast('出站通道已保存', 'success')
    await loadData()
  } catch (e) {
    ui.toast(e.response?.data?.error || '保存出站通道失败', 'error')
  } finally {
    savingSection.value = ''
  }
}

async function testSendChannel(channel) {
  if (savingSection.value) return
  const to = window.prompt('测试收件人邮箱：', '')
  if (!to) return
  const fromDefault = channel.from_domain ? `test@${channel.from_domain}` : ''
  const from = window.prompt('发件人地址（需为该通道已验证的发信域名）：', fromDefault)
  if (from === null) return
  savingSection.value = `test-${channel.id}`
  try {
    await adminAPI.testSendChannel(channel.id, { to: to.trim(), from: (from || '').trim() })
    ui.toast('测试邮件已发送，请检查收件箱', 'success')
  } catch (e) {
    ui.toast(e.response?.data?.error || '测试发送失败', 'error')
  } finally {
    savingSection.value = ''
  }
}

async function deleteSendChannel(id) {
  if (savingSection.value) return
  if (!window.confirm('确定删除这个出站通道吗？删除后无法恢复。')) return
  savingSection.value = `delete-${id}`
  try {
    await adminAPI.deleteSendChannel(id)
    ui.toast('出站通道已删除', 'success')
    await loadData()
  } catch (e) {
    ui.toast(e.response?.data?.error || '删除出站通道失败', 'error')
  } finally {
    savingSection.value = ''
  }
}

onMounted(loadData)
</script>
