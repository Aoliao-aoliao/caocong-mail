import { createApp, watch } from 'vue'
import App from './App.vue'
import router from './router/index.js'
import { reveal } from './directives/reveal.js'
import { locale, setDocumentTitle, syncDocumentLang } from './i18n/index.js'
import './style.css'

syncDocumentLang()

router.afterEach((to) => {
  setDocumentTitle(to.meta?.titleKey)
})

// The title is locale-dependent, so it has to be rewritten on every toggle too.
watch(locale, () => {
  setDocumentTitle(router.currentRoute.value.meta?.titleKey)
})

createApp(App).use(router).directive('reveal', reveal).mount('#app')
