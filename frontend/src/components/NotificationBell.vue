<template>
  <div class="relative">
    <button type="button"
            class="relative flex h-8 w-8 items-center justify-center rounded-md hover:bg-accent transition-colors"
            :title="$t('notifications.title')"
            @click="toggle">
      <svg class="h-4 w-4 text-muted-foreground" fill="none" stroke="currentColor" viewBox="0 0 24 24"
           stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
        <path d="M18 8A6 6 0 0 0 6 8c0 7-3 9-3 9h18s-3-2-3-9"/>
        <path d="M13.73 21a2 2 0 0 1-3.46 0"/>
      </svg>
      <span v-if="store.unread > 0"
            class="absolute -right-0.5 -top-0.5 flex h-4 min-w-[1rem] items-center justify-center rounded-full bg-destructive px-1 text-[10px] font-semibold leading-none text-destructive-foreground">
        {{ store.unread > 99 ? '99+' : store.unread }}
      </span>
    </button>

    <!-- 点击外部关闭 -->
    <div v-if="open" class="fixed inset-0 z-40" @click="open = false"></div>

    <div v-if="open"
         class="fixed right-2 left-2 top-14 z-50 sm:absolute sm:right-0 sm:left-auto sm:top-full sm:mt-1 sm:w-[22rem] sm:max-w-[calc(100vw-1.5rem)] rounded-lg border border-border bg-card shadow-lg">
      <div class="flex items-center justify-between border-b border-border px-4 py-2.5">
        <span class="text-sm font-medium">{{ $t('notifications.title') }}</span>
        <button v-if="store.unread > 0" type="button"
                class="text-xs text-primary hover:underline"
                @click="store.markAllRead()">
          {{ $t('notifications.markAllRead') }}
        </button>
      </div>

      <div class="max-h-[24rem] overflow-y-auto">
        <div v-if="store.loading" class="px-4 py-8 text-center text-sm text-muted-foreground">{{ $t('common.loading') }}</div>

        <div v-else-if="!store.items.length" class="px-4 py-10 text-center">
          <svg class="mx-auto mb-2 h-8 w-8 text-muted-foreground/50" fill="none" stroke="currentColor"
               viewBox="0 0 24 24" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">
            <path d="M18 8A6 6 0 0 0 6 8c0 7-3 9-3 9h18s-3-2-3-9"/>
            <path d="M13.73 21a2 2 0 0 1-3.46 0"/>
          </svg>
          <p class="text-sm text-muted-foreground">{{ $t('notifications.empty') }}</p>
        </div>

        <ul v-else class="divide-y divide-border">
          <li v-for="item in store.items.slice(0, 10)" :key="item.kind + item.id">
            <button type="button"
                    class="flex w-full items-start gap-3 px-4 py-3 text-left transition-colors hover:bg-accent/50"
                    @click="openItem(item)">
              <span :class="['mt-1 flex h-6 w-6 flex-shrink-0 items-center justify-center rounded-full', iconTone(item.type)]">
                <svg class="h-3.5 w-3.5" fill="none" stroke="currentColor" viewBox="0 0 24 24"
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
              <span class="min-w-0 flex-1">
                <span class="flex items-center gap-2">
                  <span :class="['truncate text-sm', item.read ? 'text-muted-foreground' : 'font-medium text-foreground']">
                    {{ item.title }}
                  </span>
                  <span v-if="!item.read" class="h-1.5 w-1.5 flex-shrink-0 rounded-full bg-primary"></span>
                </span>
                <span v-if="item.body" class="mt-0.5 line-clamp-2 block text-xs text-muted-foreground">{{ plain(item.body) }}</span>
                <span class="mt-1 block text-[11px] text-muted-foreground/80">{{ when(item.createdAt) }}</span>
              </span>
            </button>
          </li>
        </ul>
      </div>

      <div class="border-t border-border px-4 py-2">
        <router-link to="/manage/notifications" class="block text-center text-xs text-primary hover:underline"
                     @click="open = false">
          {{ $t('notifications.viewAll') }}
        </router-link>
      </div>
    </div>
  </div>
</template>

<script setup>
import { translate as $t, dateLocale } from '@/i18n'
import { ref, onMounted, onBeforeUnmount } from 'vue'
import { useRouter } from 'vue-router'
import { useNotificationStore } from '@/stores/notifications'

const store = useNotificationStore()
const router = useRouter()
const open = ref(false)

async function toggle() {
  open.value = !open.value
  if (open.value) {
    // Reload on every open so the panel never shows a stale list.
    await store.load()
    store.refreshUnread()
  }
}

async function openItem(item) {
  await store.markRead(item)
  if (item.link) {
    open.value = false
    router.push(item.link)
  }
}

function iconTone(type) {
  if (type === 'announcement') return 'bg-primary/10 text-primary'
  if (type === 'mailbox_transfer') return 'bg-blue-500/10 text-blue-500'
  return 'bg-amber-500/10 text-amber-500'
}

// Announcement bodies are markdown; the dropdown only has room for a preview,
// so strip the syntax rather than render it here.
function plain(text) {
  return String(text)
    .replace(/[#*_`>~\[\]()]/g, '')
    .replace(/\s+/g, ' ')
    .trim()
}

function when(value) {
  const d = new Date(value)
  const diff = Date.now() - d.getTime()
  const mins = Math.floor(diff / 60000)
  if (mins < 1) return $t('notifications.justNow')
  if (mins < 60) return $t('notifications.minutesAgo', { n: mins })
  const hours = Math.floor(mins / 60)
  if (hours < 24) return $t('notifications.hoursAgo', { n: hours })
  const days = Math.floor(hours / 24)
  if (days < 30) return $t('notifications.daysAgo', { n: days })
  return d.toLocaleDateString(dateLocale())
}

onMounted(() => store.startPolling())
onBeforeUnmount(() => store.stopPolling())
</script>
