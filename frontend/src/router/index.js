import { createRouter, createWebHistory } from 'vue-router'

const routes = [
  {
    path: '/login',
    name: 'Login',
    component: () => import('@/views/LoginView.vue')
  },
  {
    path: '/register',
    name: 'Register',
    component: () => import('@/views/RegisterView.vue')
  },
  {
    path: '/forgot-password',
    name: 'ForgotPassword',
    component: () => import('@/views/ForgotPasswordView.vue')
  },
  {
    path: '/legal/:kind(terms|privacy)',
    name: 'LegalDocument',
    component: () => import('@/views/LegalView.vue')
  },
  {
    path: '/onboarding',
    name: 'Onboarding',
    component: () => import('@/views/OnboardingView.vue'),
    meta: { requiresAuth: true }
  },
  {
    path: '/',
    component: () => import('@/layouts/MainLayout.vue'),
    meta: { requiresAuth: true },
    children: [
      {
        path: '',
        name: 'Mail',
        component: () => import('@/views/InboxView.vue')
      },
      {
        path: 'manage',
        children: [
          { path: '', redirect: '/manage/account' },
          {
            path: 'account',
            name: 'Account',
            component: () => import('@/views/SettingsView.vue')
          },
          {
            path: 'mailboxes',
            name: 'Mailboxes',
            component: () => import('@/views/MailboxesView.vue')
          },
          {
            path: 'contacts',
            name: 'Contacts',
            component: () => import('@/views/ContactsView.vue')
          },
          {
            path: 'cleanup',
            name: 'MailCleanup',
            component: () => import('@/views/CleanupView.vue')
          },
          {
            path: 'pending-cleanup',
            name: 'PendingCleanup',
            component: () => import('@/views/CleanupPendingView.vue')
          },
          {
            path: 'rules',
            name: 'Rules',
            component: () => import('@/views/RulesView.vue')
          },
          {
            path: 'sharing',
            name: 'Sharing',
            component: () => import('@/views/SharingView.vue')
          },
          {
            path: 'plan',
            name: 'Plan',
            component: () => import('@/views/PlanView.vue')
          },
          {
            path: 'checkout',
            name: 'Checkout',
            component: () => import('@/views/CheckoutView.vue')
          },
          {
            path: 'billing',
            name: 'Billing',
            component: () => import('@/views/BillingView.vue')
          },
          {
            path: 'organizations',
            name: 'Organizations',
            component: () => import('@/views/OrganizationsView.vue')
          },
          {
            path: 'quarantine',
            name: 'Quarantine',
            component: () => import('@/views/BlockedView.vue')
          },
          {
            path: 'transfers',
            name: 'Transfers',
            component: () => import('@/views/TransferView.vue')
          },
          {
            path: 'notifications',
            name: 'Notifications',
            component: () => import('@/views/NotificationsView.vue')
          },
          {
            path: 'dashboard',
            name: 'Dashboard',
            component: () => import('@/views/StatsView.vue')
          },
          {
            path: 'tickets',
            name: 'Tickets',
            component: () => import('@/views/FeedbackView.vue')
          },
          {
            path: 'tickets/:id',
            name: 'TicketDetail',
            component: () => import('@/views/TicketDetailView.vue')
          },
          {
            path: 'developer',
            name: 'Developer',
            component: () => import('@/views/DeveloperView.vue')
          }
        ]
      }
    ]
  },
  {
    path: '/manage/developer/docs',
    name: 'DeveloperDocs',
    meta: { requiresAuth: true },
    component: () => import('@/views/DeveloperDocsView.vue')
  },
  { path: '/settings', redirect: '/manage/account' },
  { path: '/mailboxes', redirect: '/manage/mailboxes' },
  { path: '/contacts', redirect: '/manage/contacts' },
  { path: '/cleanup', redirect: '/manage/cleanup' },
  { path: '/rules', redirect: '/manage/rules' },
  { path: '/quarantine', redirect: '/manage/quarantine' },
  { path: '/transfers', redirect: '/manage/transfers' },
  { path: '/inbox', redirect: '/' },
  // Legacy Mailu webmail path redirect
  { path: '/webmail', redirect: '/' },
  { path: '/webmail/:path(.*)*', redirect: '/' },
  {
    path: '/admin',
    component: () => import('@/layouts/AdminLayout.vue'),
    meta: { requiresAuth: true, requiresAdmin: true },
    children: [
      { path: '', redirect: '/admin/dashboard' },
      { path: 'dashboard', name: 'AdminDashboard', component: () => import('@/views/admin/DashboardView.vue') },
      { path: 'mailboxes', name: 'AdminMailboxes', component: () => import('@/views/admin/MailboxesView.vue') },
      { path: 'users', name: 'AdminUsers', component: () => import('@/views/admin/UsersView.vue') },
      { path: 'settings', name: 'AdminSettings', component: () => import('@/views/admin/SettingsView.vue') },
      { path: 'announcements', name: 'AdminAnnouncements', component: () => import('@/views/admin/AnnouncementsView.vue') },
      { path: 'domains', name: 'AdminDomains', component: () => import('@/views/admin/DomainsView.vue') },
      { path: 'oauth', name: 'AdminOAuth', component: () => import('@/views/admin/OAuthView.vue') },
      { path: 'tickets', name: 'AdminTickets', component: () => import('@/views/admin/TicketsView.vue') },
      { path: 'audit', name: 'AdminAudit', component: () => import('@/views/admin/AuditView.vue') },
      { path: 'mail-flows', name: 'AdminMailFlows', component: () => import('@/views/admin/MailFlowView.vue') },
      { path: 'blacklists', name: 'AdminBlacklists', component: () => import('@/views/admin/BlacklistView.vue') },
      { path: 'plans', name: 'AdminPlans', component: () => import('@/views/admin/PlansView.vue') },
      { path: 'vouchers', name: 'AdminVouchers', component: () => import('@/views/admin/VouchersView.vue') },
      { path: 'orders', name: 'AdminOrders', component: () => import('@/views/admin/OrdersView.vue') }
    ]
  },
  {
    path: '/oauth/callback/:provider',
    name: 'OAuthCallback',
    component: () => import('@/views/OAuthCallbackView.vue')
  },
  {
    path: '/telegram/auth-callback',
    name: 'TelegramAuthCallback',
    component: () => import('@/views/TelegramAuthCallbackView.vue')
  },
  // Keep the fallback last so every declared application route is considered first.
  { path: '/:pathMatch(.*)*', redirect: '/' }
]

