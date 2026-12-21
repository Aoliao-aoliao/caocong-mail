<template>
  <div v-if="!ready" class="flex h-screen bg-background items-center justify-center">
    <svg class="w-8 h-8 animate-spin text-primary" fill="none" viewBox="0 0 24 24">
      <circle cx="12" cy="12" r="10" stroke="currentColor" stroke-width="4" class="opacity-25"/>
      <path class="opacity-75" fill="currentColor" d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4z"/>
    </svg>
  </div>

  <div v-else class="flex h-screen flex-col overflow-hidden bg-background">

    <!-- 顶栏：左品牌 / 中搜索 / 右账号操作 -->
    <header class="relative z-50 flex h-14 flex-shrink-0 items-center gap-2 border-b border-border bg-card px-3 md:px-4">
      <button type="button"
              :class="['flex h-9 w-9 flex-shrink-0 items-center justify-center rounded-md hover:bg-accent md:hidden', { hidden: mobileSearchOpen }]"
              :title="$t('nav.openMenu')"
              @click="mobileSidebarOpen = true">
        <svg class="h-5 w-5 text-muted-foreground" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <line x1="4" y1="6" x2="20" y2="6"/>
          <line x1="4" y1="12" x2="20" y2="12"/>
          <line x1="4" y1="18" x2="20" y2="18"/>
        </svg>
      </button>

      <!-- 企业通过自有域名访问时显示企业 Logo 与名称，否则为平台品牌 -->
      <BrandMark external-link="/" :class="['flex-shrink-0 md:w-56', { 'hidden md:flex': mobileSearchOpen }]" name-class="hidden text-foreground sm:inline" @click="closeMobileSidebar" />

      <!-- 搜索（仅邮件页面）-->
      <div class="min-w-0 flex-1 px-1 md:px-4">
        <!-- 桌面端：常驻搜索框 -->
        <div v-if="!isManageRoute" class="relative mx-auto hidden w-full max-w-xl md:block">
          <svg class="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-muted-foreground"
               fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
            <circle cx="11" cy="11" r="8"/><line x1="21" y1="21" x2="16.65" y2="16.65"/>
          </svg>
          <input v-model="ui.mailSearch" @keyup.enter="ui.submitMailSearch()"
                 type="text" :placeholder="$t('nav.searchPlaceholder')"
                 class="h-9 w-full rounded-lg border border-input bg-background pl-9 pr-9 text-base focus:outline-none focus:ring-2 focus:ring-ring md:text-sm" />
          <button v-if="ui.mailSearch" @click="ui.clearMailSearch()"
                  class="absolute right-2 top-1/2 -translate-y-1/2 rounded p-0.5 transition-colors hover:bg-accent"
                  :title="$t('nav.clearSearch')">
            <svg class="h-4 w-4 text-muted-foreground" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
              <line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/>
            </svg>
          </button>
        </div>

        <!-- 移动端：点击按钮后展开的搜索框 -->
        <div v-if="!isManageRoute && mobileSearchOpen" class="relative w-full md:hidden">
          <svg class="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-muted-foreground"
               fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
            <circle cx="11" cy="11" r="8"/><line x1="21" y1="21" x2="16.65" y2="16.65"/>
          </svg>
          <input ref="mobileSearchInputRef" v-model="ui.mailSearch" @keyup.enter="ui.submitMailSearch()" @keyup.esc="closeMobileSearch"
                 type="text" :placeholder="$t('nav.searchPlaceholder')"
                 class="h-9 w-full rounded-lg border border-input bg-background pl-9 pr-9 text-base focus:outline-none focus:ring-2 focus:ring-ring" />
          <button v-if="ui.mailSearch" @click="ui.clearMailSearch()"
                  class="absolute right-2 top-1/2 -translate-y-1/2 rounded p-0.5 transition-colors hover:bg-accent"
                  :title="$t('nav.clearSearch')">
            <svg class="h-4 w-4 text-muted-foreground" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
              <line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/>
            </svg>
          </button>
        </div>
      </div>

      <!-- 移动端：搜索按钮，点击展开搜索框 -->
      <button v-if="!isManageRoute" type="button"
              class="flex h-9 w-9 flex-shrink-0 items-center justify-center rounded-md hover:bg-accent md:hidden"
              :title="mobileSearchOpen ? $t('nav.cancelSearch') : $t('common.search')"
              @click="mobileSearchOpen ? closeMobileSearch() : openMobileSearch()">
        <svg v-if="!mobileSearchOpen" class="h-5 w-5 text-muted-foreground" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <circle cx="11" cy="11" r="8"/><line x1="21" y1="21" x2="16.65" y2="16.65"/>
        </svg>
        <svg v-else class="h-5 w-5 text-muted-foreground" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/>
        </svg>
      </button>

      <!-- 右侧：通知 / 主题 / 设置 / 账号 -->
      <div :class="['flex flex-shrink-0 items-center gap-1', { 'hidden md:flex': mobileSearchOpen }]">
        <NotificationBell />
        <LangSwitch class="hidden sm:inline-flex" />
        <button @click="toggleTheme"
                class="flex h-8 w-8 items-center justify-center rounded-md hover:bg-accent transition-colors"
                :title="isDark ? $t('nav.lightMode') : $t('nav.darkMode')">
          <svg v-if="isDark" class="w-4 h-4 text-muted-foreground" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
            <circle cx="12" cy="12" r="5"/><line x1="12" y1="1" x2="12" y2="3"/><line x1="12" y1="21" x2="12" y2="23"/>
            <line x1="4.22" y1="4.22" x2="5.64" y2="5.64"/><line x1="18.36" y1="18.36" x2="19.78" y2="19.78"/>
            <line x1="1" y1="12" x2="3" y2="12"/><line x1="21" y1="12" x2="23" y2="12"/>
            <line x1="4.22" y1="19.78" x2="5.64" y2="18.36"/><line x1="18.36" y1="5.64" x2="19.78" y2="4.22"/>
          </svg>
          <svg v-else class="w-4 h-4 text-muted-foreground" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
            <path d="M21 12.79A9 9 0 1 1 11.21 3 7 7 0 0 0 21 12.79z"/>
          </svg>
        </button>
        <router-link v-if="isManageRoute" to="/"
                class="flex h-8 w-8 items-center justify-center rounded-md hover:bg-accent transition-colors"
                :title="$t('nav.backToMail')">
          <svg class="w-4 h-4 text-muted-foreground" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
            <line x1="19" y1="12" x2="5" y2="12"/>
            <polyline points="12 19 5 12 12 5"/>
          </svg>
        </router-link>
        <router-link v-else to="/manage/account"
                class="flex h-8 w-8 items-center justify-center rounded-md hover:bg-accent transition-colors"
                :title="$t('common.settings')">
          <svg class="w-4 h-4 text-muted-foreground" fill="none" stroke="currentColor" viewBox="0 0 24 24">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2"
              d="M10.325 4.317c.426-1.756 2.924-1.756 3.35 0a1.724 1.724 0 002.573 1.066c1.543-.94 3.31.826 2.37 2.37a1.724 1.724 0 001.065 2.572c1.756.426 1.756 2.924 0 3.35a1.724 1.724 0 00-1.066 2.573c.94 1.543-.826 3.31-2.37 2.37a1.724 1.724 0 00-2.572 1.065c-.426 1.756-2.924 1.756-3.35 0a1.724 1.724 0 00-2.573-1.066c-1.543.94-3.31-.826-2.37-2.37a1.724 1.724 0 00-1.065-2.572c-1.756-.426-1.756-2.924 0-3.35a1.724 1.724 0 001.066-2.573c-.94-1.543.826-3.31 2.37-2.37.996.608 2.296.07 2.572-1.065z"/>
            <circle cx="12" cy="12" r="3"/>
          </svg>
        </router-link>

        <div class="relative">
          <button @click="showUserMenu = !showUserMenu"
                  class="flex items-center gap-2 rounded-md py-1 pl-1 pr-1.5 hover:bg-accent transition-colors"
                  :title="$t('nav.userMenu')">
            <span class="relative flex h-8 w-8 flex-shrink-0">
              <img v-if="userStore.user?.avatarUrl && !avatarFailed" :src="userStore.user.avatarUrl" alt=""
                   class="h-8 w-8 rounded-full object-cover" referrerpolicy="no-referrer"
                   @error="avatarFailed = true" />
              <span v-else class="flex h-8 w-8 items-center justify-center rounded-full bg-primary text-xs font-semibold text-primary-foreground">
                {{ initials(userStore.user?.username || 'U') }}
              </span>
              <span v-if="isPro" :title="$t('nav.proMember')"
                    class="absolute -bottom-0.5 -right-0.5 flex h-3.5 w-3.5 items-center justify-center rounded-full bg-gradient-to-br from-amber-400 to-orange-500 ring-2 ring-card">
                <svg class="h-2 w-2 text-white" fill="currentColor" viewBox="0 0 24 24"><path d="M5 16L3 6l5.5 4L12 4l3.5 6L21 6l-2 10H5zm0 2h14v2H5v-2z"/></svg>
              </span>
            </span>
            <span class="hidden max-w-[9rem] truncate text-sm font-medium lg:inline">{{ userStore.user?.username || $t('common.user') }}</span>
          </button>

          <!-- 用户菜单浮层 -->
          <div v-if="showUserMenu"
               class="absolute right-0 top-full z-50 mt-1 w-56 rounded-lg border border-border bg-card py-2 shadow-lg">
            <div class="px-4 py-2 border-b border-border">
              <div class="flex items-center gap-1.5 min-w-0">
                <span class="text-sm font-medium truncate">{{ userStore.user?.username }}</span>
                <span v-if="isPro" class="flex-shrink-0 rounded-full bg-gradient-to-br from-amber-400 to-orange-500 px-1.5 py-0.5 text-[10px] font-semibold leading-none text-white">PRO</span>
              </div>
            </div>
            <router-link to="/manage/account" @click="showUserMenu = false"
                         class="w-full flex items-center gap-2 px-4 py-2 text-sm hover:bg-accent transition-colors">
              <svg class="w-4 h-4 text-muted-foreground flex-shrink-0" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                <path d="M10.325 4.317c.426-1.756 2.924-1.756 3.35 0a1.724 1.724 0 002.573 1.066c1.543-.94 3.31.826 2.37 2.37a1.724 1.724 0 001.065 2.572c1.756.426 1.756 2.924 0 3.35a1.724 1.724 0 00-1.066 2.573c.94 1.543-.826 3.31-2.37 2.37a1.724 1.724 0 00-2.572 1.065c-.426 1.756-2.924 1.756-3.35 0a1.724 1.724 0 00-2.573-1.066c-1.543.94-3.31-.826-2.37-2.37a1.724 1.724 0 00-1.065-2.572c-1.756-.426-1.756-2.924 0-3.35a1.724 1.724 0 001.066-2.573c-.94-1.543.826-3.31 2.37-2.37.996.608 2.296.07 2.572-1.065z"/>
                <circle cx="12" cy="12" r="3"/>
              </svg>
              <span>{{ $t('nav.account') }}</span>
            </router-link>
            <router-link to="/manage/plan" @click="showUserMenu = false"
                         class="w-full flex items-center gap-2 px-4 py-2 text-sm hover:bg-accent transition-colors">
              <svg class="w-4 h-4 text-muted-foreground flex-shrink-0" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                <path d="M12 2l2.6 6.6L21 9.6l-4.8 4.5L17.4 21 12 17.7 6.6 21l1.2-6.9L3 9.6l6.4-1z"/>
              </svg>
              <span>{{ $t('nav.plan') }}</span>
            </router-link>
            <router-link to="/manage/billing" @click="showUserMenu = false"
                         class="w-full flex items-center gap-2 px-4 py-2 text-sm hover:bg-accent transition-colors">
              <svg class="w-4 h-4 text-muted-foreground flex-shrink-0" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                <rect x="3" y="4" width="18" height="16" rx="2"/>
                <path d="M7 9h10"/><path d="M7 13h6"/><path d="M7 17h4"/>
              </svg>
              <span>{{ $t('nav.billing') }}</span>
            </router-link>
            <router-link v-if="isAdminUser" to="/admin" @click="showUserMenu = false"
                         class="w-full flex items-center gap-2 px-4 py-2 text-sm text-primary hover:bg-accent transition-colors">
              <svg class="w-4 h-4 flex-shrink-0" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                <rect x="3" y="3" width="18" height="18" rx="2" ry="2"/>
                <line x1="9" y1="3" x2="9" y2="21"/>
                <path d="M14 8h.01M14 12h.01M14 16h.01"/>
              </svg>
              <span class="font-medium">{{ $t('nav.admin') }}</span>
            </router-link>
            <!-- The header switcher is hidden on narrow screens, so mobile
                 users reach the language choice from here. -->
            <div class="flex items-center justify-between gap-2 px-4 py-2 sm:hidden">
              <span class="text-sm">{{ $t('common.languageSwitch') }}</span>
              <LangSwitch />
            </div>
            <button @click="logout" class="w-full flex items-center gap-2 px-4 py-2 text-sm text-destructive hover:bg-accent transition-colors">
              <svg class="w-4 h-4 flex-shrink-0" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                <path d="M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4"/>
                <polyline points="16 17 21 12 16 7"/>
                <line x1="21" y1="12" x2="9" y2="12"/>
              </svg>
              <span>{{ $t('nav.logout') }}</span>
            </button>
          </div>
        </div>
      </div>
    </header>

    <div class="flex min-h-0 flex-1 overflow-hidden">

    <!-- 侧边栏 -->
    <aside
      :class="[
        'fixed bottom-0 left-0 top-14 z-40 w-[85vw] max-w-[320px] border-r border-border bg-card flex flex-col transition-transform duration-200 md:static md:z-30 md:h-full md:w-64 md:max-w-none md:translate-x-0',
        mobileSidebarOpen ? 'translate-x-0' : '-translate-x-full md:translate-x-0'
      ]">

      <!-- 邮箱选择器（仅邮件页面显示）-->
      <div class="p-3 border-b border-border" v-if="!isManageRoute">
        <div class="relative">
          <div class="flex items-center gap-1">
            <!-- 邮箱下拉按钮 -->
            <button @click.stop="showMailboxMenu = !showMailboxMenu"
                    class="flex-1 min-w-0 flex items-center gap-2 h-9 px-3 border border-input rounded-md bg-background hover:bg-accent transition-colors text-sm">
              <svg class="w-4 h-4 text-muted-foreground flex-shrink-0" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                <path d="M4 4h16c1.1 0 2 .9 2 2v12c0 1.1-.9 2-2 2H4c-1.1 0-2-.9-2-2V6c0-1.1.9-2 2-2z"/>
                <polyline points="22,6 12,13 2,6"/>
              </svg>
              <span class="flex-1 truncate text-left">{{ currentMailbox?.address || $t('nav.allMailboxes') }}</span>
              <span v-if="(currentMailbox?.unread_count || 0) > 0"
                    class="text-xs bg-destructive text-white px-1.5 py-0.5 rounded-full min-w-5 text-center flex-shrink-0">
                {{ currentMailbox?.unread_count }}
              </span>
              <svg class="w-4 h-4 text-muted-foreground flex-shrink-0" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                <path d="m6 9 6 6 6-6"/>
              </svg>
            </button>
            <!-- 复制按钮 -->
            <button v-if="currentMailbox"
                    @click.stop="copyAddress"
                    class="flex-shrink-0 h-9 w-9 flex items-center justify-center border border-input rounded-md bg-background hover:bg-accent transition-colors"
                    :title="$t('nav.copyAddress')">
              <svg v-if="copied" class="w-4 h-4 text-green-500" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                <path d="M20 6L9 17l-5-5"/>
              </svg>
              <svg v-else class="w-4 h-4 text-muted-foreground" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                <rect x="9" y="9" width="13" height="13" rx="2" ry="2"/>
                <path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/>
              </svg>
            </button>
          </div>

          <!-- 邮箱下拉菜单 -->
          <div v-if="showMailboxMenu"
               class="absolute left-0 right-0 top-10 bg-card border border-border rounded-md shadow-lg z-50 py-1"
               @click.stop>
            <div class="max-h-72 overflow-y-auto">
              <button
                @click.stop="selectAllMailboxes"
                :class="['w-full px-3 py-2 text-left hover:bg-accent transition-colors flex items-center gap-2 text-sm',
                  !currentMailbox ? 'bg-accent/50' : '']">
                <svg class="w-4 h-4 text-muted-foreground flex-shrink-0" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                  <path d="M4 4h16c1.1 0 2 .9 2 2v12c0 1.1-.9 2-2 2H4c-1.1 0-2-.9-2-2V6c0-1.1.9-2 2-2z"/>
                  <polyline points="22,6 12,13 2,6"/>
                </svg>
                <span class="flex-1 truncate">{{ $t('nav.allMailboxes') }}</span>
              </button>
              <template v-for="group in mailboxGroups" :key="group.id">
                <div v-if="mailboxGroups.length > 1"
                     class="px-3 pt-2 pb-1 text-xs font-medium text-muted-foreground">{{ group.name }}</div>
                <button v-for="mb in group.items" :key="mb.id"
                        @click.stop="selectMailbox(mb)"
                        :class="['w-full px-3 py-2 text-left hover:bg-accent transition-colors flex items-center gap-2 text-sm',
                          currentMailbox?.id === mb.id ? 'bg-accent/50' : '']">
                  <svg class="w-4 h-4 text-muted-foreground flex-shrink-0" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                    <path d="M4 4h16c1.1 0 2 .9 2 2v12c0 1.1-.9 2-2 2H4c-1.1 0-2-.9-2-2V6c0-1.1.9-2 2-2z"/>
                    <polyline points="22,6 12,13 2,6"/>
                  </svg>
                  <span class="flex-1 truncate">{{ mb.address }}</span>
                  <span v-if="(mb.unread_count || 0) > 0"
                        class="text-xs bg-destructive text-white px-1.5 py-0.5 rounded-full min-w-5 text-center flex-shrink-0">
                    {{ mb.unread_count }}
                  </span>
                </button>
              </template>
              <div v-if="mailboxes.length === 0" class="px-3 py-3 text-sm text-muted-foreground text-center">{{ $t('nav.noMailboxes') }}</div>
            </div>
          </div>
        </div>
      </div>

      <!-- 可滚动内容区 -->
      <div class="flex-1 overflow-y-auto p-2">

        <template v-if="!isManageRoute">
          <!-- 写信按钮 -->
        <div class="px-1 pt-1 pb-3">
          <button @click="openCompose"
                  class="w-full flex items-center justify-center gap-2 px-4 py-2.5 bg-primary text-primary-foreground rounded-lg hover:opacity-90 transition-opacity font-medium text-sm shadow-sm">
            <svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
              <path d="M12 20h9"/>
              <path d="M16.5 3.5a2.121 2.121 0 0 1 3 3L7 19l-4 1 1-4L16.5 3.5z"/>
            </svg>
            {{ $t('nav.compose') }}
          </button>
        </div>

        <!-- 邮件文件夹 -->
        <div class="mb-4">
          <div class="px-2 py-1 text-xs font-semibold text-muted-foreground uppercase">{{ $t('nav.mail') }}</div>
          <nav class="space-y-1">
            <button v-for="item in mailFolders" :key="item.id"
                    @click="goFolder(item.id)"
                    :class="['w-full flex items-center justify-between px-3 py-2 rounded-md text-sm transition-colors',
                      currentFolder === item.id && !activeTagId && !activeCustomFolder
                        ? 'bg-accent text-accent-foreground'
                        : 'hover:bg-accent/50']">
              <div class="flex items-center gap-2">
                <span class="w-4 h-4 flex-shrink-0" v-html="item.icon"></span>
                <span>{{ item.name }}</span>
              </div>
              <span v-if="item.id === 'inbox' && unreadCount > 0"
                    class="text-xs bg-primary/10 text-primary px-2 py-0.5 rounded-full">
                {{ unreadCount }}
              </span>
              <span v-if="item.id === 'snoozed' && snoozedCount > 0"
                    class="text-xs bg-primary/10 text-primary px-2 py-0.5 rounded-full">
                {{ snoozedCount }}
              </span>
              <span v-if="item.id === 'drafts' && draftsCount > 0"
                    class="text-xs bg-primary/10 text-primary px-2 py-0.5 rounded-full">
                {{ draftsCount }}
              </span>
            </button>
          </nav>
        </div>

        <!-- 自定义文件夹 -->
        <div class="mb-4 relative">
          <div class="flex items-center justify-between px-2 py-1">
            <button @click="foldersOpen = !foldersOpen"
                    class="flex items-center gap-1 text-xs font-semibold text-muted-foreground uppercase hover:text-foreground transition-colors">
              <span>{{ foldersOpen ? '▼' : '▶' }}</span>
              <span>{{ $t('nav.folders') }}</span>
            </button>
            <button @click="showCreateFolder = !showCreateFolder; showCreateLabel = false"
                    class="text-xs text-muted-foreground hover:text-primary transition-colors" :title="$t('nav.addFolder')">＋</button>
          </div>
          <!-- 悬浮创建文件夹表单 -->
          <div v-if="showCreateFolder" class="absolute left-0 right-0 top-8 z-50 px-2">
            <div class="bg-card rounded-lg border border-border p-6 shadow-lg">
            <h3 class="font-semibold text-lg mb-4">{{ $t('nav.addFolder') }}</h3>
            <div class="space-y-4">
              <div>
                <label class="block text-sm font-medium mb-2">{{ $t('nav.folderName') }}</label>
                <input v-model="newFolderName" @keyup.enter="createFolder" type="text"
                       :placeholder="$t('nav.folderNamePlaceholder')" maxlength="20"
                       class="w-full px-3 py-2 border border-input rounded-md bg-background focus:outline-none focus:ring-2 focus:ring-ring" />
              </div>
            </div>
            <div class="flex gap-3 mt-6">
              <button @click="showCreateFolder = false" class="flex-1 px-4 py-2 border border-border rounded-md hover:bg-accent transition-colors">{{ $t('common.cancel') }}</button>
              <button @click="createFolder" :disabled="!newFolderName.trim()" class="flex-1 px-4 py-2 bg-primary text-primary-foreground rounded-md hover:opacity-90 transition-opacity disabled:opacity-50">{{ $t('common.create') }}</button>
            </div>
          </div>
          </div>
          <nav v-if="foldersOpen" class="space-y-1">
            <div v-if="customFolders.length === 0" class="px-3 py-2 text-sm text-muted-foreground">{{ $t('nav.noCustomFolders') }}</div>
            <button v-for="f in customFolders" :key="f.id"
                    @click="goCustomFolder(f.id)"
                    :class="['w-full flex items-center gap-2 px-3 py-2 rounded-md text-sm transition-colors',
                      activeCustomFolder === f.id ? 'bg-accent text-accent-foreground' : 'hover:bg-accent/50']">
              <span>{{ f.icon || '📁' }}</span>
              <span>{{ f.name }}</span>
            </button>
          </nav>
        </div>

        <!-- 标签 -->
        <div class="mb-4 relative">
          <div class="flex items-center justify-between px-2 py-1">
            <button @click="tagsOpen = !tagsOpen"
                    class="flex items-center gap-1 text-xs font-semibold text-muted-foreground uppercase hover:text-foreground transition-colors">
              <span>{{ tagsOpen ? '▼' : '▶' }}</span>
              <span>{{ $t('nav.labels') }}</span>
            </button>
            <button @click="showCreateLabel = !showCreateLabel; showCreateFolder = false"
                    class="text-xs text-muted-foreground hover:text-primary transition-colors" :title="$t('nav.addLabel')">＋</button>
          </div>
          <!-- 悬浮创建标签表单 -->
          <div v-if="showCreateLabel" class="absolute left-0 right-0 top-8 z-50 px-2">
            <div class="bg-card rounded-lg border border-border p-6 shadow-lg">
            <h3 class="font-semibold text-lg mb-4">{{ $t('nav.addLabel') }}</h3>
            <div class="space-y-4">
              <div>
                <label class="block text-sm font-medium mb-2">{{ $t('nav.labelName') }}</label>
                <input v-model="newLabelName" @keyup.enter="createLabel" type="text"
                       :placeholder="$t('nav.labelNamePlaceholder')" maxlength="20"
                       class="w-full px-3 py-2 border border-input rounded-md bg-background focus:outline-none focus:ring-2 focus:ring-ring" />
              </div>
              <div>
                <label class="block text-sm font-medium mb-2">{{ $t('nav.labelColor') }}</label>
                <div class="flex gap-2">
                  <input v-model="newLabelColor" type="color"
                         class="w-12 h-10 rounded-md border border-input cursor-pointer" />
                  <div class="flex-1 rounded-md border border-input flex items-center justify-center text-sm"
                       :style="{ backgroundColor: newLabelColor + '20', color: newLabelColor }">
                    {{ $t('nav.preview') }}
                  </div>
                </div>
              </div>
            </div>
            <div class="flex gap-3 mt-6">
              <button @click="showCreateLabel = false" class="flex-1 px-4 py-2 border border-border rounded-md hover:bg-accent transition-colors">{{ $t('common.cancel') }}</button>
              <button @click="createLabel" :disabled="!newLabelName.trim()" class="flex-1 px-4 py-2 bg-primary text-primary-foreground rounded-md hover:opacity-90 transition-opacity disabled:opacity-50">{{ $t('common.create') }}</button>
            </div>
          </div>
          </div>
          <nav v-if="tagsOpen" class="space-y-1">
            <button v-for="tag in tags" :key="tag.id"
                    @click="filterByTag(tag)"
                    :class="['w-full flex items-center gap-2 px-3 py-2 rounded-md text-sm transition-colors',
                      activeTagId === tag.id ? 'bg-accent text-accent-foreground' : 'hover:bg-accent/50']">
              <div class="w-3 h-3 rounded-full" :style="{ backgroundColor: tag.color || '#888' }"></div>
              <span>{{ tag.name }}</span>
            </button>
          </nav>
        </div>
        </template>

        <template v-else>
          <!-- 管理菜单 -->
          <div class="mb-4">
            <div class="px-2 py-1 text-xs font-semibold text-muted-foreground uppercase mt-2">{{ $t('nav.manage') }}</div>
            <nav class="space-y-1">
              <router-link v-for="item in manageItems" :key="item.path"
                           :to="item.path"
                           class="w-full flex items-center justify-between px-3 py-2 rounded-md text-sm transition-colors hover:bg-accent/50"
                           active-class="bg-accent text-accent-foreground">
                <div class="flex items-center gap-2">
                  <span class="w-4 h-4 flex-shrink-0" v-html="item.icon"></span>
                  <span>{{ item.name }}</span>
                </div>
              </router-link>
            </nav>
          </div>
          
          <!-- 退出登录 -->
          <div class="border-t border-border my-3"></div>
          <button @click="logout" class="w-full flex items-center gap-2 px-3 py-2 rounded-md text-sm text-destructive hover:bg-accent transition-colors">
            <svg class="w-4 h-4 flex-shrink-0" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
              <path d="M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4"/>
              <polyline points="16 17 21 12 16 7"/>
              <line x1="21" y1="12" x2="9" y2="12"/>
            </svg>
            <span>{{ $t('nav.logout') }}</span>
          </button>
        </template>

      </div>
    </aside>

    <!-- 主内容 -->
    <div
      v-if="mobileSidebarOpen"
      class="fixed inset-0 top-14 z-30 bg-black/40 md:hidden"
      @click="closeMobileSidebar">
    </div>

    <div class="flex min-w-0 flex-1 flex-col overflow-hidden">
      <div class="min-h-0 flex-1 overflow-hidden flex flex-col">
        <router-view />
      </div>
    </div>

    </div>

    <!-- 点击外部关闭菜单 -->
    <div v-if="showUserMenu || showMailboxMenu"
         class="fixed inset-0 z-20"
         @click="showUserMenu = false; showMailboxMenu = false">
    </div>




    <!-- 写信弹窗 -->
    <ComposeModal v-if="ui.composeOpen" @close="ui.composeOpen = false" />
  </div>
