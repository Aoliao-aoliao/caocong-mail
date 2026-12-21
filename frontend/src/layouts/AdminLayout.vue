<template>
  <div class="admin-fast h-screen flex bg-background text-foreground overflow-hidden font-sans">
    <aside
      :class="[
        'fixed inset-y-0 left-0 z-40 w-[85vw] max-w-[320px] flex-shrink-0 border-r border-border bg-card flex flex-col h-full transition-transform duration-200 md:relative md:z-10 md:w-64 md:max-w-none md:translate-x-0',
        mobileSidebarOpen ? 'translate-x-0' : '-translate-x-full md:translate-x-0'
      ]">
      <div class="h-16 flex items-center px-6 border-b border-border flex-shrink-0">
        <BrandMark to="/admin" name-class="text-primary" @click="closeMobileSidebar" />
        <span class="ml-2 flex-shrink-0 rounded-md bg-primary/10 px-2 py-0.5 text-xs font-medium text-primary">后台</span>
      </div>

      <div class="flex-1 overflow-y-auto px-3 py-4">
        <router-link to="/" class="flex items-center gap-3 px-3 py-2 text-sm text-muted-foreground hover:bg-accent/50 hover:text-foreground transition-colors rounded-md mb-6" @click="closeMobileSidebar">
          <svg class="w-4 h-4 flex-shrink-0" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2">
            <path stroke-linecap="round" stroke-linejoin="round" d="M10 19l-7-7m0 0l7-7m-7 7h18"/>
          </svg>
          <span>返回邮箱</span>
        </router-link>

        <div class="space-y-1">
          <div class="px-3 mb-2 text-xs font-semibold text-muted-foreground uppercase tracking-wider">后台管理</div>
          <router-link
            v-for="item in navItems"
            :key="item.path"
            :to="item.path"
            @click="closeMobileSidebar"
            class="flex items-center gap-3 px-3 py-2 text-sm transition-colors rounded-md"
            :class="currentPath === item.path ? 'bg-primary/10 text-primary font-medium' : 'text-muted-foreground hover:bg-accent/50 hover:text-foreground'"
          >
            <span class="w-4 h-4 flex-shrink-0" v-html="item.icon"></span>
            <span>{{ item.name }}</span>
          </router-link>
        </div>
      </div>

      <div class="p-4 border-t border-border flex items-center gap-3">
        <img v-if="userStore.user?.avatarUrl && !avatarFailed" :src="userStore.user.avatarUrl" alt=""
             class="w-8 h-8 rounded-full object-cover flex-shrink-0" referrerpolicy="no-referrer"
             @error="avatarFailed = true" />
        <div v-else class="w-8 h-8 rounded-full bg-primary/20 flex items-center justify-center text-primary font-bold flex-shrink-0">
          {{ avatarInitial }}
        </div>
        <div class="flex-1 min-w-0">
          <div class="text-sm font-medium truncate">{{ userStore.user?.username }}</div>
          <div class="text-xs text-muted-foreground">管理员</div>
        </div>
      </div>
    </aside>

    <div
      v-if="mobileSidebarOpen"
      class="fixed inset-0 z-30 bg-black/40 md:hidden"
      @click="closeMobileSidebar">
    </div>

    <main class="flex-1 flex flex-col min-w-0 relative">
      <header class="h-14 flex items-center justify-between px-4 border-b border-border bg-card md:hidden flex-shrink-0">
        <button
          type="button"
          class="flex min-w-0 items-center gap-2 rounded-md text-primary"
          title="打开后台菜单"
          @click="mobileSidebarOpen = true">
          <svg class="w-6 h-6" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2">
            <rect x="3" y="3" width="18" height="18" rx="2" ry="2"/>
            <line x1="9" y1="3" x2="9" y2="21"/>
          </svg>
          <span class="font-bold">后台</span>
        </button>
        <router-link to="/" class="text-sm text-muted-foreground">返回</router-link>
      </header>

      <div class="flex-1 overflow-x-hidden overflow-y-auto bg-background/50">
        <router-view />
      </div>
    </main>
  </div>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useUserStore } from '@/stores/user'
import BrandMark from '@/components/BrandMark.vue'

const route = useRoute()
const userStore = useUserStore()
const mobileSidebarOpen = ref(false)
const currentPath = computed(() => route.path)
const avatarInitial = computed(() => (userStore.user?.username || 'A').charAt(0).toUpperCase())
const avatarFailed = ref(false)
watch(() => userStore.user?.avatarUrl, () => { avatarFailed.value = false })

function closeMobileSidebar() {
  mobileSidebarOpen.value = false
}

watch(() => route.fullPath, closeMobileSidebar)

