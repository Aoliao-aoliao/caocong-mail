import { createApp } from 'vue'
import { createPinia } from 'pinia'
import App from './App.vue'
import router from './router'
import { translate, syncDocumentLang } from './i18n'
import './assets/styles/main.css'

// Vite emits this event when a page that stayed open across a deployment asks
// for a code-split asset that no longer exists. Router-level recovery normally
// handles it; this is the fallback for preload failures outside route changes.
window.addEventListener('vite:preloadError', (event) => {
  event.preventDefault()
  const retryKey = 'nodemail:stale-bundle-retry'
  let previous = null
  try {
    previous = JSON.parse(sessionStorage.getItem(retryKey) || 'null')
  } catch {
    sessionStorage.removeItem(retryKey)
  }
  const target = window.location.href
  const now = Date.now()
  if (previous?.target === target && now - Number(previous.at || 0) < 30_000) return
  sessionStorage.setItem(retryKey, JSON.stringify({ target, at: now }))
  // Let router.onError redirect to the intended route first when applicable.
  window.setTimeout(() => window.location.reload(), 0)
})

const app = createApp(App)
// Exposed globally so every template can call $t('key') without an import.
app.config.globalProperties.$t = translate
syncDocumentLang()

app.use(createPinia())
app.use(router)
app.mount('#app')