</template>

<script setup>
import { translate as $t } from '@/i18n'
import { ref, computed, watch, onMounted, onBeforeUnmount, nextTick, provide, defineAsyncComponent } from 'vue'
import { useRouter, useRoute } from 'vue-router'
import { useUserStore } from '@/stores/user'
import BrandMark from '@/components/BrandMark.vue'
import NotificationBell from '@/components/NotificationBell.vue'
import LangSwitch from '@/components/LangSwitch.vue'
import { useUIStore } from '@/stores/ui'
import { useNotificationStore } from '@/stores/notifications'
import { mailboxAPI, labelAPI, sharingAPI, folderAPI, subscriptionAPI } from '@/api'
const ComposeModal = defineAsyncComponent(() => import('@/components/ComposeModal.vue'))

// 标签相关
const showCreateLabel = ref(false)
const newLabelName = ref('')
const newLabelColor = ref('#6d4aff')

function openCreateLabel() {
  newLabelName.value = ''
  newLabelColor.value = '#10b981'
  showCreateLabel.value = true
}

async function createLabel() {
  if (!newLabelName.value.trim()) return
  try {
    const res = await labelAPI.create({ name: newLabelName.value.trim(), color: newLabelColor.value })
    const newTag = res.data
    if (newTag?.id) tags.value.push(newTag)
    showCreateLabel.value = false
  } catch {
    showCreateLabel.value = false
  }
}

