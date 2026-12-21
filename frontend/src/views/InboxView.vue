<template>
  <div class="flex h-full min-w-0 overflow-hidden min-h-0">

    <!-- 鈹€鈹€ Mail List Panel 鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€ -->
    <div :class="['w-full min-w-0 flex-col min-h-0 md:flex md:w-96 md:border-r border-border', selectedMail ? 'hidden md:flex' : 'flex']">

      <!-- Filters（关键词搜索在顶栏）-->
      <div class="px-4 pt-3 pb-3 border-b border-border">
        <!-- 顶栏搜索命中的关键词，在列表里也能看到并单独清除 -->
        <div v-if="ui.mailSearch" class="mb-2 flex items-center gap-2 text-xs">
          <span class="inline-flex max-w-full items-center gap-1 rounded-full bg-primary/10 px-2 py-1 text-primary">
            <span class="truncate">{{ $t('inbox.keyword', { q: ui.mailSearch }) }}</span>
            <button @click="ui.clearMailSearch()" class="flex-shrink-0 hover:opacity-70" :title="$t('inbox.clearKeyword')">✕</button>
          </span>
        </div>

        <!-- Quick filters row -->
        <div class="flex flex-wrap items-center gap-2">
          <span class="text-xs text-muted-foreground">{{ $t('inbox.quickFilters') }}</span>
          <button @click="toggleHasAttachment"
                  :class="['px-2.5 py-1 text-xs border rounded-full transition-colors',
                    advAttachment === 'true' ? 'border-primary bg-primary/10 text-primary' : 'border-border text-muted-foreground hover:bg-accent hover:text-foreground']"> {{ $t('inbox.hasAttachment') }} </button>
          <button @click="toggleFlagged"
                  :class="['px-2.5 py-1 text-xs border rounded-full transition-colors',
                    advIsFlagged === 'true' ? 'border-primary bg-primary/10 text-primary' : 'border-border text-muted-foreground hover:bg-accent hover:text-foreground']"> {{ $t('inbox.starred') }} </button>
          <button @click="toggleRecent7"
                  :class="['px-2.5 py-1 text-xs border rounded-full transition-colors',
                    isRecent7Active ? 'border-primary bg-primary/10 text-primary' : 'border-border text-muted-foreground hover:bg-accent hover:text-foreground']"> {{ $t('inbox.last7Days') }} </button>
          <button @click="showAdvanced = !showAdvanced"
                  class="ml-auto inline-flex items-center gap-1 rounded-md border border-border bg-card px-2 py-1 text-xs transition-colors hover:bg-accent">
            <span>{{ $t('inbox.advanced') }}</span>
            <span v-if="advFilterCount > 0" class="inline-flex min-w-4 h-4 px-0.5 items-center justify-center rounded-full bg-primary/15 text-primary font-medium text-[10px]">{{ advFilterCount }}</span>
          </button>
        </div>
        <!-- Clear all filters -->
        <div v-if="activeFilterCount > 0" class="mt-1.5 flex justify-end">
          <button @click="clearAllFilters" class="text-xs text-muted-foreground hover:text-foreground transition-colors">
            {{ $t('inbox.clearAllFilters') }}
          </button>
        </div>
        <!-- Advanced search form -->
        <form v-if="showAdvanced" @submit.prevent="applyAdvanced" class="mt-3 rounded-lg border border-border bg-muted/20 p-3 space-y-3">
          <div class="grid grid-cols-1 md:grid-cols-2 gap-2">
            <label class="space-y-1">
              <span class="text-xs text-muted-foreground">{{ $t('common.sender') }}</span>
              <input v-model="advFrom" type="text" :placeholder="$t('inbox.addressOrNamePlaceholder')" class="w-full px-3 py-2 text-sm border border-input rounded-lg bg-background focus:outline-none focus:ring-2 focus:ring-ring" />
            </label>
            <label class="space-y-1">
              <span class="text-xs text-muted-foreground">{{ $t('common.recipient') }}</span>
              <input v-model="advTo" type="text" :placeholder="$t('common.mailboxAddress')" class="w-full px-3 py-2 text-sm border border-input rounded-lg bg-background focus:outline-none focus:ring-2 focus:ring-ring" />
            </label>
            <label class="space-y-1 md:col-span-2">
              <span class="text-xs text-muted-foreground">{{ $t('common.subject') }}</span>
              <input v-model="advSubject" type="text" :placeholder="$t('inbox.subjectKeyword')" class="w-full px-3 py-2 text-sm border border-input rounded-lg bg-background focus:outline-none focus:ring-2 focus:ring-ring" />
            </label>
            <label class="space-y-1">
              <span class="text-xs text-muted-foreground">{{ $t('inbox.attachment') }}</span>
              <select v-model="advAttachment" class="w-full px-3 py-2 text-sm border border-input rounded-lg bg-background focus:outline-none focus:ring-2 focus:ring-ring">
                <option value="">{{ $t('common.all') }}</option>
                <option value="true">{{ $t('inbox.hasAttachment') }}</option>
                <option value="false">{{ $t('inbox.noAttachment') }}</option>
              </select>
            </label>
            <label class="space-y-1">
              <span class="text-xs text-muted-foreground">{{ $t('inbox.minSize') }}</span>
              <input v-model="advMinSize" type="number" min="0" step="1" :placeholder="$t('inbox.egHundred')" class="w-full px-3 py-2 text-sm border border-input rounded-lg bg-background focus:outline-none focus:ring-2 focus:ring-ring" />
            </label>
            <label class="space-y-1">
              <span class="text-xs text-muted-foreground">{{ $t('inbox.maxSize') }}</span>
              <input v-model="advMaxSize" type="number" min="0" step="1" :placeholder="$t('inbox.egTwoThousand')" class="w-full px-3 py-2 text-sm border border-input rounded-lg bg-background focus:outline-none focus:ring-2 focus:ring-ring" />
            </label>
            <label class="space-y-1">
              <span class="text-xs text-muted-foreground">{{ $t('inbox.readState') }}</span>
              <select v-model="advIsRead" class="w-full px-3 py-2 text-sm border border-input rounded-lg bg-background focus:outline-none focus:ring-2 focus:ring-ring">
                <option value="">{{ $t('common.all') }}</option>
                <option value="true">{{ $t('inbox.read') }}</option>
                <option value="false">{{ $t('inbox.unread') }}</option>
              </select>
            </label>
            <label class="space-y-1">
              <span class="text-xs text-muted-foreground">{{ $t('inbox.flagState') }}</span>
              <select v-model="advIsFlagged" class="w-full px-3 py-2 text-sm border border-input rounded-lg bg-background focus:outline-none focus:ring-2 focus:ring-ring">
                <option value="">{{ $t('common.all') }}</option>
                <option value="true">{{ $t('inbox.flagged') }}</option>
                <option value="false">{{ $t('inbox.notFlagged') }}</option>
              </select>
            </label>
            <label class="space-y-1">
              <span class="text-xs text-muted-foreground">{{ $t('inbox.startDate') }}</span>
              <input v-model="advStartDate" type="date" class="w-full px-3 py-2 text-sm border border-input rounded-lg bg-background focus:outline-none focus:ring-2 focus:ring-ring" />
            </label>
            <label class="space-y-1">
              <span class="text-xs text-muted-foreground">{{ $t('inbox.endDate') }}</span>
              <input v-model="advEndDate" type="date" class="w-full px-3 py-2 text-sm border border-input rounded-lg bg-background focus:outline-none focus:ring-2 focus:ring-ring" />
            </label>
          </div>
          <div class="flex items-center justify-between gap-2">
            <div class="text-xs text-muted-foreground">{{ $t('inbox.filterHint') }}</div>
            <div class="flex items-center gap-2">
              <button type="button" @click="clearAdvanced" class="px-3 py-1.5 text-xs border border-border rounded-md hover:bg-accent transition-colors">{{ $t('inbox.clearAdvanced') }}</button>
              <button type="submit" class="px-3 py-1.5 text-xs rounded-md bg-primary text-primary-foreground hover:opacity-90 transition-opacity">{{ $t('inbox.applyFilters') }}</button>
            </div>
          </div>
        </form>
      </div>

      <!-- List header -->
      <div class="border-b border-border p-3 md:p-4">
        <div class="flex items-center justify-between">
          <div class="flex items-center gap-2 md:gap-3">
            <div ref="selectMenuRef" class="relative items-center hidden md:flex">
              <label class="relative flex items-center cursor-pointer">
                <input type="checkbox" class="peer sr-only" @change="e => e.target.checked ? selectAll() : clearSelection()" :checked="selected.length > 0 && selected.length === displayMails.length">
                <div class="w-4 h-4 border-2 border-muted-foreground/50 rounded flex items-center justify-center transition-colors peer-checked:bg-primary peer-checked:border-primary peer-indeterminate:bg-primary peer-indeterminate:border-primary">
                  <svg v-if="selected.length > 0 && selected.length === displayMails.length" class="w-2.5 h-2.5 text-primary-foreground" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="3" stroke-linecap="round" stroke-linejoin="round"><path d="M5 13l4 4L19 7"/></svg>
                </div>
              </label>
              <button class="ml-1 p-0.5 hover:bg-accent rounded" :title="$t('common.select')" @click.stop="showSelectMenu = !showSelectMenu">
                <svg class="w-3 h-3 text-muted-foreground" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M19 9l-7 7-7-7"></path></svg>
              </button>
              <div v-if="showSelectMenu" class="absolute z-50 top-full left-0 mt-2 w-32 rounded-md border border-border bg-popover p-1 shadow-lg" @click.stop>
                <button @click="selectAll(); showSelectMenu = false" class="w-full text-left rounded px-3 py-2 text-sm hover:bg-accent transition-colors">{{ $t('inbox.selectAll') }}</button>
                <button @click="clearSelection(); showSelectMenu = false" class="w-full text-left rounded px-3 py-2 text-sm hover:bg-accent transition-colors">{{ $t('inbox.selectNone') }}</button>
                <button v-if="!isSentOrDrafts" @click="selectByRead(true); showSelectMenu = false" class="w-full text-left rounded px-3 py-2 text-sm hover:bg-accent transition-colors">{{ $t('inbox.readOnly') }}</button>
                <button v-if="!isSentOrDrafts" @click="selectByRead(false); showSelectMenu = false" class="w-full text-left rounded px-3 py-2 text-sm hover:bg-accent transition-colors">{{ $t('inbox.unreadOnly') }}</button>
              </div>
            </div>
            <h1 class="text-lg md:text-xl font-semibold whitespace-nowrap">{{ activeTagId ? $t('nav.mail') : folderLabel }}</h1>
            <button @click="refresh" class="p-1.5 hover:bg-accent rounded-md transition-colors" :title="$t('common.refresh')">
              <svg :class="['w-4 h-4 transition-colors', (loading || refreshing) ? 'animate-spin text-primary' : 'text-muted-foreground']"
                   fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                <path d="M21 2v6h-6"/><path d="M3 12a9 9 0 0 1 15-6.7L21 8"/>
                <path d="M3 22v-6h6"/><path d="M21 12a9 9 0 0 1-15 6.7L3 16"/>
              </svg>
            </button>
            <button @click="exportMails" :disabled="exporting"
                    class="p-1.5 hover:bg-accent rounded-md transition-colors" :title="$t('inbox.exportZip')">
              <svg :class="['w-4 h-4', exporting ? 'animate-pulse text-primary' : 'text-muted-foreground']"
                   fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                <path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><polyline points="7 10 12 15 17 10"/><line x1="12" y1="15" x2="12" y2="3"/>
              </svg>
            </button>
            <button @click="$refs.importInput.click()" :disabled="importing"
                    class="p-1.5 hover:bg-accent rounded-md transition-colors" :title="$t('inbox.importMail')">
              <svg :class="['w-4 h-4', importing ? 'animate-pulse text-primary' : 'text-muted-foreground']"
                   fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                <path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><polyline points="17 8 12 3 7 8"/><line x1="12" y1="3" x2="12" y2="15"/>
              </svg>
            </button>
            <input ref="importInput" type="file" accept=".eml,.mbox" class="hidden" @change="importMails" />
          </div>
          <!-- All / Unread tabs (hide for drafts/sent) -->
          <div v-if="!isSentOrDrafts" class="flex gap-2">
            <button @click="unreadOnly = false"
                    :class="['px-3 py-1 text-sm border border-border rounded-md transition-colors', !unreadOnly ? 'bg-accent' : 'hover:bg-accent']">{{ $t('common.all') }}</button>
            <button @click="unreadOnly = true"
                    :class="['px-3 py-1 text-sm border border-border rounded-md transition-colors', unreadOnly ? 'bg-accent' : 'hover:bg-accent']">{{ $t('inbox.unread') }}</button>
          </div>
        </div>

        <!-- Batch operations bar -->
        <div v-if="selected.length > 0" class="mt-3 flex items-center gap-2 text-sm">
          <span class="text-muted-foreground">{{ $t('inbox.selectedCount', { n: selected.length }) }}</span>
          <div class="flex gap-1">
            <button v-if="!isSentOrDrafts && !isTrash" @click="batchMarkRead(true)" class="px-2 py-1 hover:bg-accent rounded text-muted-foreground" :title="$t('inbox.markRead')">
              <svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2"><path d="M3 19v-8.93a2 2 0 01.89-1.664l7-4.666a2 2 0 012.22 0l7 4.666A2 2 0 0121 10.07V19M3 19a2 2 0 002 2h14a2 2 0 002-2M3 19l6.75-4.5M21 19l-6.75-4.5M3 10l6.75 4.5M21 10l-6.75 4.5m0 0l-1.14.76a2 2 0 01-2.22 0l-1.14-.76" stroke-linecap="round" stroke-linejoin="round"/></svg>
            </button>
            <!-- trash 时显示“恢复”，其他显示“归档” -->
            <button v-if="!isSentOrDrafts" @click="isTrash ? batchRestore() : batchArchive()" class="px-2 py-1 hover:bg-accent rounded text-muted-foreground inline-flex items-center gap-1" :title="isTrash ? $t('inbox.moveToInbox') : $t('rules.folderArchive')">
              <svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2"><path d="M5 8h14M5 8a2 2 0 110-4h14a2 2 0 110 4M5 8v10a2 2 0 002 2h10a2 2 0 002-2V8m-9 4h4" stroke-linecap="round" stroke-linejoin="round"/></svg>
              <span v-if="isTrash">{{ $t('inbox.moveToInbox') }}</span>
            </button>
            <div class="relative">
              <button @click="batchDelete" class="peer px-2 py-1 hover:bg-accent rounded text-red-500 transition-colors inline-flex items-center gap-1" :title="isPermanentDeleteFolder ? $t('inbox.deleteForever') : $t('common.delete')">
                <svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2"><path d="M19 7l-.867 12.142A2 2 0 0116.138 21H7.862a2 2 0 01-1.995-1.858L5 7m5 4v6m4-6v6m1-10V4a1 1 0 00-1-1h-4a1 1 0 00-1 1v3M4 7h16" stroke-linecap="round" stroke-linejoin="round"/></svg>
                <span v-if="isPermanentDeleteFolder">{{ $t('inbox.deleteForever') }}</span>
              </button>
              <span class="absolute -bottom-8 left-1/2 -translate-x-1/2 px-2 py-1 text-xs bg-popover text-popover-foreground border border-border rounded shadow-md whitespace-nowrap opacity-0 peer-hover:opacity-100 transition-opacity pointer-events-none z-50">{{ isPermanentDeleteFolder ? $t('inbox.deleteForever') : $t('common.delete') }}</span>
            </div>
          </div>
        </div>
      </div>

      <!-- Mail list -->
      <div ref="mailListRef" class="flex-1 overflow-y-auto" @scroll="onListScroll">
        <!-- Skeleton loading -->
        <div v-if="loading && mails.length === 0" class="divide-y divide-border">
          <div v-for="i in 8" :key="'sk-'+i" class="px-3 py-3 md:p-4">
            <div class="flex items-start gap-3">
              <div class="w-10 h-10 rounded-full skeleton flex-shrink-0"></div>
              <div class="flex-1 min-w-0 space-y-2">
                <div class="flex items-center justify-between gap-2">
                  <div class="skeleton h-4 w-24 rounded"></div>
                  <div class="skeleton h-3 w-16 rounded"></div>
                </div>
                <div class="skeleton h-4 w-3/4 rounded"></div>
                <div class="skeleton h-3 w-full rounded"></div>
              </div>
            </div>
          </div>
        </div>

        <!-- Empty -->
        <div v-else-if="displayMails.length === 0" class="flex items-center justify-center h-32">
          <div class="text-muted-foreground">{{ $t('inbox.empty') }}</div>
        </div>

        <!-- List -->
        <div v-else class="divide-y divide-border">
          <div v-for="mail in displayMails" :key="mail.id"
               class="relative group"
               @mouseenter="hoveredId = mail.id"
               @mouseleave="hoveredId = null">
            <div @click="openMail(mail.id)"
                 :class="['w-full px-3 py-3 md:p-4 text-left transition-colors cursor-pointer',
                   selectedMailId === mail.id ? 'bg-primary/15 border-l-2 border-l-primary' : 'hover:bg-accent/50',
                   !mail.isRead ? 'bg-muted/30' : '']">
              <div class="flex items-start gap-3">
                <!-- Checkbox (visible on hover or when any selected) -->
                <div :class="['items-center pt-1 w-5 flex-shrink-0 hidden md:flex',
                               {'!flex': selected.length > 0}]">
                  <label :class="['relative flex items-center cursor-pointer transition-opacity duration-150',
                                  selected.includes(mail.id) ? 'opacity-100' : 'opacity-0 group-hover:opacity-100']"
                         @click.stop>
                    <input type="checkbox" :checked="selected.includes(mail.id)"
                           @change="toggleSelect(mail.id)" class="peer sr-only" />
                    <div class="w-4 h-4 border-2 border-muted-foreground/50 rounded flex items-center justify-center transition-colors peer-checked:bg-primary peer-checked:border-primary">
                      <svg v-if="selected.includes(mail.id)" class="w-3 h-3 text-primary-foreground" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                        <path stroke-linecap="round" stroke-linejoin="round" stroke-width="3" d="M5 13l4 4L19 7"/>
                      </svg>
                    </div>
                  </label>
                </div>

                <div class="flex-1 min-w-0">
                  <!-- From + date + actions -->
                  <div class="flex items-center justify-between mb-1 gap-2">
                    <div class="flex items-center gap-2 min-w-0 flex-1 overflow-hidden">
                      <span class="font-semibold text-sm truncate max-w-[140px] md:max-w-[180px]"
                            :title="currentFolder === 'drafts' ? (mail.toAddress || $t('inbox.unknownRecipient')) : (isSentOrDrafts ? (mail.toAddress || $t('inbox.unknownRecipient')) : (mail.fromAddress || $t('inbox.unknownSender')))">
                        {{ currentFolder === 'drafts' ? (mail.toAddress || $t('inbox.unknownRecipient')) : (isSentOrDrafts ? (mail.toAddress || $t('inbox.unknownRecipient')) : senderName(mail)) }}
                      </span>
                      <span v-if="!mail.isRead && !isSentOrDrafts" class="w-2 h-2 rounded-full bg-primary flex-shrink-0"></span>
                      <!-- Spam risk badge -->
                      <span v-if="!isSentOrDrafts && mail.spamScore >= 50" class="flex-shrink-0"
                            :title="$t('inbox.riskScore', { score: mail.spamScore })">
                        <svg :class="['w-3.5 h-3.5', mail.spamScore >= 80 ? 'text-red-500' : 'text-amber-500']" fill="currentColor" viewBox="0 0 24 24">
                          <path d="M12 9v4m0 4h.01M3.27 19h17.46c1.53 0 2.5-1.66 1.73-3L13.73 4.27c-.77-1.33-2.69-1.33-3.46 0L1.54 16c-.77 1.34.2 3 1.73 3z"/>
                        </svg>
                      </span>
                      <!-- Sent status badges -->
                      <span v-if="isSentOrDrafts && mail.status === 'queued'"
                            class="inline-flex items-center gap-1 px-1.5 py-0.5 text-[10px] font-medium rounded-full bg-violet-100 text-violet-700 dark:bg-violet-900/40 dark:text-violet-300 flex-shrink-0">
                        <svg class="w-3 h-3 animate-spin" fill="none" viewBox="0 0 24 24">
                          <circle class="opacity-25" cx="12" cy="12" r="10" stroke="currentColor" stroke-width="4"/>
                          <path class="opacity-75" fill="currentColor" d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4z"/>
                        </svg>
                        {{ $t('inbox.sending') }}
                      </span>
                      <span v-if="isSentOrDrafts && mail.status === 'scheduled'"
                            class="inline-flex items-center gap-1 px-1.5 py-0.5 text-[10px] font-medium rounded-full bg-amber-100 text-amber-700 dark:bg-amber-900/40 dark:text-amber-300 flex-shrink-0">
                        {{ $t('inbox.scheduled') }}
                      </span>
                      <span v-if="isSentOrDrafts && mail.status === 'failed'"
                            class="inline-flex items-center gap-1 px-1.5 py-0.5 text-[10px] font-medium rounded-full bg-red-100 text-red-700 dark:bg-red-900/40 dark:text-red-300 flex-shrink-0">
                        {{ $t('inbox.sendFailedBadge') }}
                      </span>
                      <!-- Pending delete -->
                      <!-- Pending delete -->
                      <span v-if="mail.status === 'pending_delete'"
                            class="inline-flex items-center gap-1 px-1.5 py-0.5 text-[10px] font-medium rounded-full bg-orange-100 text-orange-700 dark:bg-orange-900/40 dark:text-orange-300 flex-shrink-0"
                            :title="$t('inbox.markPending')">
                        <svg class="w-3 h-3" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2.5">
                          <circle cx="12" cy="12" r="10"/><polyline points="12 6 12 12 16 14"/>
                        </svg>
                        {{ $t('inbox.markPending') }}
                      </span>
                      <span v-if="mail.snoozedUntil && currentFolder === 'snoozed'"
                            class="inline-flex items-center gap-1 px-1.5 py-0.5 text-[10px] font-medium rounded-full bg-purple-100 text-purple-700 dark:bg-purple-900/40 dark:text-purple-300 flex-shrink-0">
                        {{ $t('inbox.snoozedAt', { time: formatSnoozeTime(mail.snoozedUntil) }) }}
                      </span>
                    </div>
                    <!-- Date & hover actions -->
                    <div class="flex-shrink-0 relative h-7 flex items-center md:w-[120px] justify-end">
                      <span class="text-xs text-muted-foreground transition-opacity duration-150 md:group-hover:opacity-0 md:group-hover:invisible">
                        {{ formatTime(mailTime(mail)) }}
                      </span>
                      <!-- Hover action buttons -->
                      <div class="absolute right-0 top-0 hidden md:flex items-center gap-0.5 h-full transition-opacity duration-150 opacity-0 pointer-events-none group-hover:opacity-100 group-hover:pointer-events-auto"
                           @click.stop>
                        <div class="relative" v-if="isSentOrDrafts">
                          <button @click.stop="deleteSingle(mail.id)" class="peer p-1.5 hover:bg-accent rounded transition-colors">
                            <svg class="w-4 h-4 text-muted-foreground" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2"><path d="M19 7l-.867 12.142A2 2 0 0116.138 21H7.862a2 2 0 01-1.995-1.858L5 7m5 4v6m4-6v6m1-10V4a1 1 0 00-1-1h-4a1 1 0 00-1 1v3M4 7h16" stroke-linecap="round" stroke-linejoin="round"/></svg>
                          </button>
                          <span class="absolute -bottom-8 left-1/2 -translate-x-1/2 px-2 py-1 text-xs bg-popover text-popover-foreground border border-border rounded shadow-md whitespace-nowrap opacity-0 peer-hover:opacity-100 transition-opacity pointer-events-none z-50">{{ $t('common.delete') }}</span>
                        </div>
                        <template v-else>
                          <!-- trash: 绉诲洖鏀朵欢绠?| 鍏朵粬: 褰掓。 -->
                          <template v-if="isTrash">
                            <div class="relative">
                              <button @click.stop="restoreSingle(mail)" class="peer p-1.5 hover:bg-accent rounded transition-colors">
                                <svg class="w-4 h-4 text-muted-foreground" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2">
                                  <path d="M3 12h11m0 0-4-4m4 4-4 4M21 5v14" stroke-linecap="round" stroke-linejoin="round"/>
                                </svg>
                              </button>
                              <span class="absolute -bottom-8 left-1/2 -translate-x-1/2 px-2 py-1 text-xs bg-popover text-popover-foreground border border-border rounded shadow-md whitespace-nowrap opacity-0 peer-hover:opacity-100 transition-opacity pointer-events-none z-50">{{ $t('common.restore') }}</span>
                            </div>
                            <div class="relative">
                              <button @click.stop="deleteSingle(mail.id)" class="peer p-1.5 hover:bg-accent rounded transition-colors">
                                <svg class="w-4 h-4 text-red-500" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2"><path d="M19 7l-.867 12.142A2 2 0 0116.138 21H7.862a2 2 0 01-1.995-1.858L5 7m5 4v6m4-6v6m1-10V4a1 1 0 00-1-1h-4a1 1 0 00-1 1v3M4 7h16" stroke-linecap="round" stroke-linejoin="round"/></svg>
                              </button>
                              <span class="absolute -bottom-8 left-1/2 -translate-x-1/2 px-2 py-1 text-xs bg-popover text-popover-foreground border border-border rounded shadow-md whitespace-nowrap opacity-0 peer-hover:opacity-100 transition-opacity pointer-events-none z-50">{{ $t('inbox.deleteForever') }}</span>
                            </div>
                          </template>
                          <template v-else>
                            <div class="relative">
                              <button @click.stop="archiveSingle(mail)" class="peer p-1.5 hover:bg-accent rounded transition-colors">
                                <svg class="w-4 h-4 text-muted-foreground" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2"><path d="M5 8h14M5 8a2 2 0 110-4h14a2 2 0 110 4M5 8v10a2 2 0 002 2h10a2 2 0 002-2V8m-9 4h4" stroke-linecap="round" stroke-linejoin="round"/></svg>
                              </button>
                              <span class="absolute -bottom-8 left-1/2 -translate-x-1/2 px-2 py-1 text-xs bg-popover text-popover-foreground border border-border rounded shadow-md whitespace-nowrap opacity-0 peer-hover:opacity-100 transition-opacity pointer-events-none z-50">{{ mail.status === 'archived' ? $t('common.restore') : $t('rules.folderArchive') }}</span>
                            </div>
                            <div class="relative">
                              <button @click.stop="deleteSingle(mail.id)" class="peer p-1.5 hover:bg-accent rounded transition-colors">
                                <svg class="w-4 h-4 text-muted-foreground" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2"><path d="M19 7l-.867 12.142A2 2 0 0116.138 21H7.862a2 2 0 01-1.995-1.858L5 7m5 4v6m4-6v6m1-10V4a1 1 0 00-1-1h-4a1 1 0 00-1 1v3M4 7h16" stroke-linecap="round" stroke-linejoin="round"/></svg>
                              </button>
                              <span class="absolute -bottom-8 left-1/2 -translate-x-1/2 px-2 py-1 text-xs bg-popover text-popover-foreground border border-border rounded shadow-md whitespace-nowrap opacity-0 peer-hover:opacity-100 transition-opacity pointer-events-none z-50">{{ $t('common.delete') }}</span>
                            </div>
                            <div class="relative">
                              <button @click.stop="toggleReadSingle(mail)" class="peer p-1.5 hover:bg-accent rounded transition-colors">
                                <svg v-if="mail.isRead" class="w-4 h-4 text-muted-foreground" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2"><path d="M3 19v-8.93a2 2 0 01.89-1.664l7-4.666a2 2 0 012.22 0l7 4.666A2 2 0 0121 10.07V19M3 19a2 2 0 002 2h14a2 2 0 002-2M3 19l6.75-4.5M21 19l-6.75-4.5M3 10l6.75 4.5M21 10l-6.75 4.5m0 0l-1.14.76a2 2 0 01-2.22 0l-1.14-.76" stroke-linecap="round" stroke-linejoin="round"/></svg>
                                <svg v-else class="w-4 h-4 text-muted-foreground" fill="currentColor" viewBox="0 0 24 24"><path d="M3 19V10.07a2 2 0 01.89-1.664l7-4.666a2 2 0 012.22 0l7 4.666A2 2 0 0121 10.07V19a2 2 0 01-2 2H5a2 2 0 01-2-2z"/></svg>
                              </button>
                              <span class="absolute -bottom-8 left-1/2 -translate-x-1/2 px-2 py-1 text-xs bg-popover text-popover-foreground border border-border rounded shadow-md whitespace-nowrap opacity-0 peer-hover:opacity-100 transition-opacity pointer-events-none z-50">{{ mail.isRead ? $t('inbox.markUnread') : $t('inbox.markRead') }}</span>
                            </div>
                            <div class="relative">
                              <button @click.stop="toggleFlagSingle(mail)" class="peer p-1.5 hover:bg-accent rounded transition-colors">
                                <svg :class="['w-4 h-4', mail.isFlagged ? 'text-orange-500' : 'text-muted-foreground']"
                                     :fill="mail.isFlagged ? 'currentColor' : 'none'" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2">
                                  <path d="M3 21v-4m0 0V5a2 2 0 012-2h6.5l1 1H21l-3 6 3 6h-8.5l-1-1H5a2 2 0 00-2 2zm9-13.5V9" stroke-linecap="round" stroke-linejoin="round"/>
                                </svg>
                              </button>
                              <span class="absolute -bottom-8 left-1/2 -translate-x-1/2 px-2 py-1 text-xs bg-popover text-popover-foreground border border-border rounded shadow-md whitespace-nowrap opacity-0 peer-hover:opacity-100 transition-opacity pointer-events-none z-50">{{ mail.isFlagged ? $t('inbox.unstar') : $t('inbox.star') }}</span>
                            </div>
                          </template>
                        </template>
                      </div>
                    </div>
                  </div>

                  <!-- Subject / Preview (row 2) -->
                  <div class="text-sm font-medium mb-1 truncate flex items-center gap-1.5">
                    <span class="truncate">{{ currentFolder === 'drafts' ? (mail.subject || $t('common.noSubject')) : (mail.subject || $t('common.noSubject')) }}</span>
                    <span v-if="(mail.threadCount || 1) > 1"
                          class="flex-shrink-0 inline-flex items-center justify-center min-w-[18px] h-[18px] px-1 rounded-full bg-muted text-muted-foreground text-[11px] font-semibold leading-none"
                          :title="$t('inbox.threadCount', { n: mail.threadCount })">
                      {{ mail.threadCount }}
                    </span>
                  </div>

                  <!-- Preview / Recipient (row 3) + attachment icon + flag icon -->
                  <div class="flex items-center justify-between">
                    <div class="text-sm text-muted-foreground flex-1"
                         :class="currentFolder === 'drafts' ? 'line-clamp-2 whitespace-pre-line' : 'line-clamp-1'">
                      {{ currentFolder === 'drafts' ? (mail.preview || mail.bodyText?.slice(0, 100) || $t('inbox.noContent')) : (mail.preview || mail.bodyText?.slice(0, 100) || $t('inbox.noContent')) }}
                    </div>
                    <div class="flex items-center gap-2 flex-shrink-0 ml-2">
                      <svg v-if="mail.hasAttachments" class="w-4 h-4 text-muted-foreground" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2"><path d="M21.44 11.05 12.25 20.24a6 6 0 0 1-8.49-8.49l9.19-9.19a4 4 0 1 1 5.66 5.66l-9.2 9.2a2 2 0 1 1-2.83-2.83l8.49-8.48" stroke-linecap="round" stroke-linejoin="round"/></svg>
                      <svg v-if="mail.isFlagged" :class="[{'md:hidden': hoveredId === mail.id}, 'w-4 h-4 text-orange-500']"
                           fill="currentColor" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2">
                        <path d="M3 21v-4m0 0V5a2 2 0 012-2h6.5l1 1H21l-3 6 3 6h-8.5l-1-1H5a2 2 0 00-2 2zm9-13.5V9" stroke-linecap="round" stroke-linejoin="round"/>
                      </svg>
                    </div>
                  </div>
                </div>
              </div>
            </div>
          </div>
        </div>

        <!-- Load more indicator -->
        <div v-if="loadingMore" class="flex items-center justify-center py-4">
          <svg class="animate-spin h-5 w-5 text-muted-foreground mr-2" fill="none" viewBox="0 0 24 24">
            <circle class="opacity-25" cx="12" cy="12" r="10" stroke="currentColor" stroke-width="4"/>
            <path class="opacity-75" fill="currentColor" d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4z"/>
          </svg>
          <span class="text-sm text-muted-foreground">{{ $t('inbox.loadMore') }}</span>
        </div>
        <div v-else-if="!hasMore && displayMails.length > 0" class="flex items-center justify-center py-3">
          <span class="text-xs text-muted-foreground">{{ $t('inbox.allLoaded') }}</span>
        </div>
      </div>
    </div>

    <!-- 鈹€鈹€ Mail Detail Panel 鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€ -->
    <div :class="['flex-1 min-w-0 md:border-l border-border bg-card flex flex-col min-h-0', selectedMail ? '' : 'hidden md:flex']">

      <div v-if="!selectedMail || ui.composeOpen" class="flex h-full flex-col items-center justify-center gap-3 text-muted-foreground">
        <svg class="h-16 w-16 text-muted-foreground/60" fill="none" viewBox="0 0 24 24" stroke="currentColor">
          <path stroke-linecap="round" stroke-linejoin="round" stroke-width="1.5" d="M3 8l7.89 5.26a2 2 0 002.22 0L21 8M5 19h14a2 2 0 002-2V7a2 2 0 00-2-2H5a2 2 0 00-2 2v10a2 2 0 002 2z"/>
        </svg>
        <p class="text-[15px]">{{ $t('inbox.selectMail') }}</p>
      </div>

      <!-- Mail detail -->
      <template v-else>
        <div class="border-b border-border p-2 md:p-3 flex items-center justify-between flex-wrap gap-1 md:gap-2">
          <div class="flex items-center gap-1 flex-wrap">
            <template v-if="isSentOrDrafts">
              <div class="relative group" v-if="isDrafts">
                <button @click="editDraft" class="p-1.5 md:p-2 hover:bg-accent rounded-md transition-colors">
                  <svg class="w-5 h-5" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 20h9"/><path d="M16.5 3.5a2.121 2.121 0 0 1 3 3L7 19l-4 1 1-4L16.5 3.5z"/></svg>
                </button>
              </div>
              <div class="relative group">
                <button @click="deleteSingle(selectedMailId)" class="p-1.5 md:p-2 hover:bg-accent rounded-md transition-colors text-destructive">
                  <svg class="w-5 h-5" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2"><path d="M19 7l-.867 12.142A2 2 0 0116.138 21H7.862a2 2 0 01-1.995-1.858L5 7m5 4v6m4-6v6m1-10V4a1 1 0 00-1-1h-4a1 1 0 00-1 1v3M4 7h16" stroke-linecap="round" stroke-linejoin="round"/></svg>
                </button>
              </div>
            </template>
            <template v-else-if="isTrash">
              <div class="relative group">
                <button @click="restoreSingle(selectedMail)" class="p-1.5 md:p-2 hover:bg-accent rounded-md transition-colors inline-flex items-center gap-1.5" :title="$t('inbox.moveToInbox')">
                  <svg class="w-5 h-5" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2">
                    <path d="M3 12h11m0 0-4-4m4 4-4 4M21 5v14" stroke-linecap="round" stroke-linejoin="round"/>
                  </svg>
                  <span class="hidden md:inline text-sm">{{ $t('inbox.moveToInbox') }}</span>
                </button>
              </div>
              <div class="relative group">
                <button @click="confirmDelete" class="p-1.5 md:p-2 hover:bg-accent rounded-md transition-colors text-destructive inline-flex items-center gap-1.5" :title="$t('inbox.deleteForever')">
                  <svg class="w-5 h-5" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M19 7l-.867 12.142A2 2 0 0116.138 21H7.862a2 2 0 01-1.995-1.858L5 7m5 4v6m4-6v6m1-10V4a1 1 0 0 0-1-1h-4a1 1 0 0 0-1 1v3M4 7h16"></path></svg>
                  <span class="hidden md:inline text-sm">{{ $t('inbox.deleteForever') }}</span>
                </button>
              </div>
            </template>
            <template v-else>
              <div class="relative group">
                <button @click="handleSnoozeClick" class="p-1.5 md:p-2 hover:bg-accent rounded-md transition-colors"><svg class="w-5 h-5" fill="none" stroke="currentColor" viewBox="0 0 24 24"><circle cx="12" cy="12" r="9"></circle><polyline points="12 7 12 12 15 14"></polyline></svg></button>
              </div>
              <div class="relative group">
                <button @click="archiveDetail" class="p-1.5 md:p-2 hover:bg-accent rounded-md transition-colors inline-flex items-center gap-1.5" :title="$t('rules.folderArchive')"><svg class="w-5 h-5" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M5 8h14M5 8a2 2 0 110-4h14a2 2 0 110 4M5 8v10a2 2 0 002 2h10a2 2 0 002-2V8m-9 4h4"></path></svg></button>
              </div>
              <div class="relative group">
                <button @click="deleteSingle(selectedMailId)" class="p-1.5 md:p-2 hover:bg-accent rounded-md transition-colors text-destructive inline-flex items-center gap-1.5" :title="$t('common.delete')"><svg class="w-5 h-5" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M19 7l-.867 12.142A2 2 0 0116.138 21H7.862a2 2 0 01-1.995-1.858L5 7m5 4v6m4-6v6m1-10V4a1 1 0 0 0-1-1h-4a1 1 0 0 0-1 1v3M4 7h16"></path></svg></button>
              </div>
              <div class="w-px h-5 bg-border mx-1 hidden md:block"></div>
              <div ref="folderPopoverRef" class="relative group">
                <button @click.stop="toggleFolderPopover" class="p-1.5 md:p-2 hover:bg-accent rounded-md transition-colors">
                  <svg class="w-5 h-5" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M3 7a2 2 0 0 1 2-2h5l2 2h7a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/></svg>
                </button>
                <span class="absolute -bottom-8 left-1/2 -translate-x-1/2 px-2 py-1 text-xs bg-popover text-popover-foreground border border-border rounded shadow-md whitespace-nowrap opacity-0 group-hover:opacity-100 transition-opacity pointer-events-none z-50">{{ $t('rules.actionMoveFolder') }}</span>
              </div>
              <div class="relative group">
                <button @click="toggleJunkDetail" class="p-1.5 md:p-2 hover:bg-accent rounded-md transition-colors" :title="selectedMail.isJunk ? $t('inbox.unmark') : $t('inbox.markSpam')">
                  <svg class="w-5 h-5" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><line x1="6.64" y1="6.64" x2="17.36" y2="17.36"/></svg>
                </button>
                <span class="absolute -bottom-8 left-1/2 -translate-x-1/2 px-2 py-1 text-xs bg-popover text-popover-foreground border border-border rounded shadow-md whitespace-nowrap opacity-0 group-hover:opacity-100 transition-opacity pointer-events-none z-50">{{ selectedMail.isJunk ? $t('inbox.unmark') : $t('inbox.markSpam') }}</span>
              </div>
              <div class="relative group">
                <button @click="toggleFlagDetail" class="p-1.5 md:p-2 hover:bg-accent rounded-md transition-colors" :class="selectedMail.isFlagged ? 'text-amber-500' : ''"><svg class="w-5 h-5" :fill="selectedMail.isFlagged ? 'currentColor' : 'none'" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2"><polygon points="12 2 15.09 8.26 22 9.27 17 14.14 18.18 21.02 12 17.77 5.82 21.02 7 14.14 2 9.27 8.91 8.26 12 2"></polygon></svg></button>
                <span class="absolute -bottom-8 left-1/2 -translate-x-1/2 px-2 py-1 text-xs bg-popover text-popover-foreground border border-border rounded shadow-md whitespace-nowrap opacity-0 group-hover:opacity-100 transition-opacity pointer-events-none z-50">
                  {{ selectedMail.isFlagged ? $t('inbox.unstar') : $t('inbox.star') }}
                </span>
              </div>
              <div class="relative group">
                <button @click="toggleReadDetail" class="p-1.5 md:p-2 hover:bg-accent rounded-md transition-colors">
                  <svg v-if="selectedMail.isRead" class="w-5 h-5" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M3 19v-8.93a2 2 0 01.89-1.664l7-4.666a2 2 0 012.22 0l7 4.666A2 2 0 0121 10.07V19M3 19a2 2 0 002 2h14a2 2 0 002-2M3 19l6.75-4.5M21 19l-6.75-4.5M3 10l6.75 4.5M21 10l-6.75 4.5m0 0l-1.14.76a2 2 0 01-2.22 0l-1.14-.76"></path></svg>
                  <svg v-else class="w-5 h-5" fill="currentColor" viewBox="0 0 24 24"><path d="M3 19V10.07a2 2 0 01.89-1.664l7-4.666a2 2 0 012.22 0l7 4.666A2 2 0 0121 10.07V19a2 2 0 01-2 2H5a2 2 0 01-2-2z"/></svg>
                </button>
                <span class="absolute -bottom-8 left-1/2 -translate-x-1/2 px-2 py-1 text-xs bg-popover text-popover-foreground border border-border rounded shadow-md whitespace-nowrap opacity-0 group-hover:opacity-100 transition-opacity pointer-events-none z-50">
                  {{ selectedMail.isRead ? $t('inbox.markUnread') : $t('inbox.markRead') }}
                </span>
              </div>
              <div class="w-px h-5 bg-border mx-1 hidden md:block"></div>
              <div ref="moreMenuRef" class="relative group">
                <button @click.stop="showMoreMenu = !showMoreMenu" class="p-1.5 md:p-2 hover:bg-accent rounded-md transition-colors">
                  <svg class="w-5 h-5" fill="currentColor" viewBox="0 0 24 24"><circle cx="5" cy="12" r="2"/><circle cx="12" cy="12" r="2"/><circle cx="19" cy="12" r="2"/></svg>
                </button>
                <span class="absolute -bottom-8 left-1/2 -translate-x-1/2 px-2 py-1 text-xs bg-popover text-popover-foreground border border-border rounded shadow-md whitespace-nowrap opacity-0 group-hover:opacity-100 transition-opacity pointer-events-none z-50">{{ $t('inbox.more') }}</span>
                <div v-if="showMoreMenu" class="absolute z-50 top-full right-0 mt-2 w-56 rounded-md border border-border bg-popover p-1 shadow-lg" @click.stop>
                  <!-- 添加标签 -->
                  <div class="relative">
                    <button @click.stop="showTagDropdown = !showTagDropdown" class="w-full flex items-center gap-2 rounded px-3 py-2 text-sm text-left hover:bg-accent transition-colors">
                      <svg class="w-4 h-4 text-muted-foreground" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M20.59 13.41 12 22l-10-10V2h10l8.59 8.59a2 2 0 0 1 0 2.82z"/><circle cx="7" cy="7" r="1.5"/></svg>
                      <span class="flex-1">{{ $t('inbox.addLabel') }}</span>
                      <svg class="w-3 h-3 text-muted-foreground" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2.5"><path d="M9 18l6-6-6-6" stroke-linecap="round" stroke-linejoin="round"/></svg>
                    </button>
                    <div v-if="showTagDropdown" class="absolute z-50 top-full right-0 mt-1 w-52 rounded-md border border-border bg-popover p-1 shadow-lg" @click.stop>
                      <div v-if="allTags.length === 0" class="px-3 py-2 text-sm text-muted-foreground">{{ $t('inbox.noTags') }}</div>
                      <button v-for="label in allTags" :key="label.id" @click="toggleDetailTag(label)" class="w-full flex items-center gap-2 rounded px-3 py-2 text-sm text-left hover:bg-accent transition-colors">
                        <span class="w-4 h-4 border border-border rounded flex items-center justify-center flex-shrink-0">
                          <svg v-if="hasDetailTag(label.id)" class="w-3 h-3" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="3" stroke-linecap="round" stroke-linejoin="round"><path d="M5 13l4 4L19 7"/></svg>
                        </span>
                        <span class="w-2.5 h-2.5 rounded-full flex-shrink-0" :style="{ backgroundColor: label.color || '#888' }"></span>
                        <span class="truncate">{{ label.name }}</span>
                      </button>
                    </div>
                  </div>
                  <!-- 加入白名单 -->
                  <button @click="addSenderToWhitelist" class="w-full flex items-center gap-2 rounded px-3 py-2 text-sm text-left hover:bg-accent transition-colors">
                    <svg class="w-4 h-4 text-muted-foreground" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z"/><path d="M9 12l2 2 4-4"/></svg>
                    <span>{{ $t('inbox.addToWhitelist') }}</span>
                  </button>
                  <div class="h-px bg-border my-1"></div>
                  <button @click="viewRaw" class="w-full flex items-center gap-2 rounded px-3 py-2 text-sm text-left hover:bg-accent transition-colors">
                    <svg class="w-4 h-4 text-muted-foreground" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><path d="M14 2v6h6"/></svg>
                    <span>{{ $t('inbox.viewSource') }}</span>
                  </button>
                  <button @click="downloadEml" class="w-full flex items-center gap-2 rounded px-3 py-2 text-sm text-left hover:bg-accent transition-colors">
                    <svg class="w-4 h-4 text-muted-foreground" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><path d="M7 10l5 5 5-5"/><path d="M12 15V3"/></svg>
                    <span>{{ $t('inbox.downloadEml') }}</span>
                  </button>
                </div>
              </div>
            </template>
          </div>
          <div class="relative group">
            <button @click="closeMailDetail" class="p-1.5 md:p-2 hover:bg-accent rounded-md transition-colors">
              <svg class="w-5 h-5" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2"><path d="M6 18L18 6M6 6l12 12" stroke-linecap="round" stroke-linejoin="round"/></svg>
            </button>
          </div>
        </div>

        <div class="flex-1 overflow-y-auto p-4 md:p-6">
          <div v-if="currentFolder === 'snoozed' && selectedMail.snoozedUntil" class="flex items-center gap-2 px-4 py-2.5 mb-4 rounded-lg bg-purple-50 dark:bg-purple-950/30 border border-purple-200 dark:border-purple-800 text-purple-700 dark:text-purple-300 text-sm">
            <svg class="w-4 h-4 flex-shrink-0" fill="none" stroke="currentColor" viewBox="0 0 24 24"><circle cx="12" cy="12" r="9"></circle><polyline points="12 7 12 12 15 14"></polyline></svg>
            <span class="flex-1 min-w-0">{{ $t('inbox.snoozeNotice', { time: formatSnoozeDateFull(selectedMail.snoozedUntil) }) }}</span>
            <button @click="restoreNow" type="button" class="flex-shrink-0 px-3 py-1 text-xs font-medium bg-purple-600 text-white rounded hover:bg-purple-700 transition-colors">{{ $t('inbox.restoreNow') }}</button>
          </div>

          <div class="text-lg font-semibold mb-3 flex items-center gap-2">
            <span>{{ selectedMail.subject || $t('common.noSubject') }}</span>
            <span v-if="threadMails.length > 1"
                  class="flex-shrink-0 inline-flex items-center justify-center min-w-[20px] h-5 px-1.5 rounded-full bg-muted text-muted-foreground text-xs font-semibold leading-none">
              {{ threadMails.length }}
            </span>
          </div>

          <!-- Conversation timeline: every message in this thread, oldest→newest,
               with the currently-open one highlighted so the order is clear. -->
          <div v-if="threadMails.length > 1" class="mb-4 rounded-lg border border-border overflow-hidden">
            <div class="px-3 py-2 text-xs font-medium text-muted-foreground bg-muted/40 border-b border-border">
              {{ $t('inbox.threadTimeline', { n: threadMails.length }) }}
            </div>
            <button
              v-for="t in threadMails"
              :key="t.id"
              type="button"
              @click="t.id !== selectedMailId && openMail(t.id)"
              :class="['w-full text-left px-3 py-2.5 flex items-center gap-3 border-b border-border last:border-b-0 transition-colors', t.id === selectedMailId ? 'bg-accent cursor-default' : 'hover:bg-accent/50']"
            >
              <span v-if="!t.is_read && !t.is_sent" class="w-2 h-2 rounded-full bg-primary flex-shrink-0"></span>
              <span v-else class="w-2 h-2 flex-shrink-0"></span>
              <span class="flex-shrink-0 text-xs px-1.5 py-0.5 rounded" :class="t.id === selectedMailId ? 'bg-primary text-primary-foreground' : 'bg-muted text-muted-foreground'">
                {{ t.is_sent ? $t('inbox.me') : (t.from_name || fromName(t.from_addr) || t.from_addr || '?') }}
              </span>
              <span class="flex-1 min-w-0 truncate text-sm" :class="t.id === selectedMailId ? 'text-foreground font-medium' : 'text-muted-foreground'">{{ t.snippet || $t('inbox.noContent') }}</span>
              <span v-if="t.id === selectedMailId" class="flex-shrink-0 text-[10px] leading-none px-1 py-0.5 rounded bg-primary/10 text-primary">{{ $t('inbox.current') }}</span>
              <svg v-if="t.has_attachment" class="w-3.5 h-3.5 text-muted-foreground flex-shrink-0" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2"><path d="M21.44 11.05 12.25 20.24a6 6 0 0 1-8.49-8.49l9.19-9.19a4 4 0 1 1 5.66 5.66l-9.2 9.2a2 2 0 1 1-2.83-2.83l8.49-8.48" stroke-linecap="round" stroke-linejoin="round"/></svg>
              <span class="flex-shrink-0 text-xs text-muted-foreground">{{ formatTime(t.received_at) }}</span>
            </button>
          </div>

          <div class="flex items-start gap-3 md:gap-4 mb-4 md:mb-6">
            <div class="w-10 h-10 md:w-12 md:h-12 rounded-full bg-primary text-primary-foreground flex items-center justify-center font-semibold text-sm md:text-base">{{ avatarInitials(selectedMail.fromAddress) }}</div>
            <div class="flex-1">
              <div class="flex items-center gap-2 flex-wrap mb-2">
                <span class="font-semibold">{{ selectedMail.fromName || selectedMail.authInfo?.fromName || fromName(selectedMail.fromAddress) || selectedMail.fromAddress }}</span>
                <span v-if="selectedMail.fromName || selectedMail.authInfo?.fromName" class="text-sm text-muted-foreground">&lt;{{ selectedMail.authInfo?.fromEmail || selectedMail.fromAddress }}&gt;</span>
                <div v-if="!isSentOrDrafts && selectedMail.authInfo !== undefined" class="relative inline-flex">
                  <button @click="showAuthDetail = !showAuthDetail" :class="['px-2 py-0.5 text-xs rounded-full flex items-center gap-1 cursor-pointer', authStatus === 'pass' ? 'bg-green-100 text-green-700 dark:bg-green-900/30 dark:text-green-400' : authStatus === 'fail' ? 'bg-red-100 text-red-700 dark:bg-red-900/30 dark:text-red-400' : authStatus === 'none' ? 'bg-gray-100 text-gray-600 dark:bg-gray-900/30 dark:text-gray-400' : 'bg-yellow-100 text-yellow-700 dark:bg-yellow-900/30 dark:text-yellow-400']">
                    <svg class="w-3 h-3" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2"><path d="M9 12l2 2 4-4m5.618-4.016A11.955 11.955 0 0112 2.944a11.955 11.955 0 01-8.618 3.04A12.02 12.02 0 003 9c0 5.591 3.824 10.29 9 11.622 5.176-1.332 9-6.03 9-11.622 0-1.042-.133-2.052-.382-3.016z" stroke-linecap="round" stroke-linejoin="round"/></svg>
                    <span>{{ authLabel }}</span>
                  </button>
                  <div v-if="showAuthDetail" class="absolute z-20 top-full left-0 mt-2 w-72 rounded-lg border border-border bg-popover p-3 shadow-lg">
                    <div class="font-medium mb-2">{{ $t('inbox.senderAuth') }}</div>
                    <div class="space-y-1.5">
                      <div class="flex items-center gap-2"><span class="inline-flex w-5 justify-center">{{ spfStatus === 'pass' ? '✓' : spfStatus === 'fail' ? '✕' : '?' }}</span><span :class="spfStatus === 'pass' ? 'text-foreground' : 'text-muted-foreground'">SPF {{ spfLabel }}</span></div>
                      <div class="flex items-center gap-2"><span class="inline-flex w-5 justify-center">{{ dkimStatus === 'pass' ? '✓' : dkimStatus === 'fail' ? '✕' : '?' }}</span><span :class="dkimStatus === 'pass' ? 'text-foreground' : 'text-muted-foreground'">DKIM {{ dkimLabel }}</span></div>
                      <div class="flex items-center gap-2"><span class="inline-flex w-5 justify-center">{{ dmarcStatus === 'pass' ? '✓' : dmarcStatus === 'fail' ? '✕' : '?' }}</span><span :class="dmarcStatus === 'pass' ? 'text-foreground' : 'text-muted-foreground'">DMARC {{ dmarcLabel }}</span></div>
                    </div>
                  </div>
                </div>
                <!-- 安全评估折叠按钮 -->
                <button v-if="!isSentOrDrafts" @click="showSecurityPanel = !showSecurityPanel" :class="['px-2 py-0.5 text-xs rounded-full flex items-center gap-1 cursor-pointer transition-colors', showSecurityPanel ? 'bg-slate-200 text-slate-700 dark:bg-slate-700 dark:text-slate-300' : 'bg-slate-100 text-slate-500 dark:bg-slate-800 dark:text-slate-400 hover:bg-slate-200 dark:hover:bg-slate-700']">
                  <svg class="w-3 h-3" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2"><path d="M9 12.75L11.25 15 15 9.75m-3-7.036A11.959 11.959 0 013.598 6 11.99 11.99 0 003 9.749c0 5.592 3.824 10.29 9 11.623 5.176-1.333 9-6.031 9-11.622 0-1.31-.21-2.571-.598-3.751h-.152c-3.196 0-6.1-1.248-8.25-3.285z" stroke-linecap="round" stroke-linejoin="round"/></svg>
                  <span>{{ $t('inbox.securityAssessment') }}</span>
                  <svg :class="['w-2.5 h-2.5 transition-transform', showSecurityPanel ? 'rotate-180' : '']" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2.5"><path d="M19 9l-7 7-7-7" stroke-linecap="round" stroke-linejoin="round"/></svg>
                </button>
              </div>

              <!-- 安全评估面板（收起/展开） -->
              <div v-if="!isSentOrDrafts && showSecurityPanel" :class="['rounded-lg border p-3 mb-3', spamBgClass]">
                <div class="flex items-center justify-between mb-2">
                  <span class="font-medium text-sm">{{ $t('inbox.securityAssessment') }}</span>
                  <span class="text-lg font-bold">{{ selectedMail.spamScore || 0 }}<span class="text-xs font-normal text-muted-foreground">/100</span></span>
                </div>
                <div class="mb-2 text-xs text-muted-foreground">
                  {{ $t('inbox.securityHint') }}
                </div>
                <div v-if="selectedMail.spamAction || selectedMail.spamReport" class="mb-2 rounded border border-border bg-background/60 px-2 py-1.5 text-xs text-muted-foreground">
                  <div v-if="selectedMail.spamAction">Rspamd: {{ selectedMail.spamAction }}</div>
                  <div v-if="selectedMail.spamReport" class="break-words">{{ selectedMail.spamReport }}</div>
                </div>
                <div class="space-y-2 text-xs">
                  <div class="flex items-center gap-2"><span class="w-10 text-right text-muted-foreground">{{ $t('inbox.authScore') }}</span><div class="flex-1 h-1.5 bg-muted rounded-full overflow-hidden"><div :class="['h-full rounded-full transition-all', spamBarColor(selectedMail.authScore)]" :style="{ width: Math.max(selectedMail.authScore || 0, 2) + '%' }"></div></div><span class="w-6 font-mono text-right">{{ selectedMail.authScore || 0 }}</span></div>
                  <div class="flex items-center gap-2"><span class="w-10 text-right text-muted-foreground">{{ $t('inbox.ruleScore') }}</span><div class="flex-1 h-1.5 bg-muted rounded-full overflow-hidden"><div :class="['h-full rounded-full transition-all', spamBarColor(selectedMail.ruleScore)]" :style="{ width: Math.max(selectedMail.ruleScore || 0, 2) + '%' }"></div></div><span class="w-6 font-mono text-right">{{ selectedMail.ruleScore || 0 }}</span></div>
                </div>
              </div>

              <!-- Gmail-style summary: "to james ▼" -->
              <div class="mb-4">
                <button @click="showMailDetails = !showMailDetails"
                        class="flex items-center gap-1 text-sm text-muted-foreground hover:text-foreground transition-colors">
                  <span>{{ $t('inbox.sentTo', { name: (selectedMail.toAddress || selectedMail.targetAddress || '').split('@')[0] }) }}</span>
                  <svg :class="['w-3.5 h-3.5 transition-transform flex-shrink-0', showMailDetails ? 'rotate-180' : '']" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round"><path d="M19 9l-7 7-7-7"/></svg>
                </button>

                <!-- Expanded details panel -->
                <div v-if="showMailDetails" class="mt-2 rounded-lg border border-border bg-muted/30 px-3 py-2.5 text-sm">
                  <table class="w-full text-sm border-collapse">
                    <tbody>
                      <tr class="align-top">
                        <td class="pr-4 py-0.5 text-right text-muted-foreground whitespace-nowrap w-20">{{ $t('inbox.fromLabel') }}</td>
                        <td class="py-0.5 break-all">
                          <span class="font-medium">{{ selectedMail.authInfo?.fromName || fromName(selectedMail.fromAddress) || '' }}</span>
                          <span v-if="selectedMail.authInfo?.fromName || fromName(selectedMail.fromAddress)" class="text-muted-foreground"> &lt;{{ selectedMail.authInfo?.fromEmail || selectedMail.fromAddress }}&gt;</span>
                          <span v-else>{{ selectedMail.fromAddress }}</span>
                        </td>
                      </tr>
                      <tr class="align-top">
                        <td class="pr-4 py-0.5 text-right text-muted-foreground whitespace-nowrap">{{ $t('inbox.toLabel') }}</td>
                        <td class="py-0.5 break-all">{{ selectedMail.toAddress || selectedMail.targetAddress || $t('common.unknown') }}</td>
                      </tr>
                      <tr v-if="selectedMail.ccAddrs && selectedMail.ccAddrs.length > 0 && selectedMail.ccAddrs[0] !== ''" class="align-top">
                        <td class="pr-4 py-0.5 text-right text-muted-foreground whitespace-nowrap">{{ $t('inbox.ccLabel') }}</td>
                        <td class="py-0.5 break-all">{{ selectedMail.ccAddrs.join(', ') }}</td>
                      </tr>
                      <tr class="align-top">
                        <td class="pr-4 py-0.5 text-right text-muted-foreground whitespace-nowrap">{{ $t('inbox.timeLabel') }}</td>
                        <td class="py-0.5">{{ selectedMail.sentAt || selectedMail.receivedAt ? formatFullTime(selectedMail.sentAt || selectedMail.receivedAt) : $t('common.unknown') }}</td>
                      </tr>
                      <tr class="align-top">
                        <td class="pr-4 py-0.5 text-right text-muted-foreground whitespace-nowrap">{{ $t('inbox.subjectLabel') }}</td>
                        <td class="py-0.5">{{ selectedMail.subject || $t('common.noSubject') }}</td>
                      </tr>
                      <tr v-if="selectedMail.fromAddress" class="align-top">
                        <td class="pr-4 py-0.5 text-right text-muted-foreground whitespace-nowrap">{{ $t('inbox.domainLabel') }}</td>
                        <td class="py-0.5 text-muted-foreground">{{ (selectedMail.authInfo?.fromEmail || selectedMail.fromAddress || '').split('@')[1] || '' }}</td>
                      </tr>
                    </tbody>
                  </table>
                </div>
              </div>
            </div>
          </div>

          <div v-if="!isSentOrDrafts" class="flex flex-wrap gap-2 mb-6 relative">
            <span v-for="tag in selectedMail.tags" :key="tag.id" class="px-3 py-1 text-sm border border-border rounded-full flex items-center gap-1.5">
              <div class="w-2.5 h-2.5 rounded-full flex-shrink-0" :style="{ backgroundColor: tag.color || '#888' }"></div>
              <span>{{ tag.name }}</span>
              <button @click="removeTag(tag.id)" class="ml-1 text-muted-foreground hover:text-foreground hover:bg-accent rounded-full w-4 h-4 flex items-center justify-center transition-colors" :title="$t('inbox.removeTag')">×</button>
            </span>
          </div>

          <div v-if="remoteImagesBlocked || imageAttachmentPreviewsBlocked" class="flex flex-wrap items-center gap-2 px-4 py-2.5 mb-4 rounded-lg bg-amber-50 dark:bg-amber-950/30 border border-amber-200 dark:border-amber-800 text-amber-700 dark:text-amber-300 text-sm">
            <svg class="w-4 h-4 flex-shrink-0" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
              <path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z"></path>
              <line x1="12" y1="8" x2="12" y2="12"></line>
              <line x1="12" y1="16" x2="12.01" y2="16"></line>
            </svg>
            <!-- basis + shrink-0 makes the buttons drop to their own line once
                 the text can no longer keep ~12rem, which depends on the width
                 of the reading pane rather than of the viewport. -->
            <span class="grow shrink-0 basis-48">{{ $t('inbox.imagesBlocked') }}</span>
            <button @click="showRemoteImages" class="flex-shrink-0 px-3 py-1 text-xs font-medium bg-amber-600 text-white rounded hover:bg-amber-700 transition-colors">{{ $t('inbox.loadRemote') }}</button>
            <button @click="alwaysLoadRemoteImages" :disabled="remoteContentSaving"
                    class="flex-shrink-0 px-3 py-1 text-xs font-medium border border-amber-600 text-amber-700 dark:text-amber-300 rounded hover:bg-amber-600/10 disabled:opacity-50 disabled:cursor-not-allowed transition-colors"
                    :title="$t('inbox.alwaysLoadImagesHint')">{{ remoteContentSaving ? $t('common.saving2') : $t('inbox.alwaysLoad') }}</button>
          </div>
          <div class="prose prose-sm max-w-none overflow-x-auto dark:prose-invert" v-if="selectedMail.bodyHtml"><div v-html="sanitizedHtml" class="mail-content text-sm"></div></div>
          <pre v-else-if="selectedMail.bodyText" class="whitespace-pre-wrap text-sm leading-relaxed">{{ selectedMail.bodyText }}</pre>

          <div v-if="attachments.length > 0" class="mt-6 border-t border-border pt-4 mb-6">
            <div class="flex items-center gap-2 mb-3"><span class="text-sm font-medium">{{ $t('compose.attachmentsCount', { n: attachments.length }) }}</span></div>
            <div class="grid gap-2 sm:grid-cols-2">
              <button v-for="(att, idx) in attachments" :key="att.id" @click="handleAttachmentClick(idx)" class="flex items-center gap-3 rounded-xl border border-border p-3 text-left hover:bg-accent/40 transition-colors" :title="isImageAttachment(att) ? $t('inbox.viewImage') : $t('inbox.downloadFile')">
                <div class="w-10 h-10 rounded-lg bg-muted flex items-center justify-center flex-shrink-0 overflow-hidden">
                  <img v-if="shouldShowAttachmentThumb(att)" :src="attachmentThumb(att.id)" :alt="att.filename" class="w-10 h-10 rounded-lg object-cover" />
                  <svg v-else class="w-5 h-5 text-muted-foreground" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="1.5"><path d="M19.5 14.25v-2.625a3.375 3.375 0 00-3.375-3.375h-1.5A1.125 1.125 0 0113.5 7.125v-1.5a3.375 3.375 0 00-3.375-3.375H8.25m2.25 0H5.625c-.621 0-1.125.504-1.125 1.125v17.25c0 .621.504 1.125 1.125 1.125h12.75c.621 0 1.125-.504 1.125-1.125V11.25a9 9 0 00-9-9z" stroke-linecap="round" stroke-linejoin="round"/></svg>
                </div>
                <div class="flex-1 min-w-0"><div class="text-sm font-medium truncate">{{ att.filename }}</div><div class="text-xs text-muted-foreground">{{ formatSize(att.size) }}</div></div>
              </button>
            </div>
          </div>
        </div>

        <!-- 底部固定回复栏 -->
        <div v-if="currentFolder === 'drafts'" class="border-t border-border p-4 flex gap-2 flex-shrink-0">
          <button @click="editDraft" class="flex-1 px-4 py-3 text-sm bg-primary text-primary-foreground rounded-md hover:opacity-90 transition-opacity flex items-center justify-center gap-2"><svg class="w-5 h-5" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2"><path stroke-linecap="round" stroke-linejoin="round" d="M12 20h9"></path><path stroke-linecap="round" stroke-linejoin="round" d="M16.5 3.5a2.121 2.121 0 0 1 3 3L7 19l-4 1 1-4L16.5 3.5z"></path></svg> {{ $t('inbox.continueEditing') }}</button>
          <button @click="deleteSingle(selectedMailId)" class="px-4 py-3 text-sm border border-border rounded-md hover:bg-accent transition-colors flex items-center justify-center gap-2 text-destructive" :title="$t('inbox.deleteDraft')"><svg class="w-5 h-5" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2"><path stroke-linecap="round" stroke-linejoin="round" d="M19 7l-.867 12.142A2 2 0 0116.138 21H7.862a2 2 0 01-1.995-1.858L5 7m5 4v6m4-6v6m1-10V4a1 1 0 00-1-1h-4a1 1 0 00-1 1v3M4 7h16"></path></svg></button>
        </div>
        <template v-else>
          <div class="border-t border-border p-4 flex gap-2 flex-shrink-0">
            <button type="button" @click.stop="replyMail" class="flex-1 px-4 py-3 text-sm bg-primary text-primary-foreground rounded-md hover:opacity-90 transition-opacity flex items-center justify-center gap-2"><svg class="w-5 h-5" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M3 10h10a8 8 0 018 8v2M3 10l6 6m-6-6l6-6"></path></svg> {{ $t('inbox.reply') }}</button>
            <button type="button" @click.stop="forwardMail" class="flex-1 px-4 py-3 text-sm border border-border rounded-md hover:bg-accent transition-colors flex items-center justify-center gap-2"><svg class="w-5 h-5" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M21 10H11a8 8 0 00-8 8v2M21 10l-6 6m6-6l-6-6"></path></svg> {{ $t('inbox.forward') }}</button>
            <button type="button" @click.stop="composeToSender" class="px-4 py-3 text-sm border border-border rounded-md hover:bg-accent transition-colors flex items-center justify-center gap-2" :title="$t('inbox.newMessage')"><svg class="w-5 h-5" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M12 19l9 2-9-18-9 18 9-2zm0 0v-8"></path></svg><span class="hidden sm:inline">{{ $t('inbox.newMessage') }}</span></button>
          </div>
          <div class="border-t border-border px-4 py-3 bg-card flex-shrink-0">
            <template v-if="!quickReplyOpen">
              <button @click="quickReplyOpen = true" class="w-full text-left text-xs text-muted-foreground hover:text-foreground flex items-center gap-2"><svg class="h-3.5 w-3.5" fill="none" viewBox="0 0 24 24" stroke="currentColor" stroke-width="2"><path stroke-linecap="round" stroke-linejoin="round" d="M3 10h10a8 8 0 018 8v2M3 10l6 6m-6-6l6-6"/></svg>{{ $t('inbox.quickReplyPlaceholder') }}</button>
            </template>
            <div v-else class="space-y-2">
              <textarea v-model="quickReplyText" :onKeydown="onQuickReplyKeydown" :placeholder="$t('inbox.replyPlaceholder')" rows="3" class="w-full px-3 py-2 text-sm border border-input rounded-md bg-background focus:outline-none focus:ring-2 focus:ring-ring resize-none"></textarea>
              <div class="flex items-center justify-between">
                <div class="flex items-center gap-2 text-xs text-muted-foreground"><kbd class="px-1 py-0.5 bg-muted rounded text-[10px]">Ctrl+Enter</kbd> {{ $t('compose.send') }}</div>
                <div class="flex gap-2">
                  <button @click="quickReplyOpen = false; quickReplyText = ''" class="px-3 py-1.5 text-xs border border-border rounded-md hover:bg-accent transition-colors">{{ $t('common.cancel') }}</button>
                  <button @click="sendQuickReply" :disabled="!quickReplyText.trim() || sendingReply" class="px-3 py-1.5 text-xs bg-primary text-primary-foreground rounded-md hover:bg-primary/90 disabled:opacity-50 transition-colors">{{ sendingReply ? $t('inbox.replySending') : $t('compose.send') }}</button>
                </div>
              </div>
            </div>
          </div>
        </template>

      </template>
    </div>

    <!-- Snooze Modal -->
    <div v-if="showSnoozeModal" class="fixed inset-0 z-[200] flex items-center justify-center bg-black/50" @mousedown.self="showSnoozeModal = false">
      <div class="bg-card rounded-lg border border-border p-6 w-full max-w-md mx-4 shadow-lg" @mousedown.stop>
        <div class="flex items-center justify-between mb-4">
          <h3 class="text-lg font-semibold">{{ $t('inbox.snooze') }}</h3>
          <button @click="showSnoozeModal = false" class="text-muted-foreground hover:text-foreground transition-colors rounded p-1 hover:bg-accent">
            <svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M6 18L18 6M6 6l12 12" /></svg>
          </button>
        </div>

        <div class="space-y-2">
          <button @click="snooze('3h')" class="w-full flex items-center justify-between px-4 py-3 rounded-md border border-border hover:bg-accent transition-colors text-left">
            <span class="font-medium">{{ $t('inbox.snooze3h') }}</span>
            <span class="text-xs text-muted-foreground">{{ snoozeLabel('3h') }}</span>
          </button>
          <button @click="snooze('tomorrow')" class="w-full flex items-center justify-between px-4 py-3 rounded-md border border-border hover:bg-accent transition-colors text-left">
            <span class="font-medium">{{ $t('inbox.snoozeTomorrow') }}</span>
            <span class="text-xs text-muted-foreground">{{ snoozeLabel('tomorrow') }}</span>
          </button>
          <button @click="snooze('nextMonday')" class="w-full flex items-center justify-between px-4 py-3 rounded-md border border-border hover:bg-accent transition-colors text-left">
            <span class="font-medium">{{ $t('inbox.snoozeNextMonday') }}</span>
            <span class="text-xs text-muted-foreground">{{ snoozeLabel('nextMonday') }}</span>
          </button>
        </div>
        <div class="mt-4">
          <label class="block text-sm font-medium mb-2">{{ $t('inbox.snoozeCustom') }}</label>
          <input type="datetime-local" v-model="customSnoozeTime" class="w-full px-3 py-2 border border-input rounded-md bg-background focus:outline-none focus:ring-2 focus:ring-ring" />
        </div>
        <div class="flex gap-3 mt-6">
          <button @click="showSnoozeModal = false" class="flex-1 px-4 py-2 border border-border rounded-md hover:bg-accent transition-colors">{{ $t('common.cancel') }}</button>
          <button @click="snooze('custom')" class="flex-1 px-4 py-2 bg-purple-600 text-white rounded-md hover:bg-purple-700 transition-colors">{{ $t('inbox.saveSnooze') }}</button>
        </div>
      </div>
    </div>

    <!-- Delete Confirm Modal -->
    <div v-if="showDeleteConfirm" class="fixed inset-0 z-[200] flex items-center justify-center bg-black/50" @mousedown.self="showDeleteConfirm = false">
      <div class="relative bg-card border border-border rounded-xl shadow-2xl max-w-md w-full mx-4 transform transition-all" @mousedown.stop>
        <div class="flex items-center justify-between px-5 py-4 border-b border-border">
          <h3 class="text-base font-semibold text-foreground">{{ $t('inbox.deleteForever') }}</h3>
          <button @click="showDeleteConfirm = false" class="text-muted-foreground hover:text-foreground transition-colors rounded-lg p-1 hover:bg-muted">
            <svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M6 18L18 6M6 6l12 12"></path></svg>
          </button>
        </div>
        <div class="px-5 py-4">
          <div class="flex items-start gap-3">
            <div class="flex-shrink-0 w-9 h-9 rounded-full bg-red-500/10 flex items-center justify-center">
              <svg class="w-5 h-5 text-red-500" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M12 9v2m0 4h.01m-6.938 4h13.856c1.54 0 2.502-1.667 1.732-3L13.732 4c-.77-1.333-2.694-1.333-3.464 0L3.34 16c-.77 1.333.192 3 1.732 3z"></path></svg>
            </div>
            <div class="flex-1 pt-1">
              <p class="text-sm text-foreground whitespace-pre-wrap">{{ $t('inbox.permanentDeleteConfirm', { n: deleteTargetId ? 1 : (pendingBatchDeleteIds.length || selected.length) }) }}</p>
            </div>
          </div>
        </div>
        <div class="flex justify-end gap-2 px-5 py-4 border-t border-border">
          <button @click="showDeleteConfirm = false" class="px-4 py-2 text-sm font-medium text-foreground bg-muted hover:bg-muted/80 rounded-lg transition-colors">{{ $t('common.cancel') }}</button>
          <button @click="executeDelete" class="bg-red-500 hover:bg-red-600 px-4 py-2 text-sm font-medium text-white rounded-lg transition-colors">{{ $t('common.confirmDelete') }}</button>
        </div>
      </div>
    </div>

    <!-- Move to Folder Modal -->
    <div v-if="showFolderPopover" class="fixed inset-0 z-[200] flex items-center justify-center bg-black/50" @click.self="showFolderPopover = false">
      <div class="bg-card rounded-lg border border-border p-4 w-full max-w-80 mx-4">
        <h3 class="font-semibold mb-4">{{ $t('rules.actionMoveFolder') }}</h3>
        <div class="space-y-2 max-h-64 overflow-y-auto">
          <div v-if="detailFoldersLoading" class="px-3 py-2 text-sm text-muted-foreground">{{ $t('common.loading') }}</div>
          <button
            @click="moveDetailToFolder('inbox')"
            class="w-full flex items-center gap-2 px-3 py-2 rounded-md hover:bg-accent text-left">
            <svg class="w-4 h-4 text-muted-foreground" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
              <polyline points="22 12 16 12 14 15 10 15 8 12 2 12"></polyline>
              <path d="M5.45 5.11 2 12v6a2 2 0 0 0 2 2h16a2 2 0 0 0 2-2v-6l-3.45-6.89A2 2 0 0 0 16.76 4H7.24a2 2 0 0 0-1.79 1.11z"></path>
            </svg>
            <span>{{ $t('nav.inbox') }}</span>
          </button>
          <button v-for="folder in detailFolders" :key="folderKey(folder)"
                  @click="moveDetailToFolder(folderName(folder))"
                  class="w-full flex items-center gap-2 px-3 py-2 rounded-md hover:bg-accent text-left">
            <span>📁</span>
            <span class="truncate">{{ folderLabelName(folder) }}</span>
          </button>
        </div>
        <button @click="showFolderPopover = false"
                class="w-full mt-4 px-4 py-2 border border-border rounded-md hover:bg-accent">
          {{ $t('common.cancel') }}
        </button>
      </div>
    </div>

    <!-- Spam Confirm Modal -->
    <div v-if="showSpamConfirm" class="fixed inset-0 z-[200] flex items-center justify-center bg-black/50" @click.self="showSpamConfirm = false">
      <div class="bg-card rounded-lg border border-border p-6 w-full max-w-96 mx-4 shadow-lg">
        <div class="flex items-center gap-3 mb-4">
          <div class="w-10 h-10 rounded-full bg-orange-100 dark:bg-orange-900/30 flex items-center justify-center">
            <svg class="w-5 h-5 text-orange-600 dark:text-orange-400" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
              <circle cx="12" cy="12" r="10"></circle>
              <line x1="4.93" y1="4.93" x2="19.07" y2="19.07"></line>
            </svg>
          </div>
          <h3 class="font-semibold text-lg">{{ $t('rules.actionMarkSpam') }}</h3>
        </div>
        <p class="text-muted-foreground mb-6">{{ $t('inbox.markSpamConfirm') }}</p>
        <div class="flex gap-3">
          <button @click="showSpamConfirm = false" class="flex-1 px-4 py-2 border border-border rounded-md hover:bg-accent transition-colors">{{ $t('common.cancel') }}</button>
          <button @click="executeMarkSpam" class="flex-1 px-4 py-2 bg-orange-500 text-white rounded-md hover:bg-orange-600 transition-colors">{{ $t('inbox.confirmMarkSpam') }}</button>
        </div>
      </div>
    </div>

    <!-- Whitelist Modal -->
    <div v-if="showWhitelistModal" class="fixed inset-0 z-[200] flex items-center justify-center bg-black/50" @click.self="showWhitelistModal = false">
      <div class="bg-card rounded-lg border border-border p-6 w-full max-w-96 mx-4 shadow-lg">
        <div class="flex items-center gap-3 mb-4">
          <div class="w-10 h-10 rounded-full bg-green-100 dark:bg-green-900/30 flex items-center justify-center">
            <svg class="w-5 h-5 text-green-600 dark:text-green-400" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z"></path></svg>
          </div>
          <h3 class="font-semibold text-lg">{{ $t('inbox.addToWhitelist') }}</h3>
        </div>
        <p class="text-muted-foreground mb-4">{{ $t('inbox.whitelistChoose') }}</p>
        <div class="space-y-2">
          <button @click="addToWhitelist('domain')" class="w-full flex items-center gap-3 px-4 py-3 rounded-md border border-border hover:bg-accent transition-colors text-left">
            <svg class="w-5 h-5 text-muted-foreground flex-shrink-0" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="10"></circle><line x1="2" y1="12" x2="22" y2="12"></line><path d="M12 2a15.3 15.3 0 0 1 4 10 15.3 15.3 0 0 1-4 10 15.3 15.3 0 0 1-4-10 15.3 15.3 0 0 1 4-10z"></path></svg>
            <div>
              <div class="font-medium">{{ $t('inbox.senderDomain') }}</div>
              <div class="text-sm text-muted-foreground">@{{ selectedMail?.fromAddress?.split('@')[1] || '' }}</div>
            </div>
          </button>
          <button @click="addToWhitelist('email')" class="w-full flex items-center gap-3 px-4 py-3 rounded-md border border-border hover:bg-accent transition-colors text-left">
            <svg class="w-5 h-5 text-muted-foreground flex-shrink-0" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M4 4h16c1.1 0 2 .9 2 2v12c0 1.1-.9 2-2 2H4c-1.1 0-2-.9-2-2V6c0-1.1.9-2 2-2z"></path><polyline points="22,6 12,13 2,6"></polyline></svg>
            <div>
              <div class="font-medium">{{ $t('inbox.senderAddress') }}</div>
              <div class="text-sm text-muted-foreground">{{ selectedMail?.fromAddress || '' }}</div>
            </div>
          </button>
        </div>
        <button @click="showWhitelistModal = false" class="w-full mt-4 px-4 py-2 border border-border rounded-md hover:bg-accent transition-colors">{{ $t('common.cancel') }}</button>
      </div>
    </div>

    <!-- Add Tag Modal -->
    <div v-if="showTagModal" class="fixed inset-0 z-[200] flex items-center justify-center bg-black/50" @click.self="showTagModal = false">
      <div class="bg-card rounded-lg border border-border p-4 w-full max-w-80 mx-4 shadow-lg">
        <h3 class="font-semibold mb-4">{{ $t('rules.selectLabel') }}</h3>
        <div class="space-y-2 max-h-64 overflow-y-auto">
          <button v-for="label in allTags.filter(t => !selectedMail?.tags?.find(st => st.id === t.id))" :key="label.id" @click="applyTag(label)" class="w-full flex items-center gap-2 px-3 py-2 rounded-md hover:bg-accent text-left transition-colors">
            <div class="w-3 h-3 rounded-full" :style="{ backgroundColor: label.color }"></div>
            <span>{{ label.name }}</span>
          </button>
        </div>
        <button @click="showTagModal = false" class="w-full mt-4 px-4 py-2 border border-border rounded-md hover:bg-accent transition-colors">{{ $t('common.cancel') }}</button>
      </div>
    </div>
    <!-- Raw Mail Modal -->
    <div v-if="showRawModal" class="fixed inset-0 z-[200] flex items-center justify-center bg-black/50" @mousedown.self="showRawModal = false">
      <div class="bg-card rounded-lg border border-border w-full max-w-4xl max-h-[85vh] mx-4 shadow-lg flex flex-col" @mousedown.stop>
        <div class="flex items-center justify-between px-4 py-3 border-b border-border gap-3">
          <h3 class="font-semibold">{{ $t('inbox.viewSource') }}</h3>
          <div class="flex items-center gap-2">
            <button @click="copyRawMail" class="px-3 py-1.5 text-sm border border-border rounded-md hover:bg-accent transition-colors">{{ $t('common.copy') }}</button>
            <button @click="showRawModal = false" class="p-1.5 hover:bg-accent rounded-md transition-colors">
              <svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2"><path d="M6 18L18 6M6 6l12 12" stroke-linecap="round" stroke-linejoin="round"/></svg>
            </button>
          </div>
        </div>
        <div class="flex-1 min-h-0 overflow-auto p-4">
          <div v-if="rawMailLoading" class="text-sm text-muted-foreground">{{ $t('common.loading') }}</div>
          <pre v-else class="font-mono text-xs whitespace-pre-wrap break-words leading-relaxed">{{ rawMailContent }}</pre>
        </div>
      </div>
    </div>
    <!-- Image Preview Modal -->
    <div v-if="previewImage" class="fixed inset-0 z-[200] flex items-center justify-center bg-black/80 backdrop-blur-sm" @click.self="closeImagePreview">
      <div class="relative z-10 flex flex-col max-w-[92vw] w-full sm:max-w-4xl" @click.stop>
        <div class="flex items-center justify-between px-4 py-3 bg-background/90 dark:bg-card/90 backdrop-blur rounded-t-xl border-b border-border">
          <div class="flex items-center gap-3 min-w-0">
            <span class="text-sm font-medium truncate">{{ previewImage.filename }}</span>
            <span class="text-xs text-muted-foreground flex-shrink-0">{{ formatSize(previewImage.size) }}</span>
          </div>
          <div class="flex items-center gap-1 flex-shrink-0">
            <button @click="imageScale = Math.max(0.25, imageScale - 0.25)" class="p-1.5 rounded-md hover:bg-accent text-muted-foreground" :title="$t('compose.zoomOut')">
              <svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2"><path stroke-linecap="round" d="M21 21l-4.35-4.35M11 19a8 8 0 100-16 8 8 0 000 16zM8 11h6"></path></svg>
            </button>
            <span class="text-xs text-muted-foreground w-12 text-center">{{ Math.round(imageScale * 100) }}%</span>
            <button @click="imageScale = Math.min(5, imageScale + 0.25)" class="p-1.5 rounded-md hover:bg-accent text-muted-foreground" :title="$t('compose.zoomIn')">
              <svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2"><path stroke-linecap="round" d="M21 21l-4.35-4.35M11 19a8 8 0 100-16 8 8 0 000 16zM11 8v6M8 11h6"></path></svg>
            </button>
            <button @click="imageScale = 1" class="p-1.5 rounded-md hover:bg-accent text-muted-foreground" :title="$t('common.reset')">
              <svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2"><path stroke-linecap="round" stroke-linejoin="round" d="M4 8V4m0 0h4M4 4l5 5m11-1V4m0 0h-4m4 0l-5 5M4 16v4m0 0h4m-4 0l-5-5"></path></svg>
            </button>
            <button @click="imageFitMode = !imageFitMode" class="p-1.5 rounded-md hover:bg-accent text-muted-foreground" :title="imageFitMode ? $t('inbox.fitOriginal') : $t('inbox.fitScreen')">
              <svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2"><path stroke-linecap="round" stroke-linejoin="round" d="M8 3H5a2 2 0 0 0-2 2v3M16 3h3a2 2 0 0 1 2 2v3M8 21H5a2 2 0 0 1-2-2v-3M16 21h3a2 2 0 0 0 2-2v-3"></path></svg>
            </button>
            <div class="w-px h-4 bg-border mx-1"></div>
            <button @click="downloadAttachment(previewImage.idx)" class="p-1.5 rounded-md hover:bg-accent text-muted-foreground" :title="$t('common.download')">
              <svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2"><path stroke-linecap="round" stroke-linejoin="round" d="M21 15v4a2 2 0 01-2 2H5a2 2 0 01-2-2v-4M7 10l5 5 5-5M12 15V3"></path></svg>
            </button>
            <button @click="closeImagePreview" class="p-1.5 rounded-md hover:bg-accent text-muted-foreground" :title="$t('compose.closeEsc')">
              <svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2"><path stroke-linecap="round" stroke-linejoin="round" d="M6 18L18 6M6 6l12 12"></path></svg>
            </button>
          </div>
        </div>
        <div class="overflow-auto bg-background/95 dark:bg-card/95 backdrop-blur rounded-b-xl min-h-0 relative z-20">
          <div class="flex items-center justify-center p-4 min-h-[200px] overflow-auto">
            <img :src="previewImage.src" :alt="previewImage.filename" class="max-w-full max-h-[75vh] object-contain select-none" draggable="false" :style="{ transform: `scale(${imageScale})`, transformOrigin: 'center center', transition: 'transform 0.15s' }" />
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup>
import { translate as $t, dateLocale } from '@/i18n'
import { ref, computed, watch, inject, onMounted, onBeforeUnmount, nextTick } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { mailAPI, labelAPI, contactAPI, settingsAPI, folderAPI, whitelistAPI } from '@/api'
import { useUIStore } from '@/stores/ui'
import { fitFixedWidths } from '@/utils/mailHtml'
import DOMPurify from 'dompurify'
import { sanitizeMailHTML } from '@/utils/mailContentSanitizer'

