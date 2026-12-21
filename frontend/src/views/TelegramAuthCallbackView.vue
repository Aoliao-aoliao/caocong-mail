<template>
  <div class="min-h-screen flex items-center justify-center bg-background px-4">
    <div class="w-full max-w-sm rounded-xl border border-border bg-card p-6 text-center">
      <div class="mx-auto h-10 w-10 animate-spin rounded-full border-2 border-border border-t-primary"></div>
      <p class="mt-4 text-sm text-muted-foreground">{{ $t('auth.tgAuthFinishing') }}</p>
    </div>
  </div>
</template>

<script setup>
import { translate as $t } from '@/i18n'
import { onMounted } from 'vue'
import { useRoute } from 'vue-router'

const route = useRoute()

function parseTelegramAuthResult() {
  const hash = window.location.hash || ''
  const match = hash.match(/[#&]tgAuthResult=([A-Za-z0-9\-_+=/]*)/)
  if (!match) return null

  try {
    let data = match[1].replace(/-/g, '+').replace(/_/g, '/')
    const padding = data.length % 4
    if (padding > 0) data += '='.repeat(4 - padding)
    return JSON.parse(window.atob(data))
  } catch {
    return null
  }
}

onMounted(() => {
  const state = typeof route.query.state === 'string' ? route.query.state : ''
  const authData = parseTelegramAuthResult()

  window.opener?.postMessage(
    {
      type: 'nodemail:telegram-auth',
      state,
      authData,
      error: authData ? '' : $t('auth.tgAuthCancelled'),
    },
    window.location.origin,
  )

  window.close()
})
</script>