const router = useRouter()
const route = useRoute()
const isManageRoute = computed(() => route.path.startsWith('/manage'))
const isOnboardingRoute = computed(() => route.path === '/onboarding')
const userStore = useUserStore()
const ui = useUIStore()
const notificationStore = useNotificationStore()
const isAdminUser = computed(() => userStore.user?.is_admin === true || userStore.user?.isAdmin === true)

const pendingSharingCount = ref(0)
const ready = ref(false)
const mailboxes = ref([])
const currentMailbox = ref(null)
// Group mailboxes for the switcher: personal first, then one group per
// organization (org info comes from the mailbox list endpoint).
const mailboxGroups = computed(() => {
  const personal = []
  const orgMap = new Map()
  for (const mb of mailboxes.value) {
    if (mb.organization_id) {
      if (!orgMap.has(mb.organization_id)) {
        orgMap.set(mb.organization_id, { id: mb.organization_id, name: mb.organization_name || $t('nav.orgMailboxes'), items: [] })
      }
      orgMap.get(mb.organization_id).items.push(mb)
    } else {
      personal.push(mb)
    }
  }
  const groups = []
  if (personal.length) groups.push({ id: 'personal', name: $t('nav.personalMailboxes'), items: personal })
  for (const g of orgMap.values()) groups.push(g)
  return groups
})
const showMailboxMenu = ref(false)
const showUserMenu = ref(false)
const avatarFailed = ref(false)
watch(() => userStore.user?.avatarUrl, () => { avatarFailed.value = false })
const mobileSidebarOpen = ref(false)
const mobileSearchOpen = ref(false)
const mobileSearchInputRef = ref(null)
const isPro = ref(false)