const ui = useUIStore()
const route = useRoute()
const router = useRouter()
const currentMailbox = inject('currentMailbox', ref(null))
const currentFolder = inject('currentFolder', ref('inbox'))
const snoozedCount = inject('snoozedCount', ref(0))
const draftsCount = inject('draftsCount', ref(0))
const activeTagId = inject('activeTagId', ref(null))
const activeCustomFolder = inject('activeCustomFolder', ref(null))

function notifyMailboxCountsChanged() {
  window.dispatchEvent(new CustomEvent('mailboxes-updated'))
}

// 鈹€鈹€ State 鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€
let _loadMailsSeq = 0  // request generation counter to prevent stale responses from overwriting newer ones
const mails = ref([])
const selectedMailId = ref(null)
const selectedMail = ref(null)
// Every attachment the message carries, including the ones embedded in the
// body. The list rendered under the mail is derived from this (see below).
const allAttachments = ref([])
const loading = ref(false)
const refreshing = ref(false)
const loadingMore = ref(false)
const exporting = ref(false)
const importing = ref(false)
const hasMore = ref(false)
const page = ref(1)
const perPage = 50
const unreadOnly = ref(false)
const hoveredId = ref(null)
const selected = ref([])
const showAdvanced = ref(false)
const advFrom = ref('')
const advTo = ref('')
const advSubject = ref('')
const advAttachment = ref('')
const advMinSize = ref('')
const advMaxSize = ref('')
const advIsRead = ref('')
const advIsFlagged = ref('')
const advStartDate = ref('')
const advEndDate = ref('')
const showAuthDetail = ref(false)
const showSecurityPanel = ref(false)
const showMailDetails = ref(false)
const showMoreMenu = ref(false)
const quickReplyOpen = ref(false)
const quickReplyText = ref('')
const sendingReply = ref(false)
// Conversation (thread) of the currently open mail, oldest→newest.
const threadMails = ref([])

