import { defineStore } from 'pinia'
import { ref } from 'vue'
import { notificationAPI } from '@/api'

// Badge freshness only needs to be roughly right; a minute keeps the request
// volume negligible while still surfacing new items without a reload.
const POLL_MS = 60_000

export const useNotificationStore = defineStore('notifications', () => {
  const unread = ref(0)
  const items = ref([])
  const total = ref(0)
  const loading = ref(false)

  let timer = null

  async function refreshUnread() {
    try {
      const res = await notificationAPI.unreadCount()
      unread.value = res.data?.count ?? 0
    } catch {
      // A failed badge poll is not worth surfacing to the user.
    }
  }

  async function load(page = 1, pageSize = 20) {
    loading.value = true
    try {
      const res = await notificationAPI.list({ page, pageSize })
      items.value = res.data?.items ?? []
      total.value = res.data?.total ?? 0
    } finally {
      loading.value = false
    }
  }

  async function markRead(item) {
    if (item.read) return
    item.read = true
    unread.value = Math.max(0, unread.value - 1)
    try {
      await notificationAPI.markRead(item.id, item.kind)
    } catch {
      // Put the badge back if the server rejected it.
      item.read = false
      refreshUnread()
    }
  }

  async function markAllRead() {
    items.value.forEach((i) => { i.read = true })
    unread.value = 0
    try {
      await notificationAPI.markAllRead()
    } catch {
      refreshUnread()
    }
  }

  function startPolling() {
    if (timer) return
    refreshUnread()
    timer = setInterval(refreshUnread, POLL_MS)
  }

  function stopPolling() {
    if (timer) {
      clearInterval(timer)
      timer = null
    }
  }

  // Called on logout so a new session never inherits the previous badge.
  function reset() {
    stopPolling()
    unread.value = 0
    items.value = []
    total.value = 0
  }

  return {
    unread, items, total, loading,
    refreshUnread, load, markRead, markAllRead,
    startPolling, stopPolling, reset
  }
})