function loadProStatus() {
  subscriptionAPI.get().then(res => {
    isPro.value = ['active', 'grace'].includes(res.data?.status)
  }).catch(() => {})
}

function openMobileSearch() {
  mobileSearchOpen.value = true
  nextTick(() => mobileSearchInputRef.value?.focus())
}

function closeMobileSearch() {
  mobileSearchOpen.value = false
}

watch(() => route.path, () => { mobileSearchOpen.value = false })
const copied = ref(false)
const unreadCount = ref(0)
const snoozedCount = ref(0)
const draftsCount = ref(0)
const currentFolder = ref('inbox')
const activeTagId = ref(null)
const activeCustomFolder = ref(null)
const tags = ref([])
const customFolders = ref([])
const quickFilters = ref({ has_attachment: false, has_label: false, recent_7d: false })
const foldersOpen = ref(true)
const tagsOpen = ref(true)
const isDark = ref(document.documentElement.classList.contains('dark'))
let mailboxRefreshTimer = null

// 文件夹相关
const showCreateFolder = ref(false)
const newFolderName = ref('')

async function createFolder() {
  if (!newFolderName.value.trim() || !currentMailbox.value?.id) return
  try {
    const res = await folderAPI.create(currentMailbox.value.id, {
      name: newFolderName.value.trim()
    })
    const newFolder = res.data
    if (newFolder?.id) customFolders.value.push(newFolder)
    showCreateFolder.value = false
  } catch (error) {
    ui.error(error?.response?.data?.error || $t('nav.folderCreateFailed'))
  }
}