function closeMailDetail() {
  selectedMail.value = null
  selectedMailId.value = null
  if (route.query.mail) {
    const nextQuery = { ...route.query }
    delete nextQuery.mail
    router.replace({ path: route.path || '/', query: nextQuery })
  }
}
const remoteImagesBlocked = ref(false)
const mailListRef = ref(null)
const allTags = ref([])
const folderPopoverRef = ref(null)
const tagPopoverRef = ref(null)
const moreMenuRef = ref(null)
const selectMenuRef = ref(null)
const showSelectMenu = ref(false)
const showFolderPopover = ref(false)
const showTagDropdown = ref(false)
const detailFolders = ref([])
const detailFoldersLoading = ref(false)
const showSnoozeModal = ref(false)
const showReminderDropdown = ref(false)
const rawMailContent = ref('')
const rawMailLoading = ref(false)
const showRawModal = ref(false)
const customSnoozeTime = ref('')
const toastMessage = ref('')
let toastTimeout = null
const previewImage = ref(null)
const imageScale = ref(1)
const imageFitMode = ref(true)
const remoteContentPolicy = ref(0)
const remoteContentSaving = ref(false)
const remoteContentAllowedMailIds = ref(new Set())
const remoteContentAllowPatterns = ref([])
const browserPushEnabled = ref(false)
const inboxNotificationCache = ref(new Set())
const inboxNotificationReady = ref(false)
const consumedLinkedMailId = ref('')

