<template>
  <div class="flex-1 overflow-y-auto p-4 md:p-6 lg:p-8">
    <div class="max-w-6xl mx-auto space-y-6">
      <div class="flex items-center justify-between">
        <div>
          <h1 class="text-2xl font-bold tracking-tight">OAuth 提供方</h1>
          <p class="text-sm text-muted-foreground mt-1">配置第三方登录提供方。</p>
        </div>
        <button @click="openCreate" class="btn btn-primary btn-sm">
          <svg class="w-4 h-4 mr-1.5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M12 4v16m8-8H4" />
          </svg>
          添加提供方
        </button>
      </div>

      <div
        v-if="loading"
        class="bg-card border border-border rounded-lg p-12 flex justify-center items-center text-muted-foreground shadow-sm"
      >
        <svg class="animate-spin h-5 w-5 text-primary mr-2" xmlns="http://www.w3.org/2000/svg" fill="none" viewBox="0 0 24 24">
          <circle class="opacity-25" cx="12" cy="12" r="10" stroke="currentColor" stroke-width="4" />
          <path class="opacity-75" fill="currentColor" d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4zM6 17.291A7.962 7.962 0 014 12H0c0 3.042 1.135 5.824 3 7.938z" />
        </svg>
        正在加载提供方配置...
      </div>

      <div
        v-else-if="providers.length === 0"
        class="bg-card border border-border rounded-lg p-12 text-center text-muted-foreground shadow-sm"
      >
        还没有配置任何 OAuth 提供方。
      </div>

      <div v-else class="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-4">
        <div
          v-for="p in providers"
          :key="p.id"
          class="bg-card border border-border rounded-lg p-5 flex flex-col hover:border-primary/50 transition-colors shadow-sm"
        >
          <div class="flex justify-between items-start mb-4">
            <div class="w-12 h-12 rounded-lg bg-accent/50 border border-border flex items-center justify-center font-bold text-xl uppercase tracking-wider text-primary shadow-sm">
              {{ providerInitials(p.name) }}
            </div>
            <span
              :class="p.is_enabled ? 'text-green-700 bg-green-100 dark:text-green-400 dark:bg-green-900/30' : 'text-gray-700 bg-gray-100 dark:text-gray-400 dark:bg-gray-800'"
              class="px-2 py-0.5 text-[10px] uppercase font-bold rounded"
            >
              {{ p.is_enabled ? '已启用' : '已停用' }}
            </span>
          </div>

          <h3 class="text-lg font-semibold truncate">{{ p.display_name || p.name }}</h3>
          <div class="text-xs text-muted-foreground mt-1 mb-4 flex-1">
            提供方 ID：<span class="font-mono text-foreground">{{ p.name }}</span>
          </div>

          <div class="space-y-2 mb-4 bg-accent/20 p-3 rounded-md border border-border text-xs font-mono">
            <div class="truncate"><span class="text-muted-foreground mr-2">ID:</span>{{ maskString(p.client_id) }}</div>
            <div class="truncate"><span class="text-muted-foreground mr-2">密钥:</span>{{ p.client_secret_configured ? '已配置' : '未配置' }}</div>
          </div>

          <button @click="startEdit(p)" class="w-full py-2 text-sm border border-border rounded-md hover:bg-accent hover:text-foreground transition-colors font-medium">
            编辑提供方
          </button>
        </div>
      </div>
    </div>

    <div v-if="showModal" class="fixed inset-0 bg-black/50 backdrop-blur-sm flex items-center justify-center z-50 p-4">
      <div class="bg-card rounded-lg border border-border shadow-xl w-full max-w-lg overflow-hidden flex flex-col max-h-[90vh]">
        <div class="px-6 py-4 border-b border-border flex items-center justify-between">
          <h3 class="font-semibold text-lg">{{ editingProvider ? '编辑 OAuth 提供方' : '添加 OAuth 提供方' }}</h3>
          <button @click="closeModal" class="text-muted-foreground hover:text-foreground">
            <svg class="w-5 h-5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
              <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M6 18L18 6M6 6l12 12" />
            </svg>
          </button>
        </div>

        <div class="p-6 space-y-4 overflow-y-auto">
          <div v-if="!editingProvider" class="flex items-center gap-2 text-xs">
            <span class="text-muted-foreground">快速填充：</span>
            <button
              v-for="preset in presets"
              :key="preset.name"
              type="button"
              class="px-2.5 py-1 border border-border rounded-md hover:bg-accent transition-colors font-medium"
              @click="applyPreset(preset)"
            >
              {{ preset.display_name }}
            </button>
          </div>

          <div class="grid grid-cols-2 gap-4">
            <div>
              <label class="block text-sm font-medium mb-1.5">名称</label>
              <input v-model.trim="form.name" type="text" :disabled="!!editingProvider" placeholder="github" class="w-full px-3 py-2 bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-ring disabled:opacity-50 text-sm font-mono">
            </div>
            <div>
              <label class="block text-sm font-medium mb-1.5">显示名称</label>
              <input v-model.trim="form.display_name" type="text" placeholder="GitHub 登录" class="w-full px-3 py-2 bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-ring text-sm">
            </div>
          </div>

          <div class="space-y-4 pt-2">
            <div>
              <label class="block text-sm font-medium mb-1.5">Client ID</label>
              <input v-model.trim="form.client_id" type="text" autocomplete="off" spellcheck="false" class="w-full px-3 py-2 bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-ring font-mono text-sm">
            </div>
            <div>
              <label class="block text-sm font-medium mb-1.5">客户端密钥</label>
              <input v-model.trim="form.client_secret" type="password" autocomplete="new-password" spellcheck="false" :placeholder="editingProvider?.client_secret_configured ? '已配置，留空则保留当前密钥' : '请输入客户端密钥'" class="w-full px-3 py-2 bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-ring font-mono text-sm">
            </div>
          </div>

          <div class="pt-4 border-t border-border space-y-4">
            <div class="text-xs font-semibold text-muted-foreground uppercase tracking-wider">OAuth 端点</div>
            <div>
              <label class="block text-xs font-medium mb-1">授权 URL</label>
              <input v-model.trim="form.auth_url" type="url" class="w-full px-2 py-1.5 bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-ring font-mono text-xs text-muted-foreground">
            </div>
            <div>
              <label class="block text-xs font-medium mb-1">Token URL</label>
              <input v-model.trim="form.token_url" type="url" class="w-full px-2 py-1.5 bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-ring font-mono text-xs text-muted-foreground">
            </div>
            <div>
              <label class="block text-xs font-medium mb-1">用户信息 URL</label>
              <input v-model.trim="form.userinfo_url" type="url" class="w-full px-2 py-1.5 bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-ring font-mono text-xs text-muted-foreground">
            </div>
            <div>
              <label class="block text-xs font-medium mb-1">作用域</label>
              <input v-model.trim="form.scopes" type="text" placeholder="openid profile email" class="w-full px-2 py-1.5 bg-background border border-input rounded-md focus:outline-none focus:ring-2 focus:ring-ring font-mono text-xs text-muted-foreground">
            </div>
          </div>

          <div v-if="form.name" class="rounded-md border border-border bg-accent/20 p-3 text-xs">
            <div class="font-medium mb-1">在提供方后台填写的回调地址</div>
            <code class="font-mono break-all text-foreground">{{ callbackURL }}</code>
            <p class="text-muted-foreground mt-1.5">
              Google 在「已获授权的重定向 URI」、GitHub 在「Authorization callback URL」处填写这个地址，必须完全一致。
            </p>
          </div>

          <div class="pt-4 border-t border-border">
            <label class="flex items-center gap-3 cursor-pointer p-3 bg-accent/20 rounded border border-border">
              <input v-model="form.is_enabled" type="checkbox" class="w-4 h-4 rounded border-input text-primary focus:ring-primary">
              <div class="flex-1">
                <div class="text-sm font-medium">启用提供方</div>
              </div>
            </label>
          </div>
        </div>

        <div class="px-6 py-4 border-t border-border flex justify-end gap-3 bg-accent/20">
          <button @click="closeModal" class="px-4 py-2 border border-border rounded-md hover:bg-accent transition-colors text-sm">取消</button>
          <button @click="submitProvider" :disabled="saving" class="px-5 py-2 bg-primary text-primary-foreground rounded-md transition-colors text-sm font-medium hover:bg-primary/90 flex items-center gap-2">
            <svg v-if="saving" class="animate-spin h-3.5 w-3.5 text-white" fill="none" viewBox="0 0 24 24">
              <circle class="opacity-25" cx="12" cy="12" r="10" stroke="currentColor" stroke-width="4" />
              <path class="opacity-75" fill="currentColor" d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4zM6 17.291A7.962 7.962 0 014 12H0c0 3.042 1.135 5.824 3 7.938z" />
            </svg>
            {{ editingProvider ? '保存变更' : '创建提供方' }}
          </button>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue'