provide('currentMailbox', currentMailbox)
provide('currentFolder', currentFolder)
provide('quickFilters', quickFilters)
provide('activeTagId', activeTagId)
provide('unreadCount', unreadCount)
provide('snoozedCount', snoozedCount)
provide('draftsCount', draftsCount)
provide('activeCustomFolder', activeCustomFolder)

const g = 'fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" class="w-4 h-4 text-muted-foreground"'

// Folder and nav labels are computed rather than plain arrays so they re-render
// when the user switches language.
const mailFolders = computed(() => [
  { id: 'inbox',    name: $t('nav.inbox'),  icon: `<svg ${g}><polyline points="22 12 16 12 14 15 10 15 8 12 2 12"/><path d="M5.45 5.11 2 12v6a2 2 0 0 0 2 2h16a2 2 0 0 0 2-2v-6l-3.45-6.89A2 2 0 0 0 16.76 4H7.24a2 2 0 0 0-1.79 1.11z"/></svg>` },
  { id: 'flagged',  name: $t('nav.flagged'), icon: `<svg ${g}><polygon points="12 2 15.09 8.26 22 9.27 17 14.14 18.18 21.02 12 17.77 5.82 21.02 7 14.14 2 9.27 8.91 8.26 12 2"/></svg>` },
  { id: 'drafts',   name: $t('nav.drafts'),  icon: `<svg ${g}><path d="M12 20h9"/><path d="M16.5 3.5a2.121 2.121 0 0 1 3 3L7 19l-4 1 1-4L16.5 3.5z"/></svg>` },
  { id: 'sent',     name: $t('nav.sent'),  icon: `<svg ${g}><line x1="22" y1="2" x2="11" y2="13"/><polygon points="22 2 15 22 11 13 2 9 22 2"/></svg>` },
  { id: 'archived', name: $t('nav.archived'),  icon: `<svg ${g}><polyline points="21 8 21 21 3 21 3 8"/><rect x="1" y="3" width="22" height="5"/><line x1="10" y1="12" x2="14" y2="12"/></svg>` },
  { id: 'snoozed',  name: $t('nav.snoozed'), icon: `<svg ${g}><circle cx="12" cy="12" r="9"/><polyline points="12 7 12 12 15 14"/></svg>` },
  { id: 'trash',    name: $t('nav.trash'),  icon: `<svg ${g}><polyline points="3 6 5 6 21 6"/><path d="M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6m3 0V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2"/></svg>` },
  { id: 'spam',     name: $t('nav.spam'), icon: `<svg ${g}><circle cx="12" cy="12" r="10"/><line x1="4.93" y1="4.93" x2="19.07" y2="19.07"/></svg>` },
])