function showToast(msg) {
  toastMessage.value = msg
  if (toastTimeout) clearTimeout(toastTimeout)
  toastTimeout = setTimeout(() => { toastMessage.value = '' }, 3000)
}

function closeImagePreview() {
  if (previewImage.value?.src?.startsWith('blob:')) {
    URL.revokeObjectURL(previewImage.value.src)
  }
  previewImage.value = null
  imageScale.value = 1
  imageFitMode.value = true
}

function mailPreviewText(mail) {
  const text = mail?.preview || mail?.bodyText?.slice(0, 100) || ''
  if (text) return text
  if (mail?.hasAttachments) return $t('compose.attachmentDraft')
  return $t('inbox.noContent')
}

function normalizeMailPreview(mail) {
  if (!mail) return mail
  const rawAuthResults = mail?.authResults || mail?.auth_results || mail?.authInfo?.raw || ''
  const authInfo = mail?.authInfo || {
    fromName: fromName(mail?.fromAddress || mail?.from_addr || ''),
    fromEmail: mail?.fromAddress || mail?.from_addr || '',
    raw: rawAuthResults,
    spf: {
      status: mail?.spfPass === true || mail?.spf_pass === true
        ? 'pass'
        : (mail?.spfPass === false || mail?.spf_pass === false || /spf=(pass|fail|softfail|hardfail|none|permerror|temperror)/i.test(rawAuthResults)
            ? (/spf=pass/i.test(rawAuthResults) ? 'pass' : 'fail')
            : 'none')
    },
    dkim: {
      status: mail?.dkimPass === true || mail?.dkim_pass === true
        ? 'pass'
        : (mail?.dkimPass === false || mail?.dkim_pass === false || /dkim=(pass|fail|softfail|hardfail|none|permerror|temperror)/i.test(rawAuthResults)
            ? (/dkim=pass/i.test(rawAuthResults) ? 'pass' : 'fail')
            : 'none')
    },
    dmarc: {
      status: mail?.dmarcPass === true || mail?.dmarc_pass === true
        ? 'pass'
        : (mail?.dmarcPass === false || mail?.dmarc_pass === false || /dmarc=(pass|fail|softfail|hardfail|none|permerror|temperror)/i.test(rawAuthResults)
            ? (/dmarc=pass/i.test(rawAuthResults) ? 'pass' : 'fail')
            : 'none')
    },
  }
  const authStatuses = [authInfo.spf?.status, authInfo.dkim?.status, authInfo.dmarc?.status]
  const passCount = authStatuses.filter(status => status === 'pass').length
  const failCount = authStatuses.filter(status => status === 'fail').length
  const authScore = Number.isFinite(Number(mail?.authScore)) ? Number(mail.authScore) : (passCount === 3 ? 100 : Math.min(passCount * 33, 99))
  let ruleScore = Number.isFinite(Number(mail?.ruleScore)) ? Number(mail.ruleScore) : 0
  if (!Number.isFinite(Number(mail?.ruleScore))) {
    if (mail?.isJunk || mail?.is_junk) ruleScore += 70
    if (!String(mail?.subject || '').trim()) ruleScore += 10
    if (mail?.hasAttachments || mail?.has_attachment) ruleScore += 5
    if (failCount >= 1) ruleScore += 10
    if (failCount >= 2) ruleScore += 10
    ruleScore = Math.min(ruleScore, 100)
  }
  const spamScore = Number.isFinite(Number(mail?.spamScore))
    ? Number(mail.spamScore)
    : Number.isFinite(Number(mail?.spam_score))
      ? Number(mail.spam_score)
    : Math.max(0, Math.min(100, Math.round((100 - authScore) * 0.55 + ruleScore * 0.45)))
  const isDraft = Boolean(mail?.isDraft ?? mail?.is_draft)
  const isDeleted = Boolean(mail?.isDeleted ?? mail?.is_deleted)
  const isArchived = Boolean(mail?.isArchived ?? mail?.is_archived)
  const isJunk = Boolean(mail?.isJunk ?? mail?.is_junk)
  const isSent = Boolean(mail?.isSent ?? mail?.is_sent)
  let status = 'active'
  if (isDraft) status = 'draft'
  else if (isDeleted) status = 'deleted'
  else if (isArchived) status = 'archived'
  else if (isJunk) status = 'junk'
  else if (isSent) status = 'sent'
  return {
    ...mail,
    authInfo,
    authScore,
    ruleScore,
    spamScore,
    spamAction: mail?.spamAction ?? mail?.spam_action ?? '',
    spamReport: mail?.spamReport ?? mail?.spam_report ?? '',
    spamSymbols: mail?.spamSymbols ?? mail?.spam_symbols ?? {},
    status,
    preview: mailPreviewText(mail),
  }
}

