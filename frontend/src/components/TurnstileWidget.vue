<template>
  <div v-if="siteKey">
    <div ref="host" class="flex justify-center"></div>
    <p v-if="failed" class="mt-2 text-center text-xs text-destructive">
      {{ $t('auth.turnstileFailed') }}
    </p>
  </div>
</template>

<script setup>
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'

const props = defineProps({
  siteKey: { type: String, default: '' },
  modelValue: { type: String, default: '' },
})
const emit = defineEmits(['update:modelValue'])

// api.js pulls a second script in asynchronously, so window.turnstile is not
// guaranteed to exist by the time the tag's own load event fires. Cloudflare's
// onload parameter is the only reliable readiness signal.
const READY_CALLBACK = '__caocongMailTurnstileReady'
const SCRIPT_SRC =
  `https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit&onload=${READY_CALLBACK}`

// Shared across every instance: the Cloudflare script must only ever be
// injected once per document, even if both auth forms mount in one session.
let readyPromise = null

function turnstileReady() {
  if (window.turnstile) return Promise.resolve()
  if (readyPromise) return readyPromise
  readyPromise = new Promise((resolve, reject) => {
    window[READY_CALLBACK] = () => resolve()
    const el = document.createElement('script')
    el.src = SCRIPT_SRC
    el.async = true
    el.defer = true
    el.onerror = () => {
      // Drop the cached promise so a later mount can retry the download.
      readyPromise = null
      reject(new Error('turnstile script failed to load'))
    }
    document.head.appendChild(el)
  })
  return readyPromise
}

const host = ref(null)
const failed = ref(false)
let widgetId = null

function clear() {
  if (widgetId !== null && window.turnstile) {
    window.turnstile.remove(widgetId)
  }
  widgetId = null
}

async function render() {
  clear()
  failed.value = false
  if (!props.siteKey || !host.value) return
  try {
    await turnstileReady()
  } catch {
    failed.value = true
    return
  }
  if (!window.turnstile || !host.value) {
    failed.value = true
    return
  }
  widgetId = window.turnstile.render(host.value, {
    sitekey: props.siteKey,
    theme: 'auto',
    language: 'zh-cn',
    callback: (token) => emit('update:modelValue', token),
    // A token is single-use and time-limited; clearing it on expiry keeps the
    // submit button in step with what the backend will actually accept.
    'expired-callback': () => emit('update:modelValue', ''),
    'timeout-callback': () => emit('update:modelValue', ''),
    'error-callback': () => emit('update:modelValue', ''),
  })
}

/** reset issues a fresh challenge, needed after every rejected submit. */
function reset() {
  emit('update:modelValue', '')
  if (widgetId !== null && window.turnstile) window.turnstile.reset(widgetId)
}

defineExpose({ reset })

onMounted(render)
watch(() => props.siteKey, render)
onBeforeUnmount(clear)
</script>
