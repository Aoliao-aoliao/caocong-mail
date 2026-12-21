// The SPA is served under a base path (e.g. https://example.com/app/) while the
// API and the marketing site sit at the site root, so any absolute link the app
// hands to a third party (OAuth provider, Telegram, a new browser tab) has to
// carry that base path explicitly.
const base = import.meta.env.BASE_URL || '/'

/** Path inside the SPA, base path included: appPath('/login') -> '/app/login' */
export function appPath(path = '/') {
  const prefix = base.replace(/\/$/, '')
  return prefix + (String(path).startsWith('/') ? path : `/${path}`)
}

/** Absolute URL inside the SPA, e.g. 'https://example.com/app/login' */
export function appUrl(path = '/') {
  return `${window.location.origin}${appPath(path)}`
}

/**
 * OAuth providers already have the pre-/app callback registered. Keep using
 * that stable URL; the edge nginx redirects it into the mounted SPA while
 * preserving the authorization code and state query parameters.
 */
export function oauthCallbackUrl(provider) {
  return `${window.location.origin}/oauth/callback/${encodeURIComponent(provider)}`
}

/** URL of a file shipped in public/, e.g. publicAsset('favicon.svg') */
export function publicAsset(name) {
  return base + String(name).replace(/^\//, '')
}