// 鈹€鈹€ Computed 鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€
const folderNames = {
  inbox: $t('nav.inbox'), flagged: $t('nav.flagged'), drafts: $t('nav.drafts'), sent: $t('nav.sent'),
  archived: $t('nav.archived'), snoozed: $t('inbox.snooze'), trash: $t('nav.trash'), spam: $t('nav.spam')
}
const folderLabel = computed(() => {
  if (activeTagId?.value) {
    const tag = allTags.value.find(t => t.id === activeTagId.value)
    return tag ? $t('inbox.tagLabel', { name: tag.name }) : $t('inbox.tag')
  }
  return folderNames[currentFolder?.value] || $t('nav.inbox')
})
const isDrafts = computed(() => currentFolder?.value === 'drafts')
const isSentFolder = computed(() => currentFolder?.value === 'sent')
const isSentOrDrafts = computed(() => isDrafts.value || isSentFolder.value)
const isTrash = computed(() => currentFolder?.value === 'trash')
const isSpam = computed(() => currentFolder?.value === 'spam')
const isPermanentDeleteFolder = computed(() => isTrash.value || isDrafts.value || isSpam.value)

function formatSnoozeTime(iso) {
  if (!iso) return ''
  const d = new Date(iso)
  const mo = String(d.getMonth() + 1).padStart(2, '0')
  const da = String(d.getDate()).padStart(2, '0')
  const h  = String(d.getHours()).padStart(2, '0')
  const mi = String(d.getMinutes()).padStart(2, '0')
  return `${mo}/${da} ${h}:${mi}`
}

function formatSnoozeDateFull(iso) {
  if (!iso) return ''
  const d = new Date(iso)
  const yyyy = d.getFullYear()
  const mo = String(d.getMonth() + 1).padStart(2, '0')
  const da = String(d.getDate()).padStart(2, '0')
  const h  = String(d.getHours()).padStart(2, '0')
  const mi = String(d.getMinutes()).padStart(2, '0')
  const ss = String(d.getSeconds()).padStart(2, '0')
  return `${yyyy}/${mo}/${da} ${h}:${mi}:${ss}`
}

async function restoreNow() {
  if (!selectedMail.value) return
  try {
    await mailAPI.update(selectedMail.value.id, { snoozedUntil: '', folder: 'inbox' })
    mails.value = mails.value.filter(m => m.id !== selectedMail.value.id)
    if (snoozedCount.value > 0) snoozedCount.value--
    selectedMail.value = null; selectedMailId.value = null
    ui.success($t('inbox.restoredToInbox'))
  } catch {
    ui.error($t('inbox.restoreFailed'))
  }
}

function extractMailSenderAddress(mail) {
  const rawSenderAddress =
    mail?.fromAddress ||
    mail?.from_addr ||
    mail?.from ||
    mail?.fromEmail ||
    mail?.from_email ||
    mail?.sender ||
    mail?.senderAddress ||
    mail?.sender_address ||
    mail?.authInfo?.fromEmail ||
    mail?.replyTo ||
    mail?.reply_to ||
    ''
  const senderAddressMatch = String(rawSenderAddress).match(/<([^>]+)>/)
  return (senderAddressMatch?.[1] || String(rawSenderAddress || '')).trim()
}

function wildcardToRegExp(pattern) {
  const escaped = String(pattern || '')
    .trim()
    .replace(/[.+?^${}()|[\]\\]/g, '\\$&')
    .replace(/\*/g, '.*')
  return new RegExp(`^${escaped}$`, 'i')
}

function isPatternMatch(pattern, email) {
  const normalizedPattern = String(pattern || '').trim().toLowerCase()
  const normalizedEmail = String(email || '').trim().toLowerCase()
  if (!normalizedPattern || !normalizedEmail) return false
  if (normalizedPattern === normalizedEmail) return true
  if (normalizedPattern.startsWith('@')) return normalizedEmail.endsWith(normalizedPattern)
  if (!normalizedPattern.includes('@') && normalizedEmail.endsWith(`@${normalizedPattern}`)) return true
  if (normalizedPattern.includes('*')) {
    try {
      return wildcardToRegExp(normalizedPattern).test(normalizedEmail)
    } catch {
      return false
    }
  }
  return false
}

function isSelectedSenderRemoteContentAllowed() {
  const email = extractMailSenderAddress(selectedMail.value)
  return remoteContentAllowPatterns.value.some(pattern => isPatternMatch(pattern, email))
}

function maybeNotifyNewInboxMails(list) {
  if (
    !browserPushEnabled.value ||
    typeof Notification === 'undefined' ||
    Notification.permission !== 'granted' ||
    currentFolder?.value !== 'inbox'
  ) {
    return
  }

  const nextIds = new Set((list || []).map((mail) => String(mail.id)))
  if (!inboxNotificationReady.value) {
    inboxNotificationCache.value = nextIds
    inboxNotificationReady.value = true
    return
  }

  for (const mail of list || []) {
    const id = String(mail.id)
    const isUnread = !(mail?.isRead || mail?.is_read)
    if (isUnread && !inboxNotificationCache.value.has(id)) {
      try {
        const notification = new Notification(
          mail?.subject?.trim() || $t('inbox.newMailTitle'),
          {
            body: `${fromName(mail?.fromAddress || mail?.from_addr || '') || $t('inbox.newSender')}${mailPreviewText(mail) ? `\n${mailPreviewText(mail)}` : ''}`,
            tag: `mail-${id}`,
          },
        )
        notification.onclick = () => {
          window.focus()
          openMail(mail.id)
          notification.close()
        }
        setTimeout(() => notification.close(), 8000)
      } catch {}
    }
  }

  inboxNotificationCache.value = nextIds
}

const displayMails = computed(() => {
  let list = mails.value
  if (unreadOnly.value) list = list.filter(m => !m.isRead)
  return list
})

function resetFolderSpecificFilters(folder) {
  if (folder === 'drafts' || folder === 'sent') {
    unreadOnly.value = false
    advAttachment.value = ''
    advIsRead.value = ''
    advIsFlagged.value = ''
    advStartDate.value = ''
    advEndDate.value = ''
  }
}

// SPF/DKIM/DMARC helpers
const spfStatus = computed(() => selectedMail.value?.authInfo?.spf?.status || 'none')
const dkimStatus = computed(() => selectedMail.value?.authInfo?.dkim?.status || 'none')
const dmarcStatus = computed(() => selectedMail.value?.authInfo?.dmarc?.status || 'none')
const authStatusMap = { pass: $t('inbox.authPass'), fail: $t('inbox.authFail'), hardfail: $t('inbox.authHardFail'), softfail: $t('inbox.authSoftFail'), neutral: $t('inbox.authNeutral'), none: $t('inbox.authNone'), temperror: $t('inbox.authTempError'), permerror: $t('inbox.authPermError') }
const spfLabel = computed(() => authStatusMap[spfStatus.value] || $t('inbox.authNone'))
const dkimLabel = computed(() => authStatusMap[dkimStatus.value] || $t('inbox.authNone'))
const dmarcLabel = computed(() => authStatusMap[dmarcStatus.value] || $t('inbox.authNone'))

