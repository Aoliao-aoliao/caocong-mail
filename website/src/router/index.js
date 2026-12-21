import { createRouter, createWebHistory } from 'vue-router'
import { routes } from './routes.js'

// Header is sticky, so hash targets need to clear it.
const HEADER_OFFSET = 88

const router = createRouter({
  history: createWebHistory(),
  routes,
  scrollBehavior(to, from, savedPosition) {
    if (savedPosition) return savedPosition
    if (to.hash) return { el: to.hash, top: HEADER_OFFSET, behavior: 'smooth' }
    return { top: 0 }
  },
})

export default router
