<template>
  <button
    type="button"
    class="px-3 py-2 bg-[#0088cc] text-white rounded-md hover:opacity-90 disabled:opacity-50 flex items-center gap-2"
    :disabled="busy || preparing || !telegramConfigured"
    @click="openTelegramPopup"
  >
    <svg class="w-5 h-5" viewBox="0 0 24 24" fill="currentColor">
      <path d="M12 2C6.48 2 2 6.48 2 12s4.48 10 10 10 10-4.48 10-10S17.52 2 12 2zm4.64 6.8c-.15 1.58-.8 5.42-1.13 7.19-.14.75-.42 1-.68 1.03-.58.05-1.02-.38-1.58-.75-.88-.58-1.38-.94-2.23-1.5-.99-.65-.35-1.01.22-1.59.15-.15 2.71-2.48 2.76-2.69a.2.2 0 00-.05-.18c-.06-.05-.14-.03-.21-.02-.09.02-1.49.95-4.22 2.79-.4.27-.76.41-1.08.4-.36-.01-1.04-.2-1.55-.37-.63-.2-1.12-.31-1.08-.66.02-.18.27-.36.74-.55 2.92-1.27 4.86-2.11 5.83-2.51 2.78-1.16 3.35-1.36 3.73-1.36.08 0 .27.02.39.12.1.08.13.19.14.27-.01.06.01.24 0 .38z" />
    </svg>
    {{ busy ? $t('auth.tgLinking') : (preparing ? $t('auth.tgPreparing') : $t('auth.tgLink')) }}
  </button>
</template>

<script setup>
import { translate as $t } from '@/i18n'
import { onMounted, onUnmounted, ref, watch } from 'vue'
import { settingsAPI } from '@/api'
import { appUrl } from '@/utils/appUrl'

const props = defineProps({
  telegramConfigured: {
    type: Boolean,
    default: false,
  },
})

const emit = defineEmits(['bound', 'error'])

const busy = ref(false)
const preparing = ref(false)
const botId = ref('')
let popupWindow = null
let closeTimer = null
let currentState = ''

const TELEGRAM_BIND_STATE_STORAGE_KEY = 'telegram_login_bind_state'

async function prepareTelegramLogin() {
  if (!props.telegramConfigured || botId.value) return
  preparing.value = true
  try {
    const { data } = await settingsAPI.startTelegramBind()
    botId.value = String(data?.botId || '').trim()
  } catch (error) {
    emit('error', error)
  } finally {
    preparing.value = false
  }
}

function makeState() {
  if (window.crypto?.getRandomValues) {
    const bytes = new Uint8Array(16)
    window.crypto.getRandomValues(bytes)
    return Array.from(bytes, (byte) => byte.toString(16).padStart(2, '0')).join('')
  }
  return `${Date.now().toString(36)}${Math.random().toString(36).slice(2)}`
}

function buildTelegramAuthUrl(state) {
  const returnTo = new URL(appUrl('/telegram/auth-callback'))
  returnTo.searchParams.set('state', state)

  const authUrl = new URL('https://oauth.telegram.org/auth')
  authUrl.searchParams.set('bot_id', botId.value)
  authUrl.searchParams.set('origin', window.location.origin)
  authUrl.searchParams.set('request_access', 'write')
  authUrl.searchParams.set('return_to', returnTo.toString())
  return authUrl.toString()
}

function cleanupPopupListener() {
  window.removeEventListener('message', handleTelegramMessage)
  if (closeTimer) {
    window.clearInterval(closeTimer)
    closeTimer = null
  }
  popupWindow = null
}

function reportError(error) {
  emit('error', error instanceof Error ? error : new Error(String(error || $t('auth.tgLinkFailed'))))
}

async function completeTelegramBind(authData) {
  try {
    await settingsAPI.completeTelegramLoginBind(authData)
    emit('bound', authData)
  } catch (error) {
    emit('error', error)
  } finally {
    busy.value = false
    cleanupPopupListener()
  }
}

function handleTelegramMessage(event) {
  if (event.origin === 'https://oauth.telegram.org' || event.origin === 'https://oauth.tg.dev') {
    if (popupWindow && event.source !== popupWindow) return
    let telegramMessage = event.data || {}
    if (typeof telegramMessage === 'string') {
      try {
        telegramMessage = JSON.parse(telegramMessage)
      } catch {
        telegramMessage = {}
      }
    }
    if (telegramMessage.event === 'auth_result' && telegramMessage.result) {
      sessionStorage.removeItem(TELEGRAM_BIND_STATE_STORAGE_KEY)
      completeTelegramBind(telegramMessage.result)
    }
    return
  }

  if (event.origin !== window.location.origin) return
  const message = event.data || {}
  if (message.type !== 'nodemail:telegram-auth') return

  const expectedState = currentState || sessionStorage.getItem(TELEGRAM_BIND_STATE_STORAGE_KEY)
  if (!message.state || !expectedState || message.state !== expectedState) {
    busy.value = false
    cleanupPopupListener()
    reportError(new Error($t('auth.tgStateFailed')))
    return
  }

  sessionStorage.removeItem(TELEGRAM_BIND_STATE_STORAGE_KEY)
  if (message.error) {
    busy.value = false
    cleanupPopupListener()
    reportError(new Error(message.error))
    return
  }

  if (!message.authData) {
    busy.value = false
    cleanupPopupListener()
    reportError(new Error($t('auth.tgNoData')))
    return
  }

  completeTelegramBind(message.authData)
}

async function openTelegramPopup() {
  if (busy.value || preparing.value || !props.telegramConfigured) return
  if (!botId.value) {
    await prepareTelegramLogin()
  }
  if (!botId.value) {
    reportError(new Error($t('auth.tgNotConfigured')))
    return
  }

  busy.value = true
  cleanupPopupListener()
  currentState = makeState()
  sessionStorage.setItem(TELEGRAM_BIND_STATE_STORAGE_KEY, currentState)
  window.addEventListener('message', handleTelegramMessage)

  const width = 550
  const height = 470
  const left = Math.max(0, (window.screen.width - width) / 2) + (window.screen.availLeft || 0)
  const top = Math.max(0, (window.screen.height - height) / 2) + (window.screen.availTop || 0)
  const features = `width=${width},height=${height},left=${left},top=${top},status=0,location=1,menubar=0,toolbar=0`

  popupWindow = window.open(buildTelegramAuthUrl(currentState), `telegram_oauth_bot${botId.value}`, features)
  if (!popupWindow) {
    busy.value = false
    cleanupPopupListener()
    reportError(new Error($t('auth.tgPopupBlocked')))
    return
  }

  popupWindow.focus()
  closeTimer = window.setInterval(() => {
    if (popupWindow?.closed) {
      busy.value = false
      cleanupPopupListener()
    }
  }, 500)
}

onMounted(prepareTelegramLogin)
watch(() => props.telegramConfigured, (configured) => {
  if (configured) prepareTelegramLogin()
  else botId.value = ''
})
onUnmounted(cleanupPopupListener)
</script>