const authStatus = computed(() => {
  const info = selectedMail.value?.authInfo
  if (!info) return 'none'
  const spf = info.spf?.status, dkim = info.dkim?.status, dmarc = info.dmarc?.status
  if (!spf && !dkim && !dmarc) return 'none'
  if (spf === 'pass' && dkim === 'pass' && dmarc === 'pass') return 'pass'
  if (dmarc === 'pass') return 'partial'
  if (spf === 'fail' || spf === 'hardfail' || dkim === 'fail' || dmarc === 'fail') return 'fail'
  return 'partial'
})
const authLabel = computed(() => {
  if (authStatus.value === 'pass') return $t('inbox.authFull')
  if (authStatus.value === 'none') return $t('inbox.authNotAuthenticated')
  if (authStatus.value === 'fail') return $t('inbox.authFailed')
  if (dkimStatus.value === 'fail' && dmarcStatus.value === 'pass') return $t('inbox.authDkimFailed')
  if (spfStatus.value === 'fail' && dmarcStatus.value === 'pass') return $t('inbox.authSpfFailed')
  return $t('inbox.authPartial')
})

const imageAttachmentPreviewsBlocked = computed(() => {
  if (currentFolder?.value === 'drafts' || currentFolder?.value === 'sent') return false
  if (remoteContentPolicy.value === 1) return false
  if (selectedMail.value?.id && remoteContentAllowedMailIds.value.has(selectedMail.value.id)) return false
  if (remoteContentPolicy.value === 2 && isSelectedSenderRemoteContentAllowed()) return false
  return attachments.value.some(att => isImageAttachment(att))
})

const spamBgClass = computed(() => {
  const score = selectedMail.value?.spamScore || 0
  if (score >= 80) return 'bg-red-50 dark:bg-red-900/30 border-red-200 dark:border-red-800'
  if (score >= 50) return 'bg-amber-50 dark:bg-amber-900/30 border-amber-200 dark:border-amber-800'
  if (score >= 30) return 'bg-yellow-50 dark:bg-yellow-900/30 border-yellow-200 dark:border-yellow-800'
  return 'bg-green-50 dark:bg-[#052e16]/20 border-green-200 dark:border-[#166534]'
})

