<template>
  <div class="p-4 md:p-6">
    <div class="mx-auto max-w-3xl">
      <div class="mb-5 flex items-center justify-between gap-3">
        <div>
          <h1 class="text-xl font-semibold">{{ $t('notifications.title') }}</h1>
          <p class="mt-1 text-sm text-muted-foreground">{{ $t('notifications.subtitle') }}</p>
        </div>
        <button v-if="store.unread > 0" type="button" class="btn btn-secondary px-4 text-sm"
                @click="store.markAllRead()">
          {{ $t('notifications.markAllRead') }}
        </button>
      </div>

      <div v-if="store.loading && !store.items.length"
           class="rounded-lg border border-border bg-card p-10 text-center text-sm text-muted-foreground">
        {{ $t('common.loading') }}
      </div>

      <div v-else-if="!store.items.length"
           class="rounded-lg border border-border bg-card p-12 text-center">
        <svg class="mx-auto mb-3 h-10 w-10 text-muted-foreground/40" fill="none" stroke="currentColor"
             viewBox="0 0 24 24" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">
          <path d="M18 8A6 6 0 0 0 6 8c0 7-3 9-3 9h18s-3-2-3-9"/>
          <path d="M13.73 21a2 2 0 0 1-3.46 0"/>
        </svg>
        <p class="text-sm text-muted-foreground">{{ $t('notifications.empty') }}</p>
      </div>

      <ul v-else class="space-y-2">
        <li v-for="item in store.items" :key="item.kind + item.id"
            :class="['rounded-lg border bg-card p-4 transition-colors',
                     item.read ? 'border-border' : 'border-primary/40 bg-primary/[0.03]']">
          <div class="flex items-start gap-3">
            <span :class="['mt-0.5 flex h-8 w-8 flex-shrink-0 items-center justify-center rounded-full', iconTone(item.type)]">
              <svg class="h-4 w-4" fill="none" stroke="currentColor" viewBox="0 0 24 24"
                   stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                <template v-if="item.type === 'announcement'">
                  <path d="M11 5.882V19.24a1.76 1.76 0 01-3.417.592l-2.147-6.15M18 13a3 3 0 100-6M5.436 13.683A4.001 4.001 0 017 6h1.832c4.1 0 7.625-1.234 9.168-3v14c-1.543-1.766-5.067-3-9.168-3H7a3.988 3.988 0 01-1.564-.317z"/>
                </template>
                <template v-else-if="item.type === 'mailbox_transfer'">
                  <polyline points="17 1 21 5 17 9"/><path d="M3 11V9a4 4 0 0 1 4-4h14"/>
                  <polyline points="7 23 3 19 7 15"/><path d="M21 13v2a4 4 0 0 1-4 4H3"/>
                </template>
                <template v-else>
                  <circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/>
                </template>
              </svg>
            </span>

            <div class="min-w-0 flex-1">
              <div class="flex flex-wrap items-center gap-2">
                <h2 :class="['text-sm', item.read ? 'text-foreground/80' : 'font-semibold text-foreground']">
                  {{ item.title }}
                </h2>
                <span class="rounded bg-accent px-1.5 py-0.5 text-[11px] text-muted-foreground">{{ label(item.type) }}</span>
                <span v-if="!item.read" class="h-1.5 w-1.5 rounded-full bg-primary"></span>
              </div>

              <!-- Announcement bodies are authored as markdown. -->
              <div v-if="item.kind === 'announcement' && item.body"
                   class="prose prose-sm dark:prose-invert mt-2 max-w-none text-sm text-foreground/90"
                   v-html="rendered(item.body)"></div>
              <p v-else-if="item.body" class="mt-1.5 whitespace-pre-wrap text-sm text-muted-foreground">{{ item.body }}</p>

              <div class="mt-2 flex items-center gap-3">
                <span class="text-xs text-muted-foreground/80">{{ when(item.createdAt) }}</span>
                <router-link v-if="item.link" :to="item.link" class="text-xs text-primary hover:underline"
                             @click="store.markRead(item)">
                  {{ $t('notifications.openItem') }}
                </router-link>
                <button v-if="!item.read" type="button" class="text-xs text-muted-foreground hover:text-foreground"
                        @click="store.markRead(item)">
                  {{ $t('notifications.markRead') }}
                </button>
              </div>
            </div>
          </div>
        </li>
      </ul>

      <div v-if="totalPages > 1" class="mt-5 flex items-center justify-center gap-2">
        <button type="button" class="btn btn-secondary px-3 text-sm" :disabled="page <= 1" @click="go(page - 1)">{{ $t('common.prevPage') }}</button>
        <span class="text-sm text-muted-foreground">{{ page }} / {{ totalPages }}</span>
        <button type="button" class="btn btn-secondary px-3 text-sm" :disabled="page >= totalPages" @click="go(page + 1)">{{ $t('common.nextPage') }}</button>
      </div>
    </div>
  </div>
</template>

<script setup>
import { translate as $t, dateLocale } from '@/i18n'
import { ref, computed, onMounted } from 'vue'
import DOMPurify from 'dompurify'
import { marked } from 'marked'
import { useNotificationStore } from '@/stores/notifications'

const store = useNotificationStore()
const page = ref(1)
const pageSize = 20

const totalPages = computed(() => Math.max(1, Math.ceil(store.total / pageSize)))

function go(next) {
  page.value = next
  store.load(next, pageSize)
}

function rendered(body) {
  return DOMPurify.sanitize(marked.parse(body))
}

function label(type) {
  if (type === 'announcement') return $t('notifications.kindAnnouncement')
  if (type === 'mailbox_transfer') return $t('notifications.kindTransfer')
  if (type === 'subscription') return $t('notifications.kindPlan')
  return $t('notifications.title')
}

function iconTone(type) {
  if (type === 'announcement') return 'bg-primary/10 text-primary'
  if (type === 'mailbox_transfer') return 'bg-blue-500/10 text-blue-500'
  return 'bg-amber-500/10 text-amber-500'
}

function when(value) {
  const d = new Date(value)
  return d.toLocaleString(dateLocale(), { hour12: false })
}

onMounted(() => {
  store.load(1, pageSize)
  store.refreshUnread()
})
</script>