const baseManageItems = computed(() => [
  { path: '/manage/account',        name: $t('nav.account'),   icon: `<svg ${g}><path d="M10.325 4.317c.426-1.756 2.924-1.756 3.35 0a1.724 1.724 0 002.573 1.066c1.543-.94 3.31.826 2.37 2.37a1.724 1.724 0 001.065 2.572c1.756.426 1.756 2.924 0 3.35a1.724 1.724 0 00-1.066 2.573c.94 1.543-.826 3.31-2.37 2.37a1.724 1.724 0 00-2.572 1.065c-.426 1.756-2.924 1.756-3.35 0a1.724 1.724 0 00-2.573-1.066c-1.543.94-3.31-.826-2.37-2.37a1.724 1.724 0 00-1.065-2.572c-1.756-.426-1.756-2.924 0-3.35a1.724 1.724 0 001.066-2.573c-.94-1.543.826-3.31 2.37-2.37.996.608 2.296.07 2.572-1.065z"/><circle cx="12" cy="12" r="3"/></svg>` },
  { path: '/manage/mailboxes',       name: $t('nav.mailboxes'),   icon: `<svg ${g}><path d="M4 4h16c1.1 0 2 .9 2 2v12c0 1.1-.9 2-2 2H4c-1.1 0-2-.9-2-2V6c0-1.1.9-2 2-2z"/><polyline points="22,6 12,13 2,6"/></svg>` },
  { path: '/manage/contacts',        name: $t('nav.contacts'), icon: `<svg ${g}><path d="M20 21v-2a4 4 0 0 0-4-4H8a4 4 0 0 0-4 4v2"/><circle cx="12" cy="7" r="4"/></svg>` },
  { path: '/manage/cleanup',         name: $t('nav.cleanup'),   icon: `<svg ${g}><path d="M3 6h18"/><path d="M8 6V4h8v2"/><path d="M19 6l-1 14H6L5 6"/><line x1="10" y1="11" x2="10" y2="17"/><line x1="14" y1="11" x2="14" y2="17"/></svg>` },
  { path: '/manage/pending-cleanup', name: $t('nav.pendingCleanup'), icon: `<svg ${g}><circle cx="12" cy="12" r="10"/><polyline points="12 6 12 12 16 14"/></svg>` },
  { path: '/manage/rules',           name: $t('nav.rules'),   icon: `<svg ${g}><polygon points="22 3 2 3 10 12.46 10 19 14 21 14 12.46 22 3"/></svg>` },
  { path: '/manage/sharing',         name: $t('nav.sharing'),   icon: `<svg ${g}><path d="M17 20h5v-2a3 3 0 00-5.356-1.857M17 20H7m10 0v-2c0-.656-.126-1.283-.356-1.857M7 20H2v-2a3 3 0 015.356-1.857M7 20v-2c0-.656.126-1.283.356-1.857m0 0a5.002 5.002 0 019.288 0M15 7a3 3 0 11-6 0 3 3 0 016 0z"/></svg>` },
  { path: '/manage/organizations',   name: $t('nav.organizations'),   icon: `<svg ${g}><path d="M3 21h18"/><path d="M5 21V7l8-4v18"/><path d="M19 21V11l-6-4"/><path d="M9 9v.01"/><path d="M9 12v.01"/><path d="M9 15v.01"/></svg>` },
  { path: '/manage/quarantine',      name: $t('nav.quarantine'), icon: `<svg ${g}><path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z"/></svg>` },
  { path: '/manage/transfers',       name: $t('nav.transfers'),   icon: `<svg ${g}><polyline points="17 1 21 5 17 9"/><path d="M3 11V9a4 4 0 0 1 4-4h14"/><polyline points="7 23 3 19 7 15"/><path d="M21 13v2a4 4 0 0 1-4 4H3"/></svg>` },
  { path: '/manage/dashboard',       name: $t('nav.stats'),   icon: `<svg ${g}><path d="M18 20V10"/><path d="M12 20V4"/><path d="M6 20v-6"/></svg>` },
  { path: '/manage/tickets',         name: $t('nav.feedback'),       icon: `<svg ${g}><path d="M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z"/></svg>` },
  { path: '/manage/developer',       name: $t('nav.developer'),     icon: `<svg ${g}><polyline points="16 18 22 12 16 6"/><polyline points="8 6 2 12 8 18"/></svg>` },
])

