import { authAPI } from '@/api'
import { oauthCallbackUrl } from '@/utils/appUrl'

// Must match the keys OAuthCallbackView reads back after the provider redirect.
const OAUTH_STATE_STORAGE_KEY = 'oauth_login_state'
const OAUTH_REDIRECT_STORAGE_KEY = 'oauth_login_redirect'

function generateState() {
  const bytes = new Uint8Array(16)
  window.crypto.getRandomValues(bytes)
  return Array.from(bytes, (item) => item.toString(16).padStart(2, '0')).join('')
}

/**
 * Starts an OAuth sign-in: stores the CSRF state plus where to land afterwards,
 * then hands the browser over to the provider.
 */
export async function beginOAuthLogin(provider, redirectTarget = '/', turnstileToken = '') {
  const redirectURI = oauthCallbackUrl(provider)
  const state = generateState()
  const { data: challenge } = await authAPI.oauthChallenge(provider, state, turnstileToken)
  const { data } = await authAPI.oauthURL(provider, redirectURI, state, challenge?.proof || '')
  // Store browser state only after both server-side gates succeeded. A failed
  // challenge or provider lookup must not leave a stale callback state behind.
  sessionStorage.setItem(OAUTH_STATE_STORAGE_KEY, state)
  sessionStorage.setItem(OAUTH_REDIRECT_STORAGE_KEY, redirectTarget)
  window.location.assign(data.url)
}