import { adminAPI } from '@/api'
import { useUIStore } from '@/stores/ui'
import { oauthCallbackUrl } from '@/utils/appUrl'

// Endpoints are fixed by each provider; only the credentials differ per
// deployment, so pre-filling them removes the most common source of typos.
const presets = [
  {
    name: 'google',
    display_name: 'Google',
    auth_url: 'https://accounts.google.com/o/oauth2/v2/auth',
    token_url: 'https://oauth2.googleapis.com/token',
    userinfo_url: 'https://openidconnect.googleapis.com/v1/userinfo',
    scopes: 'openid email profile'
  },
  {
    name: 'github',
    display_name: 'GitHub',
    auth_url: 'https://github.com/login/oauth/authorize',
    token_url: 'https://github.com/login/oauth/access_token',
    userinfo_url: 'https://api.github.com/user',
    scopes: 'read:user user:email'
  }
]

const ui = useUIStore()
const loading = ref(true)
const saving = ref(false)
const providers = ref([])
const showModal = ref(false)
const editingProvider = ref(null)

const emptyForm = () => ({
  name: '',
  display_name: '',
  client_id: '',
  client_secret: '',
  auth_url: '',
  token_url: '',
  userinfo_url: '',
  scopes: '',
  is_enabled: true
})

const form = ref(emptyForm())