const manageItems = computed(() => {
  const items = [...baseManageItems.value]
  if (isAdminUser.value) {
    items.push({
      path: '/admin',
      name: $t('nav.admin'),
      icon: `<svg ${g}><rect x="3" y="3" width="18" height="18" rx="2" ry="2"/><line x1="9" y1="3" x2="9" y2="21"/><path d="M14 8h.01M14 12h.01M14 16h.01"/></svg>`
    })
  }
  return items
})

function initials(name) {
  return name.split(' ').map(s => s[0]).join('').toUpperCase().slice(0, 2)
}

function toggleTheme() {
  isDark.value = !isDark.value
  document.documentElement.classList.toggle('dark', isDark.value)
  localStorage.setItem('theme', isDark.value ? 'dark' : 'light')
}

async function copyAddress() {
  const addr = currentMailbox.value?.address
  if (!addr) return
  try {
    await navigator.clipboard.writeText(addr)
  } catch {
    const el = document.createElement('textarea')
    el.value = addr
    document.body.appendChild(el)
    el.select()
    document.execCommand('copy')
    document.body.removeChild(el)
  }
  copied.value = true
  setTimeout(() => { copied.value = false }, 1500)
}

function loadFoldersForMailbox(mailboxId) {
  if (!mailboxId) {
    customFolders.value = []
    return
  }

  const requestedMailboxId = mailboxId
  folderAPI.list(mailboxId)
    .then(res => {
      if (currentMailbox.value?.id !== requestedMailboxId) return
      const data = res.data ?? res
      customFolders.value = Array.isArray(data) ? data : (data?.folders || data?.data || [])
    })
    .catch(() => {
      if (currentMailbox.value?.id === requestedMailboxId) {
        customFolders.value = []
      }
    })
}

function applyMailboxSelection(mb, { resetView = false } = {}) {
  currentMailbox.value = mb || null
  unreadCount.value = mb
    ? Number(mb?.unread_count || 0)
    : mailboxes.value.reduce((sum, item) => sum + Number(item?.unread_count || 0), 0)
  if (resetView) {
    currentFolder.value = 'inbox'
    activeTagId.value = null
    activeCustomFolder.value = null
  }
  loadFoldersForMailbox(mb?.id)
}

function selectAllMailboxes() {
  applyMailboxSelection(null, { resetView: true })
  showMailboxMenu.value = false
  closeMobileSidebar()

  const nextQuery = { ...route.query, mailbox: 'all' }
  delete nextQuery.mail
  const target = { path: '/', query: nextQuery }
  if (router.currentRoute.value.path === '/') {
    router.replace(target).catch(() => {})
  } else {
    router.push(target).catch(() => {})
  }
}

function selectMailbox(mb) {
  if (!mb?.id) return
  applyMailboxSelection(mb, { resetView: true })
  showMailboxMenu.value = false
  closeMobileSidebar()

  const nextQuery = { ...route.query, mailbox: mb.id }
  delete nextQuery.mail
  const target = { path: '/', query: nextQuery }
  if (router.currentRoute.value.path === '/') {
    router.replace(target).catch(() => {})
  } else {
    router.push(target).catch(() => {})
  }
}

function closeMobileSidebar() {
  mobileSidebarOpen.value = false
}

function syncCurrentMailboxSelection(nextMailboxes) {
  if (!Array.isArray(nextMailboxes) || nextMailboxes.length === 0) {
    mailboxes.value = []
    applyMailboxSelection(null, { resetView: true })
    if (!isManageRoute.value && !isOnboardingRoute.value) {
      router.replace(isAdminUser.value ? '/admin/dashboard' : '/onboarding')
    }
    return
  }

  const requestedId = typeof route.query.mailbox === 'string' ? route.query.mailbox : ''
  const selectedId = requestedId && requestedId !== 'all' ? requestedId : currentMailbox.value?.id
  const nextSelected = requestedId === 'all'
    ? null
    : selectedId
    ? nextMailboxes.find((mb) => mb.id === selectedId) || nextMailboxes[0]
    : nextMailboxes[0]

  mailboxes.value = nextMailboxes
  applyMailboxSelection(nextSelected)
}

