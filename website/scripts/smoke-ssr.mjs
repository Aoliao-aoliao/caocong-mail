// Smoke test: render every route with the SSR renderer in both locales so
// template/runtime errors surface without needing a browser.
// Run: pnpm smoke
import { createServer } from 'vite'
import { createSSRApp } from 'vue'
import { renderToString } from 'vue/server-renderer'
import { createMemoryHistory, createRouter } from 'vue-router'

const vite = await createServer({ server: { middlewareMode: true }, appType: 'custom' })

const { routes } = await vite.ssrLoadModule('/src/router/routes.js')
const App = (await vite.ssrLoadModule('/src/App.vue')).default
// main.js is not executed here, so directives it registers have to be wired up
// again or every template using them renders a resolve warning.
const { reveal } = await vite.ssrLoadModule('/src/directives/reveal.js')

const paths = ['/', '/features', '/business', '/security', '/pricing', '/developers', '/voucher', '/legal/terms', '/legal/privacy', '/nope']
let failed = 0

for (const locale of ['zh', 'en']) {
  const i18n = await vite.ssrLoadModule('/src/i18n/index.js')
  i18n.locale.value = locale
  for (const path of paths) {
    const app = createSSRApp(App)
    const router = createRouter({ history: createMemoryHistory(), routes })
    app.use(router)
    app.directive('reveal', reveal)
    await router.push(path)
    await router.isReady()
    try {
      const html = await renderToString(app)
      const chars = html.length
      if (chars < 2000) throw new Error(`suspiciously small render (${chars} chars)`)
      console.log(`ok   ${locale} ${path.padEnd(16)} ${chars} chars`)
    } catch (err) {
      failed++
      console.error(`FAIL ${locale} ${path}: ${err.message}`)
    }
  }
}

await vite.close()
process.exit(failed ? 1 : 0)