const navItems = [
  { path: '/admin/dashboard', name: '概览面板', icon: '<svg fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2"><path stroke-linecap="round" stroke-linejoin="round" d="M11 3.055A9.001 9.001 0 1020.945 13H11V3.055z" /><path stroke-linecap="round" stroke-linejoin="round" d="M20.488 9H15V3.512A9.025 9.025 0 0120.488 9z" /></svg>' },
  { path: '/admin/users', name: '用户管理', icon: '<svg fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2"><path stroke-linecap="round" stroke-linejoin="round" d="M17 20h5v-2a3 3 0 00-5.356-1.857M17 20H7m10 0v-2c0-.656-.126-1.283-.356-1.857M7 20H2v-2a3 3 0 015.356-1.857M7 20v-2c0-.656.126-1.283.356-1.857m0 0a5.002 5.002 0 019.288 0M15 7a3 3 0 11-6 0 3 3 0 016 0zm6 3a2 2 0 11-4 0 2 2 0 014 0z"/></svg>' },
  { path: '/admin/mailboxes', name: '邮箱管理', icon: '<svg fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2"><path stroke-linecap="round" stroke-linejoin="round" d="M3 8l7.89 4.945a2 2 0 002.22 0L21 8m-18 8h18a2 2 0 002-2V8a2 2 0 00-2-2H3a2 2 0 00-2 2v6a2 2 0 002 2z"/></svg>' },
  { path: '/admin/settings', name: '系统设置', icon: '<svg fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2"><path stroke-linecap="round" stroke-linejoin="round" d="M10.325 4.317c.426-1.756 2.924-1.756 3.35 0a1.724 1.724 0 002.573 1.066c1.543-.94 3.31.826 2.37 2.37a1.724 1.724 0 001.065 2.572c1.756.426 1.756 2.924 0 3.35a1.724 1.724 0 00-1.066 2.573c.94 1.543-.826 3.31-2.37 2.37a1.724 1.724 0 00-2.572 1.065c-.426 1.756-2.924 1.756-3.35 0a1.724 1.724 0 00-2.573-1.066c-1.543.94-3.31-.826-2.37-2.37a1.724 1.724 0 00-1.065-2.572c-1.756-.426-1.756-2.924 0-3.35a1.724 1.724 0 001.066-2.573c-.94-1.543.826-3.31 2.37-2.37.996.608 2.296.07 2.572-1.065z"/><circle cx="12" cy="12" r="3"/></svg>' },
  { path: '/admin/announcements', name: '系统公告', icon: '<svg fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2"><path stroke-linecap="round" stroke-linejoin="round" d="M11 5.882V19.24a1.76 1.76 0 01-3.417.592l-2.147-6.15M18 13a3 3 0 100-6M5.436 13.683A4.001 4.001 0 017 6h1.832c4.1 0 7.625-1.234 9.168-3v14c-1.543-1.766-5.067-3-9.168-3H7a3.988 3.988 0 01-1.564-.317z"/></svg>' },
  { path: '/admin/domains', name: '域名管理', icon: '<svg fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2"><path stroke-linecap="round" stroke-linejoin="round" d="M21 12a9 9 0 01-9 9m9-9a9 9 0 00-9-9m9 9H3m9 9a9 9 0 01-9-9m9 9c1.657 0 3-4.03 3-9s-1.343-9-3-9m0 18c-1.657 0-3-4.03-3-9s1.343-9 3-9m-9 9a9 9 0 019-9"/></svg>' },
  { path: '/admin/oauth', name: 'OAuth 配置', icon: '<svg fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2"><path stroke-linecap="round" stroke-linejoin="round" d="M8 11V7a4 4 0 118 0m-4 8v2m-6 4h12a2 2 0 002-2v-6a2 2 0 00-2-2H6a2 2 0 00-2 2v6a2 2 0 002 2z"/></svg>' },
  { path: '/admin/tickets', name: '工单管理', icon: '<svg fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2"><path stroke-linecap="round" stroke-linejoin="round" d="M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z"/></svg>' },
  { path: '/admin/audit', name: '审计日志', icon: '<svg fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2"><path stroke-linecap="round" stroke-linejoin="round" d="M9 12h6m-6 4h6m2 5H7a2 2 0 01-2-2V5a2 2 0 012-2h5.586a1 1 0 01.707.293l5.414 5.414a1 1 0 01.293.707V19a2 2 0 01-2 2z"/></svg>' },
  { path: '/admin/mail-flows', name: '邮件流转', icon: '<svg fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2"><path stroke-linecap="round" stroke-linejoin="round" d="M19 11H5m14 0a2 2 0 012 2v6a2 2 0 01-2 2H5a2 2 0 01-2-2v-6a2 2 0 012-2m14 0V9a2 2 0 00-2-2M5 11V9a2 2 0 012-2m0 0V5a2 2 0 012-2h6a2 2 0 012 2v2M7 7h10"/></svg>' },
  { path: '/admin/blacklists', name: '黑名单', icon: '<svg fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2"><path stroke-linecap="round" stroke-linejoin="round" d="M12 15v2m-6 4h12a2 2 0 002-2v-6a2 2 0 00-2-2H6a2 2 0 00-2 2v6a2 2 0 002 2zm10-10V7a4 4 0 00-8 0v4h8z"/></svg>' },
  { path: '/admin/plans', name: '套餐与支付', icon: '<svg fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2"><path stroke-linecap="round" stroke-linejoin="round" d="M5 8h14M5 8a2 2 0 110-4h14a2 2 0 110 4M5 8v10a2 2 0 002 2h10a2 2 0 002-2V8m-9 4h4"/></svg>' },
  { path: '/admin/vouchers', name: '兑换码管理', icon: '<svg fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2"><path stroke-linecap="round" stroke-linejoin="round" d="M9 12h.01M15 12h.01M5 8h14a2 2 0 012 2v1a2 2 0 000 4v1a2 2 0 01-2 2H5a2 2 0 01-2-2v-1a2 2 0 000-4V10a2 2 0 012-2z"/></svg>' },
  { path: '/admin/orders', name: '订单管理', icon: '<svg fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2"><path stroke-linecap="round" stroke-linejoin="round" d="M9 5H7a2 2 0 00-2 2v12a2 2 0 002 2h10a2 2 0 002-2V7a2 2 0 00-2-2h-2M9 5a2 2 0 002 2h2a2 2 0 002-2M9 5a2 2 0 012-2h2a2 2 0 012 2m-6 9l2 2 4-4"/></svg>' }
]
</script>