// ── Inline (cid:) images ──────────────────────────────────────────────────
// An HTML body embeds images as <img src="cid:...">, which no browser can
// fetch. Each cid has to be resolved to the attachment carrying that
// Content-ID and rewritten to that attachment's download URL, otherwise the
// image only ever shows up in the attachment list below the message.
const CID_SRC_RE = /(<img\b[^>]*?\bsrc\s*=\s*)(["'])\s*cid:([^"']+?)\s*\2/gi

function cidKey(value) {
  return String(value || '').trim().replace(/^<|>$/g, '').toLowerCase()
}

const inlineImages = computed(() => {
  const html = selectedMail.value?.bodyHtml || ''
  const list = allAttachments.value
  const map = new Map()
  const used = new Set()
  if (!html || list.length === 0) return { map, used }

  const byContentId = new Map()
  const byFilename = new Map()
  for (const att of list) {
    if (att.contentId) byContentId.set(cidKey(att.contentId), att)
    if (att.filename) byFilename.set(cidKey(att.filename), att)
  }

  const unresolved = []
  for (const match of html.matchAll(CID_SRC_RE)) {
    const cid = cidKey(match[3])
    if (map.has(cid) || unresolved.includes(cid)) continue
    const att = byContentId.get(cid) || byFilename.get(cid)
    if (att) {
      map.set(cid, att)
      used.add(att.id)
    } else {
      unresolved.push(cid)
    }
  }

  // Mail delivered before Content-ID was recorded has no id to match against.
  // When the body references exactly as many images as the message still has
  // spare, their order is the only signal left, and it lines up in practice.
  if (unresolved.length > 0) {
    const spare = list.filter(att => !used.has(att.id) && isImageAttachment(att))
    if (spare.length === unresolved.length) {
      unresolved.forEach((cid, i) => {
        map.set(cid, spare[i])
        used.add(spare[i].id)
      })
    }
  }
  return { map, used }
})

// An image rendered inside the body is not repeated in the attachment list.
const attachments = computed(() =>
  allAttachments.value.filter(att => !inlineImages.value.used.has(att.id))
)

function resolveInlineImages(html) {
  const { map } = inlineImages.value
  if (map.size === 0) return html
  return html.replace(CID_SRC_RE, (whole, prefix, quote, cid) => {
    const att = map.get(cidKey(cid))
    return att ? `${prefix}${quote}${attachmentThumb(att.id)}${quote}` : whole
  })
}

const sanitizedHtml = computed(() => {
  remoteImagesBlocked.value = false
  if (!selectedMail.value?.bodyHtml) return ''
  const allowRemoteContent = currentFolder.value === 'drafts' || currentFolder.value === 'sent' ||
    remoteContentPolicy.value === 1 ||
    (remoteContentPolicy.value === 2 && isSelectedSenderRemoteContentAllowed()) ||
    remoteContentAllowedMailIds.value.has(selectedMail.value.id)
  const result = sanitizeMailHTML(DOMPurify, resolveInlineImages(selectedMail.value.bodyHtml), {
    origin: window.location.origin,
    allowRemoteContent,
    blockedImageAlt: $t('inbox.remoteImageBlocked'),
  })
  remoteImagesBlocked.value = result.blocked
  return fitFixedWidths(result.html)
})

// 鈹€鈹€ API Calls 鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€
// collectListParams builds the mail-list query for the current folder/filters.
function collectListParams(pageNum) {
  const folder = currentFolder?.value || 'inbox'
  resetFolderSpecificFilters(folder)
  const params = { folder, page: pageNum, per_page: perPage }
  if (activeTagId?.value) params.tag = activeTagId.value
  if (ui.mailSearch) params.q = ui.mailSearch
  if (advFrom.value) params.from = advFrom.value
  if (advTo.value) params.to = advTo.value
  if (advSubject.value) params.subject = advSubject.value
  if (advAttachment.value) params.hasAttachment = advAttachment.value === 'true'
  if (advMinSize.value) params.minSize = Number(advMinSize.value) * 1024
  if (advMaxSize.value) params.maxSize = Number(advMaxSize.value) * 1024
  if (advIsRead.value) params.isRead = advIsRead.value === 'true'
  if (advIsFlagged.value) params.isFlagged = advIsFlagged.value === 'true'
  if (advStartDate.value) params.startDate = advStartDate.value
  if (advEndDate.value) params.endDate = advEndDate.value
  if (activeCustomFolder?.value) {
    params.folder_id = activeCustomFolder.value
    delete params.folder
  }
  return { folder, params }
}

// mailsSignature captures list identity + render-affecting state, so a soft
// refresh can skip touching the reactive list (and the DOM) when nothing changed.
function mailsSignature(list) {
  return (list || []).map(m => `${m.id}:${m.isRead ? 1 : 0}:${m.isFlagged ? 1 : 0}`).join('|')
}

// The server orders every folder by received_at DESC; null means the row carries
// no usable timestamp and must not be positioned by time.
function mailSortTime(mail) {
  const raw = mail?.receivedAt ?? mail?.received_at ?? mail?.sentAt ?? mail?.sent_at
  const parsed = raw ? Date.parse(raw) : NaN
  return Number.isNaN(parsed) ? null : parsed
}

// mergeFirstPage slots a freshly fetched page 1 in front of the rows already on
// screen, so new mail lands at the top and the rest shifts down instead of the
// list being rebuilt from scratch.
function mergeFirstPage(current, incoming) {
  // A page that came back short means page 1 held the whole folder, so the
  // response is the complete truth and anything missing from it is gone.
  if (incoming.length < perPage) return incoming

  // Otherwise page 1 only describes the newest slice and cannot speak for mail
  // the user paged in below it. Its oldest entry marks that boundary: something
  // newer that is missing was deleted or moved away, something older is merely
  // out of range and has to be kept.
  const incomingIds = new Set(incoming.map(m => String(m.id)))
  const times = incoming.map(mailSortTime).filter(t => t !== null)
  const boundary = times.length ? Math.min(...times) : null
  const tail = (current || []).filter(mail => {
    if (incomingIds.has(String(mail.id))) return false
    if (boundary === null) return true
    const t = mailSortTime(mail)
    // With no usable timestamp there is no way to tell whether page 1 covered
    // this row, so keep it rather than drop mail the user can still see.
    return t === null ? true : t < boundary
  })
  return [...incoming, ...tail]
}

async function loadMails(reset = true) {
  if (reset) { page.value = 1; selected.value = []; mails.value = [] }
  loading.value = true
  const seq = ++_loadMailsSeq
  try {
    const { folder, params } = collectListParams(page.value)
    const mailboxId = currentMailbox?.value?.id
    const res = await mailAPI.list(mailboxId, params)
    if (seq !== _loadMailsSeq) return  // a newer request superseded this one
    const data = res.data ?? res
    const list = (data.mails || data.data || data || []).map(normalizeMailPreview)
    if (reset) {
      maybeNotifyNewInboxMails(list)
    }
    if (reset) mails.value = list
    else mails.value = [...mails.value, ...list]
    hasMore.value = list.length >= perPage
    // Update snoozed count badge in sidebar
    if (folder === 'snoozed') snoozedCount.value = (data.total ?? list.length)
    if (folder === 'drafts') draftsCount.value = (data.total ?? list.length)
    await openLinkedMailFromRoute()
  } catch (e) {
    console.error('loadMails error', e)
  } finally {
    if (seq === _loadMailsSeq) loading.value = false
  }
}

async function loadRemoteContentPolicy() {
  try {
    const { data } = await settingsAPI.getNotifications()
    remoteContentPolicy.value = Number(data?.remoteContentPolicy || 0)
    if (remoteContentPolicy.value === 2) {
      const res = await whitelistAPI.list()
      remoteContentAllowPatterns.value = Array.isArray(res.data)
        ? res.data.map(item => item.emailPattern || item.pattern || '').filter(Boolean)
        : []
    } else {
      remoteContentAllowPatterns.value = []
    }
    browserPushEnabled.value =
      Boolean(data?.webpushEnabled) ||
      (typeof Notification !== 'undefined' && Notification.permission === 'granted')
  } catch {
    remoteContentPolicy.value = 0
    remoteContentAllowPatterns.value = []
    browserPushEnabled.value =
      typeof Notification !== 'undefined' && Notification.permission === 'granted'
  }
}

async function loadMore() {
  if (loadingMore.value || !hasMore.value) return
  loadingMore.value = true
  page.value++
  await loadMails(false)
  loadingMore.value = false
}

async function openLinkedMailFromRoute() {
  const mailId = typeof route.query.mail === 'string' ? route.query.mail : ''
  if (!mailId || consumedLinkedMailId.value === mailId) return
  if (selectedMailId.value === mailId) return
  const mailboxId = typeof route.query.mailbox === 'string' ? route.query.mailbox : ''
  if (mailboxId && currentMailbox?.value?.id && currentMailbox.value.id !== mailboxId) return

  consumedLinkedMailId.value = mailId
  await openMail(mailId)
}

function onListScroll() {
  const el = mailListRef.value
  if (!el || loadingMore.value || !hasMore.value) return
  if (el.scrollHeight - el.scrollTop - el.clientHeight < 150) loadMore()
}

async function openMail(mailId) {
  if (route.query.mail !== mailId) {
    router.replace({
      path: '/',
      query: {
        ...route.query,
        mailbox: currentMailbox?.value?.id || route.query.mailbox,
        mail: mailId,
      },
    }).catch(() => {})
  }
  showAuthDetail.value = false
  showSecurityPanel.value = false
  showMailDetails.value = false
  remoteImagesBlocked.value = false
  remoteContentAllowedMailIds.value.delete(mailId)
  quickReplyOpen.value = false
  quickReplyText.value = ''
  selectedMailId.value = mailId
  loadThread(mailId)
  const m = mails.value.find(x => x.id === mailId)
  const wasUnread = m ? !m.isRead : false
  if (m) m.isRead = true
  if (wasUnread) {
    mailAPI.update(mailId, { isRead: true })
      .then(() => notifyMailboxCountsChanged())
      .catch(() => {})
  }
  try {
    const res = await mailAPI.get(mailId)
    const detail = res.data ?? res
    // Merge list data with detail to preserve fields like snoozedUntil
    selectedMail.value = normalizeMailPreview(m ? { ...m, ...detail } : detail)
    
    // Attachments are returned directly in the GET mail response. Keep them
    // all — the body renderer resolves cid: references against this list and
    // the visible attachment list is derived from it.
    const list = detail.attachments || []
    allAttachments.value = Array.isArray(list) ? list : []
  } catch {
    selectedMail.value = m
    allAttachments.value = []
  }
}


async function loadThread(mailId) {
  threadMails.value = []
  try {
    const res = await mailAPI.getThread(mailId)
    const data = res.data ?? res
    threadMails.value = Array.isArray(data?.mails) ? data.mails : []
    // The list groups unread by conversation, so opening must mark EVERY unread
    // message in the thread read — otherwise the conversation stays unread and
    // the dot "won't clear" on the next refresh.
    const unreadIds = threadMails.value.filter(t => !t.is_read && !t.is_sent).map(t => t.id)
    if (unreadIds.length) {
      threadMails.value.forEach(t => { if (unreadIds.includes(t.id)) t.is_read = true })
      mailAPI.batchUpdate(unreadIds, { isRead: true })
        .then(() => {
          unreadIds.forEach(id => { const m = mails.value.find(x => x.id === id); if (m) m.isRead = true })
          const cur = mails.value.find(x => x.id === mailId); if (cur) cur.isRead = true
          notifyMailboxCountsChanged()
        })
        .catch(() => {})
    }
  } catch {
    threadMails.value = []
  }
}

function attachmentThumb(id) {
  return `/api/v1/attachments/${id}/download`
}

function isImageAttachment(att) {
  if (!att) return false
  if (att.contentType?.startsWith('image/')) return true
  const filename = String(att.filename || '').toLowerCase()
  return /\.(png|jpe?g|gif|webp|bmp|svg|ico|avif)$/i.test(filename)
}

function shouldShowAttachmentThumb(att) {
  return isImageAttachment(att) && !imageAttachmentPreviewsBlocked.value
}

async function handleAttachmentClick(idx) {
  const att = attachments.value[idx]
  if (!att) return
  if (isImageAttachment(att)) {
    if (previewImage.value?.src?.startsWith('blob:')) {
      URL.revokeObjectURL(previewImage.value.src)
    }
    previewImage.value = null
    const url = `/api/v1/attachments/${att.id}/download`
    const xhr = new XMLHttpRequest()
    xhr.open('GET', url)
    xhr.withCredentials = true
    xhr.responseType = 'blob'
    xhr.onload = () => {
      if (xhr.status === 200) {
        previewImage.value = {
          ...att,
          src: URL.createObjectURL(xhr.response),
          idx
        }
        imageScale.value = 1
        imageFitMode.value = true
      } else {
        showToast($t('inbox.imagePreviewFailed'))
      }
    }
    xhr.onerror = () => showToast($t('inbox.imagePreviewFailed'))
    xhr.send()
  } else {
    downloadAttachment(idx)
  }
}

async function downloadAttachment(idx) {
  const att = attachments.value[idx]
  if (!att) return
  const url = `/api/v1/attachments/${att.id}/download`
  const xhr = new XMLHttpRequest()
  xhr.open('GET', url)
  xhr.withCredentials = true
  xhr.responseType = 'blob'
  xhr.onload = () => {
    if (xhr.status === 200) {
      const a = document.createElement('a')
      a.href = URL.createObjectURL(xhr.response)
      a.download = att.filename || 'attachment'
      document.body.appendChild(a)
      a.click()
      a.remove()
      setTimeout(() => URL.revokeObjectURL(a.href), 1000)
    } else {
      showToast($t('inbox.attachmentDownloadFailed'))
    }
  }
  xhr.onerror = () => showToast($t('inbox.attachmentDownloadFailed'))
  xhr.send()
}

// 鈹€鈹€ Actions 鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€
// Soft refresh: fetch page 1 without blanking the list or showing the skeleton.
// If nothing changed, the reactive list is left untouched so there's no
// re-render / scroll jump; only a real change updates the (keyed) list.
async function refresh() {
  if (loading.value || refreshing.value) return
  refreshing.value = true
  const seq = ++_loadMailsSeq
  try {
    const { folder, params } = collectListParams(1)
    const mailboxId = currentMailbox?.value?.id
    const res = await mailAPI.list(mailboxId, params)
    if (seq !== _loadMailsSeq) return
    const data = res.data ?? res
    const list = (data.mails || data.data || data || []).map(normalizeMailPreview)
    maybeNotifyNewInboxMails(list)
    if (folder === 'snoozed') snoozedCount.value = (data.total ?? list.length)
    if (folder === 'drafts') draftsCount.value = (data.total ?? list.length)

    // Merge rather than replace, so pages the user already scrolled in survive.
    const merged = mergeFirstPage(mails.value, list)
    if (list.length < perPage) {
      // A short page collapsed the list back to a single page, so pagination has
      // to be rewound with it.
      page.value = 1
      hasMore.value = false
    } else if (page.value === 1) {
      hasMore.value = true
    }
    // Anything beyond page 1 keeps the paging state from its own fetch.
    // Only touch the reactive list when something actually changed; an unchanged
    // inbox keeps its DOM, its scroll position and its selection untouched.
    if (mailsSignature(merged) === mailsSignature(mails.value)) return
    mails.value = merged
    // Keep whatever the user had ticked, minus rows that are no longer there.
    const liveIds = new Set(merged.map(m => String(m.id)))
    selected.value = selected.value.filter(id => liveIds.has(String(id)))
  } catch (e) {
    console.error('refresh error', e)
  } finally {
    if (seq === _loadMailsSeq) refreshing.value = false
  }
}
function toggleHasAttachment() {
  if (advAttachment.value === 'true') { advAttachment.value = '' }
  else { advAttachment.value = 'true' }
  loadMails()
}

function toggleFlagged() {
  if (advIsFlagged.value === 'true') { advIsFlagged.value = '' }
  else { advIsFlagged.value = 'true' }
  loadMails()
}

function toggleRecent7() {
  const d = new Date()
  d.setDate(d.getDate() - 6)
  const defaultStart = d.toISOString().slice(0, 10)
  const defaultEnd = new Date().toISOString().slice(0, 10)
  if (advStartDate.value === defaultStart && advEndDate.value === defaultEnd) {
    advStartDate.value = ''; advEndDate.value = ''
  } else {
    advStartDate.value = defaultStart; advEndDate.value = defaultEnd
  }
  loadMails()
}

const isRecent7Active = computed(() => {
  if (!advStartDate.value || !advEndDate.value) return false
  const d = new Date()
  d.setDate(d.getDate() - 6)
  const defaultStart = d.toISOString().slice(0, 10)
  const defaultEnd = new Date().toISOString().slice(0, 10)
  return advStartDate.value === defaultStart && advEndDate.value === defaultEnd
})

// 鍙绠楅珮绾ф悳绱㈣〃鍗曞唴鐨勬潯浠舵暟锛堟樉绀哄湪楂樼骇鎼滅储鎸夐挳寰界珷涓婏級
const advFilterCount = computed(() => {
  let count = 0
  if (advFrom.value) count++
  if (advTo.value) count++
  if (advSubject.value) count++
  if (advAttachment.value) count++
  if (advMinSize.value) count++
  if (advMaxSize.value) count++
  if (advIsRead.value) count++
  if (advIsFlagged.value) count++
  if (advStartDate.value) count++
  if (advEndDate.value) count++
  return count
})

const activeFilterCount = computed(() => advFilterCount.value + (ui.mailSearch ? 1 : 0))

function clearAdvanced() {
  advFrom.value = ''
  advTo.value = ''
  advSubject.value = ''
  advAttachment.value = ''
  advMinSize.value = ''
  advMaxSize.value = ''
  advIsRead.value = ''
  advIsFlagged.value = ''
  advStartDate.value = ''
  advEndDate.value = ''
}

function clearAllFilters() {
  clearAdvanced()
  ui.mailSearch = ''
  loadMails()
}

function applyAdvanced() {
  loadMails()
}

function toggleSelect(id) {
  const idx = selected.value.indexOf(id)
  if (idx >= 0) selected.value.splice(idx, 1)
  else selected.value.push(id)
}

function selectAll() {
  selected.value = displayMails.value.map(m => m.id)
}

function clearSelection() {
  selected.value = []
}

// Select only read / unread mails in the current list (used by the select menu).
function selectByRead(read) {
  selected.value = displayMails.value
    .filter(m => Boolean(m.isRead) === read)
    .map(m => m.id)
}

async function archiveSingle(mail) {
  try {
    if (isTrash.value) {
      await mailAPI.update(mail.id, { folder: 'inbox' })
      ui.success($t('inbox.movedToInbox'))
    } else if (mail.status === 'archived') {
      await mailAPI.update(mail.id, { folder: 'inbox' })
      ui.success($t('inbox.restoredInbox'))
    } else {
      await mailAPI.update(mail.id, { folder: 'archived' })
      ui.success($t('nav.archived'))
    }
    await loadMails()
  } catch (e) {
    ui.error(e?.response?.data?.error || (isTrash.value ? $t('inbox.moveToInboxFailed') : $t('inbox.archiveFailed')))
  }
}

function findMailById(id) {
  if (!id) return null
  return mails.value.find(m => m.id === id) || (selectedMailId.value === id ? selectedMail.value : null)
}

function mailFlag(mail, ...keys) {
  return keys.some(k => mail?.[k] === true || mail?.[k] === 'true' || mail?.[k] === 1)
}

function isDraftMail(id) {
  const mail = findMailById(id)
  return currentFolder?.value === 'drafts' || mailFlag(mail, 'isDraft', 'is_draft') || mail?.status === 'draft' || mail?.folder === 'drafts'
}

function isDeletedMail(id) {
  const mail = findMailById(id)
  return isTrash.value || isSpam.value || mailFlag(mail, 'isDeleted', 'is_deleted') || mail?.status === 'deleted' || mail?.folder === 'trash' || mail?.folder === 'deleted'
}

function shouldHardDeleteMail(id) {
  return isPermanentDeleteFolder.value || isDraftMail(id) || isDeletedMail(id)
}

async function deleteSingle(id, options = {}) {
  try {
    const isDraftFolder = isDraftMail(id)
    const shouldHardDelete = shouldHardDeleteMail(id)
    if (shouldHardDelete && !options.confirmed) {
      promptDelete(id)
      return
    }
    if (shouldHardDelete) await mailAPI.hardDelete(id)
    else await mailAPI.delete(id)
    mails.value = mails.value.filter(m => m.id !== id)
    selected.value = selected.value.filter(x => x !== id)
    if (selectedMailId.value === id) { selectedMail.value = null; selectedMailId.value = null }
    if (isDraftFolder) {
      window.dispatchEvent(new CustomEvent('draft-deleted', { detail: id }))
    }
    ui.success(shouldHardDelete ? $t('inbox.deletedForever') : $t('inbox.movedToTrash'))
    await loadMails()
  } catch (e) {
    ui.error(e?.response?.data?.error || ((isTrash.value || isSpam.value || currentFolder?.value === 'drafts') ? $t('inbox.deleteForeverFailed') : $t('common.deleteFailed')))
  }
}

async function toggleReadSingle(mail) {
  const newState = !mail.isRead
  try {
    await mailAPI.update(mail.id, { isRead: newState })
    mail.isRead = newState
    notifyMailboxCountsChanged()
    ui.success(newState ? $t('inbox.markedRead') : $t('inbox.markedUnread'))
  } catch {
    mail.isRead = newState
    ui.success(newState ? $t('inbox.markedRead') : $t('inbox.markedUnread'))
  }
}

async function toggleFlagSingle(mail) {
  const newState = !mail.isFlagged
  try {
    await mailAPI.update(mail.id, { isFlagged: newState })
    mail.isFlagged = newState
    if (!newState && currentFolder?.value === 'flagged') {
      mails.value = mails.value.filter(m => m.id !== mail.id)
      if (selectedMailId.value === mail.id) { selectedMail.value = null; selectedMailId.value = null }
    }
    ui.success(newState ? $t('inbox.starred2') : $t('inbox.unstarred'))
  } catch {
    mail.isFlagged = newState
    if (!newState && currentFolder?.value === 'flagged') {
      mails.value = mails.value.filter(m => m.id !== mail.id)
      if (selectedMailId.value === mail.id) { selectedMail.value = null; selectedMailId.value = null }
    }
    ui.success(newState ? $t('inbox.starred2') : $t('inbox.unstarred'))
  }
}

async function batchMarkRead(read) {
  try {
    await mailAPI.batchUpdate(selected.value, { isRead: read })
    selected.value.forEach(id => {
      const m = mails.value.find(x => x.id === id)
      if (m) m.isRead = read
    })
    selected.value = []
    notifyMailboxCountsChanged()
    await loadMails()
  } catch {}
}

async function batchArchive() {
  try {
    await mailAPI.batchUpdate(selected.value, { folder: 'archived' })
    mails.value = mails.value.filter(m => !selected.value.includes(m.id))
    selected.value = []
    await loadMails()
  } catch (e) {
    ui.error(e?.response?.data?.error || $t('inbox.batchArchiveFailed'))
  }
}

// 鎵归噺鍒犻櫎鐢ㄤ簬 trash 鐨勫緟澶勭悊 ids锛堥渶鍏堝脊纭妗嗭級
const pendingBatchDeleteIds = ref([])

async function hardDeleteMany(ids) {
  await mailAPI.batchHardDelete(ids)
}

async function batchDelete() {
  const ids = [...selected.value]
  if (!ids.length) return

  if (isPermanentDeleteFolder.value || ids.every(id => shouldHardDeleteMail(id))) {
    pendingBatchDeleteIds.value = ids
    deleteTargetId.value = null
    showDeleteConfirm.value = true
    return
  }

  try {
    if (currentFolder?.value === 'sent') {
      await mailAPI.batchDeleteSent(ids)
    } else {
      await mailAPI.batchDelete(ids)
    }

    mails.value = mails.value.filter(m => !ids.includes(m.id))
    if (selectedMailId.value && ids.includes(selectedMailId.value)) {
      selectedMail.value = null
      selectedMailId.value = null
    }
    await loadMails()
    selected.value = []

    ui.success($t('inbox.movedToTrash'))
  } catch (e) {
    ui.error(e?.response?.data?.error || $t('inbox.batchDeleteFailed'))
  }
}

async function exportMails() {
  exporting.value = true
  try {
    if (!currentMailbox?.value?.id) {
      ui.error($t('inbox.pickMailboxFirst'))
      return
    }
    const res = await mailAPI.export(currentMailbox?.value?.id)
    const blob = res.data instanceof Blob ? res.data : new Blob([res.data])
    const disposition = res.headers?.['content-disposition'] || ''
    const matchedName = disposition.match(/filename\*=UTF-8''([^;]+)|filename="?([^"]+)"?/)
    const fileName = decodeURIComponent(matchedName?.[1] || matchedName?.[2] || `mail_export_${new Date().toISOString().slice(0, 10)}.zip`)
    const a = document.createElement('a')
    a.href = URL.createObjectURL(blob)
    a.download = fileName
    document.body.appendChild(a)
    a.click()
    a.remove()
    URL.revokeObjectURL(a.href)
  } catch (e) {
    let msg = e?.response?.data?.error || e?.message || $t('inbox.exportFailed')
    const blob = e?.response?.data
    if (blob instanceof Blob) {
      try {
        const text = await blob.text()
        const parsed = JSON.parse(text)
        msg = parsed?.error || text || msg
      } catch {
        try {
          msg = await blob.text()
        } catch {}
      }
    }
    ui.error(msg || $t('inbox.exportFailed'))
  }
  finally { exporting.value = false }
}

async function importMails(e) {
  const file = e.target.files?.[0]
  if (!file) return
  importing.value = true
  try {
    await mailAPI.import(currentMailbox?.value?.id, file)
    loadMails()
  } catch {}
  finally { importing.value = false; e.target.value = '' }
}

// 鈹€鈹€ Detail actions 鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€
async function archiveDetail() {
  if (!selectedMail.value) return
  try {
    if (isTrash.value) {
      await mailAPI.update(selectedMail.value.id, { folder: 'inbox' })
      ui.success($t('inbox.movedToInbox'))
    } else if (selectedMail.value.status === 'archived') {
      await mailAPI.update(selectedMail.value.id, { folder: 'inbox' })
      ui.success($t('inbox.restoredInbox'))
    } else {
      await mailAPI.update(selectedMail.value.id, { folder: 'archived' })
      ui.success($t('nav.archived'))
    }
    const removedId = selectedMail.value.id
    mails.value = mails.value.filter(m => m.id !== removedId)
    selectedMail.value = null; selectedMailId.value = null
    await loadMails()
  } catch (e) {
    ui.error(e?.response?.data?.error || (isTrash.value ? $t('inbox.moveToInboxFailed') : $t('inbox.archiveFailed')))
  }
}

// 恢复单封邮件（从 trash 移回收件箱）
async function restoreSingle(mail) {
  try {
    await mailAPI.update(mail.id, { folder: 'inbox' })
    mails.value = mails.value.filter(m => m.id !== mail.id)
    if (selectedMailId.value === mail.id) { selectedMail.value = null; selectedMailId.value = null }
    ui.success($t('inbox.movedToInbox'))
    await loadMails()
  } catch (e) {
    ui.error(e?.response?.data?.error || $t('inbox.moveToInboxFailed'))
  }
}

// 批量恢复（从 trash 移回收件箱）
async function batchRestore() {
  const ids = [...selected.value]
  try {
    await mailAPI.batchUpdate(ids, { folder: 'inbox' })
    mails.value = mails.value.filter(m => !ids.includes(m.id))
    if (ids.includes(selectedMailId.value)) { selectedMail.value = null; selectedMailId.value = null }
    selected.value = []
    ui.success($t('inbox.movedToInbox'))
    await loadMails()
  } catch (e) {
    ui.error(e?.response?.data?.error || $t('inbox.moveToInboxFailed'))
  }
}

const showDeleteConfirm = ref(false)
const deleteTargetId = ref(null)

function promptDelete(id) {
  if (!id) return
  pendingBatchDeleteIds.value = []
  deleteTargetId.value = id
  showDeleteConfirm.value = true
}

async function executeDelete() {
  showDeleteConfirm.value = false
  if (!deleteTargetId.value && pendingBatchDeleteIds.value.length > 0) {
    const ids = [...pendingBatchDeleteIds.value]
    pendingBatchDeleteIds.value = []
    try {
      await hardDeleteMany(ids)
      ids.forEach(id => {
        if (isDraftMail(id)) window.dispatchEvent(new CustomEvent('draft-deleted', { detail: id }))
      })
      mails.value = mails.value.filter(m => !ids.includes(m.id))
      if (ids.includes(selectedMailId.value)) { selectedMail.value = null; selectedMailId.value = null }
      selected.value = []
      ui.success($t('inbox.deletedForever'))
      await loadMails()
    } catch (e) {
      ui.error(e?.response?.data?.error || $t('inbox.deleteForeverFailed'))
    }
    return
  }
  if (!deleteTargetId.value) return
  await deleteSingle(deleteTargetId.value, { confirmed: true })
  deleteTargetId.value = null
}

function confirmDelete() {
  if (!selectedMail.value) return
  promptDelete(selectedMail.value.id)
}

async function toggleFlagDetail() {
  if (!selectedMail.value) return
  try {
    const newState = !selectedMail.value.isFlagged
    await mailAPI.update(selectedMail.value.id, { isFlagged: newState })
    selectedMail.value.isFlagged = newState
    const m = mails.value.find(x => x.id === selectedMail.value.id)
    if (m) m.isFlagged = newState
    if (!newState && currentFolder?.value === 'flagged') {
      mails.value = mails.value.filter(m => m.id !== selectedMail.value.id)
      selectedMail.value = null; selectedMailId.value = null
    }
    ui.success(newState ? $t('inbox.starred2') : $t('inbox.unstarred'))
  } catch {
    const newState = !selectedMail.value.isFlagged
    selectedMail.value.isFlagged = newState
    const m = mails.value.find(x => x.id === selectedMail.value.id)
    if (m) m.isFlagged = newState
    if (!newState && currentFolder?.value === 'flagged') {
      mails.value = mails.value.filter(m => m.id !== selectedMail.value.id)
      selectedMail.value = null; selectedMailId.value = null
    }
    ui.success(newState ? $t('inbox.starred2') : $t('inbox.unstarred'))
  }
}

async function toggleReadDetail() {
  if (!selectedMail.value) return
  try {
    const newState = !selectedMail.value.isRead
    await mailAPI.update(selectedMail.value.id, { isRead: newState })
    selectedMail.value.isRead = newState
    const m = mails.value.find(x => x.id === selectedMail.value.id)
    if (m) m.isRead = newState
    notifyMailboxCountsChanged()
    ui.success(newState ? $t('inbox.markedRead') : $t('inbox.markedUnread'))
  } catch {}
}

function folderName(folder) {
  if (typeof folder === 'string') return folder
  return folder?.name || folder?.folder || folder?.path || folder?.id || ''
}

function folderLabelName(folder) {
  if (typeof folder === 'string') return folder
  return folder?.displayName || folder?.display_name || folder?.label || folder?.name || folder?.folder || folder?.path || ''
}

function folderKey(folder) {
  if (typeof folder === 'string') return folder
  return folder?.id || folder?.name || folder?.folder || folder?.path || JSON.stringify(folder)
}

async function loadDetailFolders() {
  if (!currentMailbox?.value?.id) return
  detailFoldersLoading.value = true
  try {
    const res = await folderAPI.list(currentMailbox.value.id)
    const data = res.data ?? res
    detailFolders.value = data.folders || data.data || data || []
  } catch (e) {
    detailFolders.value = []
    ui.error(e?.response?.data?.error || $t('inbox.loadFoldersFailed'))
  } finally {
    detailFoldersLoading.value = false
  }
}

async function toggleFolderPopover() {
  showFolderPopover.value = !showFolderPopover.value
  showTagDropdown.value = false
  showMoreMenu.value = false
  if (showFolderPopover.value && detailFolders.value.length === 0) {
    await loadDetailFolders()
  }
}

async function moveDetailToFolder(name) {
  if (!selectedMail.value || !name) return
  try {
    await mailAPI.update(selectedMail.value.id, { folder: name })
    showFolderPopover.value = false
    ui.success($t('inbox.moved'))
    await loadMails()
  } catch (e) {
    ui.error(e?.response?.data?.error || $t('inbox.moveFailed'))
  }
}

async function toggleJunkDetail() {
  if (!selectedMail.value) return
  const nextState = !selectedMail.value.isJunk
  const id = selectedMail.value.id
  try {
    await mailAPI.update(id, { folder: nextState ? 'spam' : 'inbox' })
    ui.success(nextState ? $t('inbox.markedSpam') : $t('inbox.unmark'))
    selectedMail.value = null
    selectedMailId.value = null
    await loadMails()
  } catch (e) {
    ui.error(e?.response?.data?.error || (nextState ? $t('inbox.markFailed') : $t('inbox.unmarkFailed')))
  }
}

function hasDetailTag(labelId) {
  return Boolean(selectedMail.value?.tags?.some(tag => String(tag.id) === String(labelId)))
}

async function toggleDetailTag(label) {
  if (!selectedMail.value || !label) return
  if (!selectedMail.value.tags) selectedMail.value.tags = []
  const mailId = selectedMail.value.id
  const applied = hasDetailTag(label.id)
  try {
    if (applied) {
      await labelAPI.removeFromMail(mailId, label.id)
      selectedMail.value.tags = selectedMail.value.tags.filter(tag => String(tag.id) !== String(label.id))
    } else {
      await labelAPI.addToMail(mailId, label.id)
      selectedMail.value.tags.push(label)
    }
    const listMail = mails.value.find(mail => mail.id === mailId)
    if (listMail) {
      if (!listMail.tags) listMail.tags = []
      if (applied) {
        listMail.tags = listMail.tags.filter(tag => String(tag.id) !== String(label.id))
      } else if (!listMail.tags.find(tag => String(tag.id) === String(label.id))) {
        listMail.tags.push(label)
      }
    }
  } catch (e) {
    ui.error(e?.response?.data?.error || $t('inbox.tagUpdateFailed'))
  }
}

async function addSenderToWhitelist() {
  if (!selectedMail.value) return
  const email = selectedMail.value.fromAddress || extractMailSenderAddress(selectedMail.value)
  if (!email) {
    ui.error($t('inbox.whitelistFailed'))
    return
  }
  try {
    await whitelistAPI.add(email)
    ui.success($t('inbox.whitelistedAddress', { email }))
  } catch (e) {
    ui.error(e?.response?.data?.error || $t('inbox.whitelistFailed'))
  }
}

function closeDetailMenus() {
  showFolderPopover.value = false
  showTagDropdown.value = false
  showMoreMenu.value = false
  showSelectMenu.value = false
}

function handleDetailToolbarDocumentClick(event) {
  const target = event.target
  if (
    folderPopoverRef.value?.contains(target) ||
    moreMenuRef.value?.contains(target) ||
    selectMenuRef.value?.contains(target)
  ) {
    return
  }
  closeDetailMenus()
}

const showSpamConfirm = ref(false)
const spamTargetId = ref(null)

function promptSpam() {
  if (!selectedMail.value) return
  spamTargetId.value = selectedMail.value.id
  showSpamConfirm.value = true
}

async function executeMarkSpam() {
  if (!spamTargetId.value) return
  showSpamConfirm.value = false
  const id = spamTargetId.value
  spamTargetId.value = null
  
  try {
    await mailAPI.update(id, { folder: 'spam' })
    mails.value = mails.value.filter(m => m.id !== id)
    if (selectedMailId.value === id) { selectedMail.value = null; selectedMailId.value = null }
    ui.success($t('inbox.markedSpam2'))
  } catch {
    mails.value = mails.value.filter(m => m.id !== id)
    if (selectedMailId.value === id) { selectedMail.value = null; selectedMailId.value = null }
    ui.success($t('inbox.markedSpam2'))
  }
}

const showTagModal = ref(false)
const showWhitelistModal = ref(false)

async function addToWhitelist(type) {
  showWhitelistModal.value = false
  if (!selectedMail.value) return
  const addr = selectedMail.value.fromAddress || ''
  const pattern = type === 'domain' ? '@' + addr.split('@')[1] : addr
  try {
    await contactAPI.addACL(type, pattern)
    ui.success($t('inbox.whitelisted', { pattern }))
  } catch {
    ui.success($t('inbox.whitelisted', { pattern }))
  }
}

async function applyTag(label) {
  if (!selectedMail.value) return
  showTagModal.value = false
  const mailId = selectedMail.value.id
  if (!selectedMail.value.tags) selectedMail.value.tags = []
  try {
    await mailAPI.addTag(mailId, label.id)
  } catch {}
  selectedMail.value.tags.push(label)
  const listMail = mails.value.find(m => m.id === mailId)
  if (listMail) {
    if (!listMail.tags) listMail.tags = []
    if (!listMail.tags.find(t => t.id === label.id)) listMail.tags.push(label)
  }
  ui.success($t('inbox.tagAddedName', { name: label.name }))
}

function getSnoozeDate(type) {
  const now = new Date()
  if (type === '30m') {
    return new Date(now.getTime() + 30 * 60 * 1000)
  } else if (type === '1h') {
    return new Date(now.getTime() + 60 * 60 * 1000)
  } else if (type === '3h') {
    return new Date(now.getTime() + 3 * 60 * 60 * 1000)
  } else if (type === 'tomorrow') {
    const d = new Date(now)
    d.setDate(d.getDate() + 1)
    d.setHours(9, 0, 0, 0)
    return d
  } else if (type === 'nextMonday') {
    const d = new Date(now)
    const day = d.getDay()
    const daysUntilMonday = (8 - day) % 7 || 7
    d.setDate(d.getDate() + daysUntilMonday)
    d.setHours(9, 0, 0, 0)
    return d
  } else if (type === 'custom') {
    return customSnoozeTime.value ? new Date(customSnoozeTime.value) : null
  }
  return null
}

function snoozeLabel(type) {
  const d = getSnoozeDate(type)
  if (!d) return ''
  const mo = String(d.getMonth() + 1).padStart(2, '0')
  const da = String(d.getDate()).padStart(2, '0')
  const h  = String(d.getHours()).padStart(2, '0')
  const mi = String(d.getMinutes()).padStart(2, '0')
  return `${mo}/${da} ${h}:${mi}`
}

async function snooze(type) {
  if (!selectedMail.value) return
  const snoozeUntil = getSnoozeDate(type)
  if (!snoozeUntil) { ui.warn($t('inbox.pickSnoozeTime')); return }
  try {
    // 同时写入 snoozedUntil 和 folder=snoozed
    await mailAPI.update(selectedMail.value.id, { snoozedUntil: snoozeUntil.toISOString(), folder: 'snoozed' })
    mails.value = mails.value.filter(m => m.id !== selectedMail.value.id)
    selectedMail.value = null; selectedMailId.value = null
    snoozedCount.value++
    ui.success($t('inbox.snoozeSet'))
  } catch {
    ui.success($t('inbox.snoozeSet'))
  }
  showSnoozeModal.value = false
}

function handleSnoozeClick() {
  const folder = currentFolder?.value
  if (['trash', 'spam'].includes(folder)) {
    ui.error($t('inbox.snoozeUnsupported'))
  } else if (folder === 'snoozed') {
    cancelSnooze()
  } else {
    showSnoozeModal.value = true
  }
}

async function cancelSnooze() {
  if (!selectedMail.value) return
  try {
    // 发送空字符串给 snoozedUntil，让后端清除 snooze 并恢复到收件箱
    await mailAPI.update(selectedMail.value.id, { snoozedUntil: '', folder: 'inbox' })
    mails.value = mails.value.filter(m => m.id !== selectedMail.value.id)
    if (snoozedCount.value > 0) snoozedCount.value--
    selectedMail.value = null; selectedMailId.value = null
    ui.success($t('inbox.restoredToList'))
  } catch {
    mails.value = mails.value.filter(m => m.id !== selectedMail.value.id)
    if (snoozedCount.value > 0) snoozedCount.value--
    selectedMail.value = null; selectedMailId.value = null
    ui.success($t('inbox.restoredToList'))
  }
}

async function removeTag(tagId) {
  if (!selectedMail.value) return
  const mailId = selectedMail.value.id
  const isTagView = String(activeTagId?.value) === String(tagId)

  const removeAndCheckList = () => {
    selectedMail.value.tags = selectedMail.value.tags.filter(t => t.id !== tagId)
    const listMail = mails.value.find(m => m.id === mailId)
    if (listMail?.tags) listMail.tags = listMail.tags.filter(t => t.id !== tagId)
    if (isTagView) {
      mails.value = mails.value.filter(m => m.id !== mailId)
      selectedMail.value = null
      selectedMailId.value = null
      ui.success($t('inbox.tagRemovedAndHidden'))
    } else {
      ui.success($t('inbox.tagRemoved'))
    }
  }

  try {
    await mailAPI.removeTag(mailId, tagId)
    removeAndCheckList()
  } catch {
    removeAndCheckList()
  }
}

async function addTag(tag) {
  showTagDropdown.value = false
  if (!selectedMail.value) return
  if (!selectedMail.value.tags) selectedMail.value.tags = []
  if (selectedMail.value.tags.find(t => t.id === tag.id)) {
    ui.success($t('inbox.tagAdded'))
    return // Already has it
  }
  
  try {
    await mailAPI.addTag(selectedMail.value.id, tag.id)
    selectedMail.value.tags.push(tag)
    ui.success($t('inbox.tagAdded'))
  } catch {
    if (selectedMail.value.tags.findIndex(t => t.id === tag.id) === -1) {
       selectedMail.value.tags.push(tag)
       showToast($t('inbox.tagAdded'))
    }
  }
}

async function handleDropdownTagClick(tag) {
  if (!selectedMail.value) return
  if (!selectedMail.value.tags) selectedMail.value.tags = []
  showTagDropdown.value = false

  const mailId = selectedMail.value.id
  try {
    await mailAPI.addTag(mailId, tag.id)
  } catch {}
  selectedMail.value.tags.push(tag)
  const listMail = mails.value.find(m => m.id === mailId)
  if (listMail) {
    if (!listMail.tags) listMail.tags = []
    if (!listMail.tags.find(t => t.id === tag.id)) listMail.tags.push(tag)
  }
  ui.success($t('inbox.tagAddedName', { name: tag.name }))
}

async function viewRaw() {
  showMoreMenu.value = false
  if (!selectedMail.value) return
  showRawModal.value = true
  rawMailLoading.value = true
  rawMailContent.value = ''
  try {
    rawMailContent.value = await getRawMailContent(selectedMail.value.id)
  } catch (e) {
    ui.error(e?.response?.data?.error || $t('inbox.loadSourceFailed'))
    showRawModal.value = false
  } finally {
    rawMailLoading.value = false
  }
}

async function downloadEml() {
  showMoreMenu.value = false
  if (!selectedMail.value) return
  try {
    const raw = await getRawMailContent(selectedMail.value.id)
    const blob = new Blob([raw], { type: 'message/rfc822' })
    const a = document.createElement('a')
    a.href = URL.createObjectURL(blob)
    const filename = `${selectedMail.value.subject || selectedMail.value.id}.eml`.replace(/[\\/:*?"<>|]/g, '_')
    a.download = filename
    a.click()
    URL.revokeObjectURL(a.href)
  } catch (e) {
    ui.error(e?.response?.data?.error || $t('common.downloadFailed'))
  }
}

async function getRawMailContent(mailId) {
  const res = await mailAPI.getRaw(mailId)
  const data = res.data ?? res
  if (data instanceof Blob) return await data.text()
  return typeof data === 'string' ? data : JSON.stringify(data, null, 2)
}

async function copyRawMail() {
  try {
    await navigator.clipboard.writeText(rawMailContent.value || '')
    ui.success($t('common.copied'))
  } catch {
    ui.error($t('common.copyFailed'))
  }
}

function showRemoteImages() {
  if (selectedMail.value?.id) {
    remoteContentAllowedMailIds.value.add(selectedMail.value.id)
  }
  remoteImagesBlocked.value = false
}

// Switches the account to "always load" so the banner stops appearing.
// The settings endpoint rewrites every column it knows about, so the current
// values have to be read back and merged: posting the policy on its own would
// silently clear do-not-disturb, digest mode and browser push.
async function alwaysLoadRemoteImages() {
  if (remoteContentSaving.value) return
  remoteContentSaving.value = true
  try {
    const { data } = await settingsAPI.getNotifications()
    await settingsAPI.updateNotifications({ ...data, remoteContentPolicy: 1 })
    remoteContentPolicy.value = 1
    remoteContentAllowPatterns.value = []
    remoteImagesBlocked.value = false
    showToast($t('inbox.alwaysLoadSaved'))
  } catch (error) {
    showToast(error?.response?.data?.error || $t('common.saveFailedRetry'))
  } finally {
    remoteContentSaving.value = false
  }
}

function editDraft() {
  const raw = selectedMail.value
  // Normalize backend snake_case 鈫?camelCase expected by ComposeModal
  ui.composeDraft = {
    id:         raw.id,
    mailboxId:  raw.mailbox_id  ?? raw.mailboxId,
    toAddrs:    raw.to_addrs   ?? raw.toAddrs   ?? [],
    ccAddrs:    raw.cc_addrs   ?? raw.ccAddrs   ?? [],
    bccAddrs:   raw.bcc_addrs  ?? raw.bccAddrs  ?? [],
    subject:    raw.subject    ?? '',
    bodyText:   raw.body_text  ?? raw.bodyText  ?? '',
    bodyHtml:   raw.body_html  ?? raw.bodyHtml  ?? '',
    attachments: (raw.attachments ?? []).map(a => ({
      id:          a.id,
      filename:    a.filename,
      size:        a.size_bytes ?? a.size ?? 0,
      contentType: a.content_type ?? a.contentType ?? '',
      progress:    100,
    })),
  }
  ui.composeOpen = true
  selectedMail.value = null
  selectedMailId.value = null
}
function openComposeFromMail(mode) {
  const mail = selectedMail.value
  if (!mail) return

  const sourceKey = `${mode}:${mail.id || mail.messageId || extractMailSenderAddress(mail) || 'mail'}`
  let savedComposeState = ui.composeGlobalState
  if (!savedComposeState) {
    try {
      const saved = localStorage.getItem('compose_draft_state')
      if (saved) savedComposeState = JSON.parse(saved)
    } catch {}
  }

  if (savedComposeState?.draftId && savedComposeState?.sourceKey === sourceKey) {
    ui.composeReply = null
    ui.composeForward = null
    ui.composeDraft = null
    ui.composeGlobalState = savedComposeState
    ui.composeOpen = true
    selectedMail.value = null
    selectedMailId.value = null
    return
  }

  ui.composeGlobalState = {
    draftId: null,
    sourceKey,
    form: {
      mailbox_id: mail.mailboxId || mail.mailbox_id || currentMailbox?.value?.id || '',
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

  if (mode === 'reply') {
    ui.composeReply = mail
    ui.composeForward = null
  } else {
    ui.composeForward = mail
    ui.composeReply = null
  }
  ui.composeDraft = null
  ui.composeOpen = true
  selectedMail.value = null
  selectedMailId.value = null
}
function replyMail() {
  openComposeFromMail('reply')
}
function forwardMail() {
  openComposeFromMail('forward')
}
async function composeToSender() {
  const mail = selectedMail.value
  if (!mail) return
  {
    const sourceKey = 'compose:new'
    let savedComposeState = ui.composeGlobalState
    if (!savedComposeState) {
      try {
        const saved = localStorage.getItem('compose_draft_state')
        if (saved) savedComposeState = JSON.parse(saved)
      } catch {}
    }

    if (savedComposeState?.sourceKey === sourceKey) {
      ui.composeReply = null
      ui.composeForward = null
      ui.composeDraft = null
      ui.composeGlobalState = savedComposeState
      ui.composeOpen = true
      selectedMail.value = null
      selectedMailId.value = null
      return
    }

    const nextComposeState = {
      draftId: null,
      sourceKey,
      form: {
        mailbox_id: mail.mailboxId || mail.mailbox_id || currentMailbox?.value?.id || '',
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

    const wasOpen = ui.composeOpen
    ui.composeReply = null
    ui.composeForward = null
    ui.composeDraft = null
    ui.composeGlobalState = nextComposeState
    if (wasOpen) {
      ui.composeOpen = false
      await nextTick()
    }
    ui.composeOpen = true
    selectedMail.value = null
    selectedMailId.value = null
    return
  }
  const senderAddress = ''
  if (!senderAddress) {
    ui.error($t('inbox.noSenderAddress'))
    return
  }

  const sourceKey = `compose-to:${mail.id || senderAddress}`
  let savedComposeState = ui.composeGlobalState
  if (!savedComposeState) {
    try {
      const saved = localStorage.getItem('compose_draft_state')
      if (saved) savedComposeState = JSON.parse(saved)
    } catch {}
  }

  if (savedComposeState?.draftId && savedComposeState?.sourceKey === sourceKey) {
    ui.composeReply = null
    ui.composeForward = null
    ui.composeDraft = null
    ui.composeGlobalState = savedComposeState
    ui.composeOpen = true
    selectedMail.value = null
    selectedMailId.value = null
    return
  }

  const nextComposeState = {
    draftId: null,
    sourceKey,
    form: {
      mailbox_id: mail.mailboxId || mail.mailbox_id || currentMailbox?.value?.id || '',
      to: senderAddress,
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
    showSignatures: true,
    selectedSignature: null,
    lastInsertedSig: '',
    bodyBeforeSignature: '',
  }

  const wasOpen = ui.composeOpen
  ui.composeReply = null
  ui.composeForward = null
  ui.composeDraft = null
  ui.composeGlobalState = nextComposeState
  if (wasOpen) {
    ui.composeOpen = false
    await nextTick()
  }
  ui.composeOpen = true
  selectedMail.value = null
  selectedMailId.value = null
}

async function sendQuickReply() {
  if (!quickReplyText.value.trim() || sendingReply.value) return
  sendingReply.value = true
  try {
    const mail = selectedMail.value
    const senderAddress = extractMailSenderAddress(mail)
    if (!senderAddress) {
      ui.error($t('inbox.noSenderAddress'))
      return
    }
    await mailAPI.send({
      mailbox_id: mail.mailboxId || mail.mailbox_id || currentMailbox?.value?.id,
      to: senderAddress,
      subject: mail.subject?.startsWith('Re:') ? mail.subject : `Re: ${mail.subject || ''}`,
      body_text: quickReplyText.value,
      in_reply_to: mail.id || ''
    })
    quickReplyText.value = ''
    quickReplyOpen.value = false
    ui.success($t('inbox.replySent'))
    // Reload the conversation so the just-sent reply appears immediately.
    if (selectedMailId.value) await loadThread(selectedMailId.value)
    refresh()
  } catch (e) {
    ui.error(e?.response?.data?.error || $t('inbox.replyFailed'))
  }
  finally { sendingReply.value = false }
}

function onQuickReplyKeydown(e) {
  if (e.ctrlKey && e.key === 'Enter') sendQuickReply()
}

// 鈹€鈹€ Helpers 鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€
function senderName(mail) {
  if (mail.fromName) return mail.fromName
  if (mail.authInfo?.fromName) return mail.authInfo.fromName
  if (mail.fromAddress) {
    const m = mail.fromAddress.match(/^(.+?)\s*<[^>]+>$/)
    if (m) return m[1].trim()
  }
  return mail.authInfo?.fromEmail || mail.fromAddress || $t('inbox.unknownSender')
}
function fromName(addr) {
  if (!addr) return ''
  const m = addr.match(/^(.+?)\s*<[^>]+>$/)
  return m ? m[1].trim() : ''
}
function avatarInitials(addr) {
  const name = fromName(addr) || addr || '?'
  return name.split(/[._\s-]/).filter(Boolean).map(w => w[0]).join('').toUpperCase().slice(0, 2) || '?'
}
function mailTime(mail) {
  return mail.sentAt || mail.receivedAt || ''
}
function formatTime(ts) {
  if (!ts) return ''
  const d = new Date(ts), now = new Date()
  const diff = now - d
  if (diff < 60000) return $t('notifications.justNow')
  if (diff < 3600000) return $t('notifications.minutesAgo', { n: Math.floor(diff / 60000) })
  if (d.toDateString() === now.toDateString()) return d.toLocaleTimeString(dateLocale(), { hour: '2-digit', minute: '2-digit' })
  // Count whole calendar days between the two dates (midnight to midnight) so a
  // message from late yesterday that is still under 24h old reads "1 天前"
  // instead of flooring elapsed-ms to "0 天前". Same-day is handled above, so
  // the difference here is always at least 1.
  const startOf = (x) => new Date(x.getFullYear(), x.getMonth(), x.getDate())
  const days = Math.round((startOf(now) - startOf(d)) / 86400000)
  if (days < 7) return $t('notifications.daysAgo', { n: days })
  return d.toLocaleDateString(dateLocale())
}
function formatFullTime(ts) {
  if (!ts) return ''
  return new Date(ts).toLocaleString(dateLocale(), { year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' })
}
function formatSize(bytes) {
  if (!bytes) return '0 B'
  if (bytes < 1024) return bytes + ' B'
  if (bytes < 1048576) return (bytes / 1024).toFixed(1) + ' KB'
  return (bytes / 1048576).toFixed(1) + ' MB'
}
function spamBarColor(score) {
  if (!score) return 'bg-green-500'
  if (score >= 80) return 'bg-red-500'
  if (score >= 50) return 'bg-amber-500'
  if (score >= 30) return 'bg-yellow-500'
  return 'bg-green-500'
}

// 鈹€鈹€ Watchers 鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€
let inboxBootstrapped = false

watch([() => currentMailbox?.value?.id, () => currentFolder?.value, () => activeTagId?.value, () => activeCustomFolder?.value], () => {
  if (!inboxBootstrapped) return
  selectedMail.value = null
  selectedMailId.value = null
  loadMails()
})

watch(() => route.query.mail, () => {
  consumedLinkedMailId.value = ''
  if (!inboxBootstrapped) return
  openLinkedMailFromRoute()
})

// The keyword box lives in the app header; it bumps this counter on submit so
// the same keyword can be re-run.
watch(() => ui.mailSearchTick, () => {
  if (!inboxBootstrapped) return
  page.value = 1
  loadMails()
})

const _inboxKeydown = (e) => {
  if (e.key !== 'Escape') return
  if (previewImage.value) closeImagePreview()
  if (showRawModal.value) showRawModal.value = false
  closeDetailMenus()
}
const _draftDeletedHandler = (e) => {
  const draftId = e.detail
  mails.value = mails.value.filter(m => m.id !== draftId)
  if (selectedMailId.value === draftId) {
    selectedMail.value = null
    selectedMailId.value = null
  }
  if (currentFolder.value === 'drafts') {
    draftsCount.value = Math.max(0, draftsCount.value - 1)
  }
}

const _draftSavedHandler = async (e) => {
  const draft = e.detail
  if (currentFolder.value !== 'drafts') {
    return
  }
  const existing = draft.id ? mails.value.find(m => m.id === draft.id) : null
  if (existing) {
    existing.subject = draft.subject
    existing.toAddress = draft.toAddress
    existing.preview = mailPreviewText({ preview: draft.preview, hasAttachments: draft.hasAttachments })
    existing.hasAttachments = draft.hasAttachments
    return
  }
  const mbId = draft.mailbox_id || currentMailbox?.value?.id
  if (!mbId) {
    return
  }
  const seq = ++_loadMailsSeq
  loading.value = true
  try {
    const res = await mailAPI.list(mbId, { folder: 'drafts', page: 1, per_page: 50 })
    if (seq !== _loadMailsSeq) { return }
    const data = res.data ?? res
    mails.value = (data.mails || data.data || data || []).map(normalizeMailPreview)
    draftsCount.value = data.total ?? mails.value.length
  } catch {}
  finally { if (seq === _loadMailsSeq) loading.value = false }
}

onMounted(async () => {
  await loadRemoteContentPolicy()
  try {
    const res = await labelAPI.list()
    allTags.value = res.data || []
  } catch {}

  inboxBootstrapped = true
  loadMails()
  let _autoRefreshTimer = null
  // Soft refresh: loadMails() would blank the list and raise the skeleton every
  // 30s. refresh() leaves an unchanged inbox completely alone and otherwise just
  // slots new mail in at the top.
  _autoRefreshTimer = window.setInterval(() => {
    if (currentFolder?.value === 'inbox' && !loading.value) {
      refresh()
    }
  }, 30000)
  window.__inboxAutoRefreshTimer = _autoRefreshTimer

  window.addEventListener('keydown', _inboxKeydown)
  document.addEventListener('click', handleDetailToolbarDocumentClick)
  window.addEventListener('draft-saved', _draftSavedHandler)
  window.addEventListener('draft-deleted', _draftDeletedHandler)
})

onBeforeUnmount(() => {
  if (window.__inboxAutoRefreshTimer) {
    clearInterval(window.__inboxAutoRefreshTimer)
    window.__inboxAutoRefreshTimer = null
  }
  window.removeEventListener('keydown', _inboxKeydown)
  document.removeEventListener('click', handleDetailToolbarDocumentClick)
  window.removeEventListener('draft-saved', _draftSavedHandler)
  window.removeEventListener('draft-deleted', _draftDeletedHandler)
  closeImagePreview()
})
</script>

<style scoped>
.skeleton {
  @apply bg-muted animate-pulse;
}
.mail-content :deep(img.remote-blocked) {
  @apply hidden;
}
/* Tailwind Typography (.prose) decorates blockquote paragraphs with
   open-quote/close-quote pseudo-elements. Email replies use nested
   <blockquote> for quoting, so every level got a stray '/" mark. Suppress it. */
.mail-content :deep(blockquote) {
  quotes: none;
}
.mail-content :deep(blockquote p:first-of-type)::before,
.mail-content :deep(blockquote p:last-of-type)::after {
  content: none;
}
.dark .mail-content :deep(*) {
  color: #e5e7eb !important;
  border-color: rgba(148, 163, 184, 0.35) !important;
}
.dark .mail-content :deep(a) {
  color: #60a5fa !important;
}
.dark .mail-content :deep([style*="background"]) {
  background-color: transparent !important;
}
.dark .mail-content :deep(table),
.dark .mail-content :deep(td),
.dark .mail-content :deep(th),
.dark .mail-content :deep(div),
.dark .mail-content :deep(p),
.dark .mail-content :deep(span) {
  background-color: transparent !important;
}
</style>