const router = createRouter({
  history: createWebHistory(import.meta.env.BASE_URL),
  routes
})

// An already-open tab can still reference lazy-loaded chunks from the previous
// deployment. If those immutable files have been replaced, Vue Router aborts
// the navigation and a sidebar link appears to do nothing. Reload the requested
// route once so the browser receives the current index and asset manifest.
const staleBundleRetryKey = 'nodemail:stale-bundle-retry'

function isStaleBundleError(error) {
  const message = String(error?.message || error || '')
  return /Failed to fetch dynamically imported module|Importing a module script failed|error loading dynamically imported module|Loading chunk|ChunkLoadError/i.test(message)
}

function reloadForCurrentBundle(target) {
  const normalizedTarget = new URL(target, window.location.origin).href
  let previous = null
  try {
    previous = JSON.parse(sessionStorage.getItem(staleBundleRetryKey) || 'null')
  } catch {
    sessionStorage.removeItem(staleBundleRetryKey)
  }

  const now = Date.now()
  if (previous?.target === normalizedTarget && now - Number(previous.at || 0) < 30_000) return

  sessionStorage.setItem(staleBundleRetryKey, JSON.stringify({ target: normalizedTarget, at: now }))
  window.location.assign(normalizedTarget)
}

router.onError((error, to) => {
  if (!isStaleBundleError(error)) return
  reloadForCurrentBundle(to?.fullPath || window.location.href)
})

router.afterEach(() => {
  sessionStorage.removeItem(staleBundleRetryKey)
})

router.beforeEach((to, from, next) => {
  const userRaw = localStorage.getItem('user')
  let user = null

  if (userRaw) {
    try {
      user = JSON.parse(userRaw)
    } catch {
      localStorage.removeItem('user')
    }
  }

  if (to.meta.requiresAuth && !user) {
    next({ path: '/login', query: to.fullPath && to.fullPath !== '/login' ? { redirect: to.fullPath } : {} })
    return
  }

  if ((to.path === '/login' || to.path === '/register') && user) {
    const redirect = typeof to.query.redirect === 'string' &&
      to.query.redirect.startsWith('/') &&
      !to.query.redirect.startsWith('//')
      ? to.query.redirect
      : '/'
    next(redirect)
    return
  }

  if (to.path === '/onboarding' && user && (user.is_admin === true || user.isAdmin === true)) {
    next('/admin/dashboard')
    return
  }

  if (to.meta.requiresAdmin) {
    if (user && (user.is_admin === true || user.isAdmin === true)) {
      next()
      return
    }
    next('/')
    return
  }

  next()
})

export default router
