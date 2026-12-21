// Central place for every outbound link used by CTAs.
// Override at build time with VITE_APP_URL.
// The webmail app is mounted under /app on the same host as this site, so the
// session cookie is shared and there is only one domain to remember.
export const APP_URL = import.meta.env.VITE_APP_URL || 'https://example.com/app'

export const REGISTER_URL = `${APP_URL}/register`
export const LOGIN_URL = `${APP_URL}/login`

// Base URL of the platform API used to read published pricing. Empty means
// same-origin, which is how production runs (nginx proxies /api to the backend).
export const API_BASE = import.meta.env.VITE_API_BASE || ''

export const SITE_DOMAIN = 'example.com'
// Support is self-service: users open a ticket inside the app instead of
// emailing a sales or support address.
export const SUPPORT_URL = `${APP_URL}/manage/tickets`

export default { APP_URL, REGISTER_URL, LOGIN_URL, API_BASE, SITE_DOMAIN, SUPPORT_URL }
