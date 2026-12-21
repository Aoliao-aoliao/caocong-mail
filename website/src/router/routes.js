// Route table kept separate from router creation so it can be imported in
// environments without `window` (SSR smoke rendering, tests).
//
// The homepage is eagerly imported so it renders in the same paint as the
// header and footer — a lazy chunk causes a visible flash where only the
// chrome is visible while the page downloads. Less-trafficked pages stay
// lazy to keep the initial bundle small.
import HomePage from '@/pages/HomePage.vue'

export const routes = [
  { path: '/', name: 'home', component: HomePage, meta: { titleKey: 'meta.titles.home' } },
  { path: '/features', name: 'features', component: () => import('@/pages/FeaturesPage.vue'), meta: { titleKey: 'meta.titles.features' } },
  { path: '/business', name: 'business', component: () => import('@/pages/BusinessPage.vue'), meta: { titleKey: 'meta.titles.business' } },
  { path: '/security', name: 'security', component: () => import('@/pages/SecurityPage.vue'), meta: { titleKey: 'meta.titles.security' } },
  { path: '/pricing', name: 'pricing', component: () => import('@/pages/PricingPage.vue'), meta: { titleKey: 'meta.titles.pricing' } },
  { path: '/developers', name: 'developers', component: () => import('@/pages/DevelopersPage.vue'), meta: { titleKey: 'meta.titles.developers' } },
  // Direct-visit only (e.g. shared in a promo message) — deliberately not linked from nav/footer.
  { path: '/voucher', name: 'voucher', component: () => import('@/pages/VoucherPage.vue'), meta: { titleKey: 'meta.titles.voucher' } },
  { path: '/legal/terms', name: 'terms', component: () => import('@/pages/LegalTermsPage.vue'), meta: { titleKey: 'meta.titles.terms' } },
  { path: '/legal/privacy', name: 'privacy', component: () => import('@/pages/LegalPrivacyPage.vue'), meta: { titleKey: 'meta.titles.privacy' } },
  { path: '/:pathMatch(.*)*', name: 'not-found', component: () => import('@/pages/NotFoundPage.vue'), meta: { titleKey: 'meta.titles.notFound' } },
]

export default routes
