import { translate as $t } from '@/i18n'
import { defineStore } from 'pinia'
import { ref } from 'vue'

export const useUIStore = defineStore('ui', () => {
  const toasts = ref([])

  let toastId = 0

  function showToast(message, type = 'success', duration = 3000) {
    const id = ++toastId
    toasts.value.push({ id, message, type })

    setTimeout(() => {
      toasts.value = toasts.value.filter(t => t.id !== id)
    }, duration)
  }

  function removeToast(id) {
    toasts.value = id ? toasts.value.filter(t => t.id !== id) : []
  }

  const errorDialog = ref({ open: false, message: '' })

  function closeErrorDialog() {
    errorDialog.value = { open: false, message: '' }
  }

  const confirmDialog = ref({
    open: false,
    title: '',
    message: '',
    confirmText: $t('common.confirmDeleteAction'),
    type: 'danger',
    onConfirm: null
  })

  function showConfirm(title, message, onConfirm, options = {}) {
    confirmDialog.value = {
      open: true,
      title,
      message,
      onConfirm,
      confirmText: options.confirmText || $t('common.confirmDeleteAction'),
      type: options.type || 'danger'
    }
  }

  function closeConfirmDialog() {
    confirmDialog.value = {
      open: false,
      title: '',
      message: '',
      confirmText: $t('common.confirmDeleteAction'),
      type: 'danger',
      onConfirm: null
    }
  }

  function doConfirm() {
    confirmDialog.value.onConfirm?.()
    closeConfirmDialog()
  }

  function toast(message, type = 'success') {
    showToast(message, type)
  }

  function success(message) {
    showToast(message, 'success')
  }

  function error(message) {
    errorDialog.value = { open: true, message }
  }

  function info(message) {
    showToast(message, 'info')
  }

  function warn(message) {
    showToast(message, 'warning')
  }

  // Mail keyword search. The input lives in the app header while the results
  // are rendered by InboxView, so the query is shared here. Typing only updates
  // the text; the tick is what tells the list to reload.
  const mailSearch = ref('')
  const mailSearchTick = ref(0)

  function submitMailSearch() {
    mailSearchTick.value++
  }

  function clearMailSearch() {
    mailSearch.value = ''
    mailSearchTick.value++
  }

  const composeOpen = ref(false)
  const composeReply = ref(null)
  const composeForward = ref(null)
  const composeDraft = ref(null)
  const composeGlobalState = ref(null)
  const pendingNavFolder = ref(null)

  return {
    toasts,
    showToast,
    toast,
    success,
    error,
    info,
    warn,
    removeToast,
    errorDialog,
    closeErrorDialog,
    confirmDialog,
    showConfirm,
    closeConfirmDialog,
    doConfirm,
    mailSearch,
    mailSearchTick,
    submitMailSearch,
    clearMailSearch,
    composeOpen,
    composeReply,
    composeForward,
    composeDraft,
    composeGlobalState,
    pendingNavFolder
  }
})