const callbackURL = computed(
  () => oauthCallbackUrl(form.value.name || '<name>')
)

function applyPreset(preset) {
  form.value = { ...form.value, ...preset }
}

function providerInitials(name) {
  return (name || '?').substring(0, 2).toUpperCase()
}

function maskString(str) {
  if (!str) return '未设置'
  if (str.length <= 6) return '***'
  return `${str.substring(0, 3)}***${str.substring(str.length - 3)}`
}

async function loadData() {
  loading.value = true
  try {
    const res = await adminAPI.getOAuthProviders()
    providers.value = res.data || []
  } catch {
    ui.toast('加载 OAuth 提供方失败', 'error')
  } finally {
    loading.value = false
  }
}

function openCreate() {
  editingProvider.value = null
  form.value = emptyForm()
  showModal.value = true
}

function startEdit(item) {
  editingProvider.value = item
  form.value = {
    name: item.name || '',
    display_name: item.display_name || '',
    client_id: item.client_id || '',
    client_secret: '',
    auth_url: item.auth_url || '',
    token_url: item.token_url || '',
    userinfo_url: item.userinfo_url || '',
    scopes: item.scopes || '',
    is_enabled: !!item.is_enabled
  }
  showModal.value = true
}

function closeModal() {
  showModal.value = false
  editingProvider.value = null
  form.value = emptyForm()
}

async function submitProvider() {
  if (!form.value.name || !form.value.client_id) {
    ui.toast('名称和 Client ID 为必填项', 'error')
    return
  }

  const payload = {
    ...form.value,
    name: form.value.name.trim(),
    display_name: form.value.display_name.trim(),
    client_id: form.value.client_id.trim(),
    client_secret: form.value.client_secret.trim(),
    auth_url: form.value.auth_url.trim(),
    token_url: form.value.token_url.trim(),
    userinfo_url: form.value.userinfo_url.trim(),
    scopes: form.value.scopes.trim()
  }

  if (!payload.client_secret) delete payload.client_secret

  saving.value = true
  try {
    if (editingProvider.value) {
      await adminAPI.updateOAuthProvider(editingProvider.value.id, payload)
      ui.toast('OAuth 提供方已更新', 'success')
    } else {
      await adminAPI.createOAuthProvider(payload)
      ui.toast('OAuth 提供方已创建', 'success')
    }
    closeModal()
    await loadData()
  } catch (e) {
    const reason = e.response?.data?.error
    ui.toast(
      `${editingProvider.value ? '更新' : '创建'} OAuth 提供方失败${reason ? `：${reason}` : ''}`,
      'error'
    )
  } finally {
    saving.value = false
  }
}

onMounted(loadData)
</script>
