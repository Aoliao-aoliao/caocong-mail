import { translate as $t } from '@/i18n'
import { ref, watch, computed } from 'vue'
import api from '@/api'

/**
 * useMailboxCheck
 * Matches seek.li's useMailboxCheck-rTTEViyr.js
 * 
 * Usage: const { status, message } = useMailboxCheck(localRef, domainRef)
 * 
 * status values:
 *   '' - idle (empty input)
 *   'checking' - debouncing / fetching
 *   'available' - address is free
 *   'taken' - address already in use
 *   'invalid' - format error
 *   'error' - network/server error
 */
export function useMailboxCheck(local, domain) {
  const status = ref('')
  const message = ref('')
  let timer = null

  const EMAIL_RE = /^[a-z0-9]([a-z0-9._-]*[a-z0-9])?$/

  async function check() {
    const l = (typeof local === 'object' ? local.value : local).trim().toLowerCase()
    const d = (typeof domain === 'object' ? domain.value : domain).trim()

    if (!l) { status.value = ''; message.value = ''; return }

    if (!EMAIL_RE.test(l) || l.includes('..')) {
      status.value = 'invalid'
      message.value = $t('mailboxes.badFormat')
      return
    }

    status.value = 'checking'
    message.value = $t('mailboxes.checking')

    try {
      const res = await api.get('/mailboxes/check', { params: { address: `${l}${d}` } })
      const data = res.data ?? res
      if (data.available) {
        status.value = 'available'
        message.value = $t('mailboxes.available')
      } else {
        status.value = 'taken'
        message.value = $t('mailboxes.taken')
      }
    } catch (e) {
      status.value = 'error'
      message.value = e?.response?.data?.message || $t('mailboxes.checkFailed')
    }
  }

  function scheduleCheck() {
    clearTimeout(timer)
    const l = (typeof local === 'object' ? local.value : local).trim()
    if (!l) { status.value = ''; message.value = ''; return }
    status.value = 'checking'
    timer = setTimeout(check, 500)
  }

  // watch reactive refs
  if (typeof local === 'object' && local.value !== undefined) {
    watch(local, scheduleCheck)
  }
  if (typeof domain === 'object' && domain.value !== undefined) {
    watch(domain, scheduleCheck)
  }

  return { status, message }
}