async function refreshMailboxes() {
  const res = await mailboxAPI.list()
  const data = res?.data
  syncCurrentMailboxSelection(Array.isArray(data) ? data : (data?.items || []))
}

async function loadSidebarData() {
  const [mailboxResult, labelResult] = await Promise.allSettled([
    mailboxAPI.list(),
    labelAPI.list(),
  ])
  if (mailboxResult.status === 'fulfilled') {
    const mailData = mailboxResult.value.data
    syncCurrentMailboxSelection(Array.isArray(mailData) ? mailData : (mailData?.items || []))
  } else {
    console.error('Failed to load mailboxes:', mailboxResult.reason)
    ui.error($t('mailboxes.listFailed'))
  }
  if (labelResult.status === 'fulfilled') {
    const labelData = labelResult.value.data || []
    tags.value = Array.isArray(labelData) ? labelData : []
  } else {
    console.error('Failed to load labels:', labelResult.reason)
  }
}

function stopMailboxRefreshLoop() {
  if (!mailboxRefreshTimer) return
  window.clearInterval(mailboxRefreshTimer)
  mailboxRefreshTimer = null
}

function startMailboxRefreshLoop() {
  if (mailboxRefreshTimer || isManageRoute.value) return
  mailboxRefreshTimer = window.setInterval(async () => {
    try {
      await refreshMailboxes()
    } catch {}
  }, 15000)
}

function openCompose() {
  closeMobileSidebar()
  let savedState = ui.composeGlobalState
  if (!savedState) {
    try {
      const saved = localStorage.getItem('compose_draft_state')
      if (saved) savedState = JSON.parse(saved)
    } catch {}
  }

  if (savedState?.sourceKey === 'compose:new') {
    ui.composeGlobalState = {
      ...savedState,
      sourceKey: 'compose:new',
    }
  } else {
    ui.composeGlobalState = {
      draftId: null,
      sourceKey: 'compose:new',
      form: {
        mailbox_id: currentMailbox.value?.id || '',
        to: '',
        cc: '',
        bcc: '',
        subject: '',
        body_text: '',
      },
      bodyHtml: '',
      attachments: [],
      isMarkdown: false,
      showCc: false,
      showBcc: false,
      showSignatures: false,
      selectedSignature: '',
      lastInsertedSig: '',
      bodyBeforeSignature: '',
    }
    localStorage.setItem('compose_draft_state', JSON.stringify(ui.composeGlobalState))
  }
  ui.composeReply = null
  ui.composeForward = null
  ui.composeDraft = null
  ui.composeOpen = true
}

function goFolder(folder) {
  closeMobileSidebar()
  currentFolder.value = folder
  activeTagId.value = null
  activeCustomFolder.value = null
  if (router.currentRoute.value.path !== '/') router.push('/')
}

function goCustomFolder(id) {
  closeMobileSidebar()
  activeCustomFolder.value = id
  activeTagId.value = null
  currentFolder.value = null
  if (router.currentRoute.value.path !== '/') router.push('/')
}

function filterByTag(tag) {
  closeMobileSidebar()
  activeTagId.value = activeTagId.value === tag.id ? null : tag.id
  activeCustomFolder.value = null
  currentFolder.value = null
  if (router.currentRoute.value.path !== '/') router.push('/')
}

function toggleQuickFilter(key) {
  quickFilters.value[key] = !quickFilters.value[key]
}

// Navigate to a folder when requested by child components (e.g. ComposeModal after saving draft)
watch(() => ui.pendingNavFolder, (folder) => {
  if (folder) {
    goFolder(folder)
    ui.pendingNavFolder = null
  }
})

watch(() => route.query.mailbox, (mailboxId) => {
  if (isManageRoute.value) return
  if (mailboxId === 'all') {
    if (currentMailbox.value) {
      applyMailboxSelection(null, { resetView: true })
    }
    return
  }
  if (typeof mailboxId !== 'string' || !mailboxId) {
    if (!currentMailbox.value && mailboxes.value.length > 0) {
      applyMailboxSelection(mailboxes.value[0], { resetView: true })
    }
    return
  }
  const matched = mailboxes.value.find((mb) => mb.id === mailboxId)
  if (!matched || currentMailbox.value?.id === matched.id) return
  applyMailboxSelection(matched, { resetView: true })
}, { immediate: false })

function handleNavigateFolder(event) {
  const folder = event?.detail
  if (!folder) return
  goFolder(folder)
  if (ui.pendingNavFolder === folder) {
    ui.pendingNavFolder = null
  }
}

async function handleMailboxesUpdated() {
  try {
    await refreshMailboxes()
  } catch {}
}

async function logout() {
  // Drop the badge and stop polling before the session goes away, so the next
  // account that signs in on this tab never inherits the previous one's count.
  notificationStore.reset()
  await userStore.logout()
  router.push('/login')
}

onMounted(async () => {
  window.addEventListener('navigate-folder', handleNavigateFolder)
  window.addEventListener('mailboxes-updated', handleMailboxesUpdated)
  loadProStatus()
  if (isManageRoute.value) {
    ready.value = true
    sharingAPI.getPendingCount?.().then(res => {
      pendingSharingCount.value = res.data?.count ?? 0
    }).catch(() => {})
    return
  }

  try {
    await loadSidebarData()
  } catch {}
  // load pending sharing count (non-blocking)
  sharingAPI.getPendingCount?.().then(res => {
    pendingSharingCount.value = res.data?.count ?? 0
  }).catch(() => {})
  ready.value = true
  startMailboxRefreshLoop()
})

onBeforeUnmount(() => {
  window.removeEventListener('navigate-folder', handleNavigateFolder)
  window.removeEventListener('mailboxes-updated', handleMailboxesUpdated)
  stopMailboxRefreshLoop()
})

watch(() => isManageRoute.value, (isManage) => {
  if (isManage) {
    stopMailboxRefreshLoop()
    return
  }
  loadSidebarData().catch(() => {})
  loadProStatus()
  startMailboxRefreshLoop()
})

watch(() => route.fullPath, () => {
  closeMobileSidebar()
  showUserMenu.value = false
  showMailboxMenu.value = false
})
</script>
