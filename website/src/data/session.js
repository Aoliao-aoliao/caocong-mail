// The app and this site share one origin, so the session cookie is
// sent along with a same-origin API call and the header can greet a signed-in
// visitor instead of asking them to log in again.
//
// Uses /public/session (always 200) rather than /auth/me (401 when anonymous)
// so the browser console stays clean for first-time visitors.
import { ref } from 'vue'
import { API_BASE } from '@/config.js'

/** The signed-in user, or null when anonymous / still loading. */
export const sessionUser = ref(null)

let started = false

/** loadSession asks the platform who is logged in. Safe to call from any mount. */
export function loadSession() {
  if (started || typeof window === 'undefined') return
  started = true
  fetch(`${API_BASE}/api/v1/public/session`, {
    credentials: 'same-origin',
    headers: { Accept: 'application/json' },
  })
    .then((res) => res.json())
    .then((data) => {
      if (data && data.user) sessionUser.value = data.user
    })
    .catch(() => {
      /* anonymous visitor, keep the default CTAs */
    })
}

export default { sessionUser, loadSession }
