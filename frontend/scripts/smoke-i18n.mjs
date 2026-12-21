// Smoke test: SSR-render the views that need no session, in both locales, so
// template and dictionary errors surface without a browser or a backend.
// Run: npm run smoke:i18n
import { createServer } from 'vite'
import { createSSRApp } from 'vue'
import { renderToString } from 'vue/server-renderer'
import { createMemoryHistory, createRouter } from 'vue-router'
import { createPinia } from 'pinia'

// The app is client-only, so stores touch browser globals during setup.
const store = new Map()
globalThis.localStorage = {
  getItem: (k) => (store.has(k) ? store.get(k) : null),
  setItem: (k, v) => store.set(k, String(v)),
  removeItem: (k) => store.delete(k),
}

const vite = await createServer({ server: { middlewareMode: true }, appType: 'custom' })

const i18n = await vite.ssrLoadModule('/src/i18n/index.js')

const views = [
  ['/src/views/LoginView.vue', {}],
  ['/src/views/RegisterView.vue', {}],
  ['/src/views/ForgotPasswordView.vue', {}],
  ['/src/views/LegalView.vue', {}],
]

let failed = 0

for (const locale of ['zh', 'en']) {
  i18n.locale.value = locale
  for (const [path, props] of views) {
    const Component = (await vite.ssrLoadModule(path)).default
    const app = createSSRApp(Component, props)
    app.config.globalProperties.$t = i18n.translate
    app.use(createPinia())
    app.use(createRouter({
      history: createMemoryHistory(),
      routes: [{ path: '/:pathMatch(.*)*', component: { template: '<div/>' } }],
    }))
    try {
      const html = await renderToString(app)
      // The language switcher labels itself "中" in both locales by design.
	  const body = html
		.replace(/<button[^>]*lang="zh-CN"[^>]*>[\s\S]*?<\/button>/g, '')
		.replaceAll('草丛 Mail', '')
      const hasCJK = /[一-龥]/.test(body)
      if (locale === 'en' && hasCJK) throw new Error('Chinese text leaked into the English render')
      if (locale === 'zh' && !hasCJK) throw new Error('Chinese render produced no Chinese text')
      console.log(`ok   ${locale} ${path.replace('/src/views/', '').padEnd(24)} ${html.length} chars`)
    } catch (err) {
      failed++
      console.error(`FAIL ${locale} ${path}: ${err.message}`)
    }
  }
}

// The registration form must mirror the live backend email-verification
// policy. Render both states so a future copy/template change cannot silently
// make a required address look optional (or vice versa).
const RegisterView = (await vite.ssrLoadModule('/src/views/RegisterView.vue')).default
const { useBrandingStore } = await vite.ssrLoadModule('/src/stores/branding.js')
for (const locale of ['zh', 'en']) {
  i18n.locale.value = locale
  for (const emailVerificationEnabled of [true, false]) {
    const pinia = createPinia()
    const branding = useBrandingStore(pinia)
    branding.loaded = true
    branding.registrationEnabled = true
    branding.emailVerificationEnabled = emailVerificationEnabled

    const app = createSSRApp(RegisterView)
    app.config.globalProperties.$t = i18n.translate
    app.use(pinia)
    app.use(createRouter({
      history: createMemoryHistory(),
      routes: [{ path: '/:pathMatch(.*)*', component: { template: '<div/>' } }],
    }))

    try {
      const html = await renderToString(app)
      const emailInput = html.match(/<input(?=[^>]*type="email")[^>]*>/)?.[0] || ''
      const hasRequiredAttribute = /\srequired(?:[=\s>])/.test(emailInput)
      const labelKey = emailVerificationEnabled ? 'auth.emailRequired' : 'auth.emailOptional'
      const hintKey = emailVerificationEnabled ? 'auth.emailRequiredHint' : 'auth.emailHint'
      if (!emailInput) throw new Error('email input was not rendered')
      if (hasRequiredAttribute !== emailVerificationEnabled) {
        throw new Error(`email required=${hasRequiredAttribute}, want ${emailVerificationEnabled}`)
      }
      if (!html.includes(i18n.translate(labelKey))) throw new Error(`${labelKey} was not rendered`)
      if (!html.includes(i18n.translate(hintKey))) throw new Error(`${hintKey} was not rendered`)
      console.log(`ok   ${locale} RegisterView email verification ${emailVerificationEnabled ? 'on' : 'off'}`)
    } catch (err) {
      failed++
      console.error(`FAIL ${locale} RegisterView email verification=${emailVerificationEnabled}: ${err.message}`)
    } finally {
      branding.$dispose()
    }
  }
}

await vite.close()
process.exit(failed ? 1 : 0)
