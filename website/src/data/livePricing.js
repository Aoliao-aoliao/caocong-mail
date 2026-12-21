// Live pricing read from the platform at runtime, so a price change made in the
// admin console shows up here without rebuilding this site.
//
// The static tables in ./pricing.js stay as the fallback: they are what SSR and
// offline visitors render, and what shows if the API is unreachable.
import { ref } from 'vue'
import { API_BASE } from '@/config.js'

/** Resolved pricing, or null while loading / when the API is unreachable. */
export const livePricing = ref(null)

let started = false

/** loadLivePricing fetches once per page load. Safe to call from every mount. */
export function loadLivePricing() {
  if (started || typeof window === 'undefined') return
  started = true
  fetch(`${API_BASE}/api/v1/public/pricing`, { headers: { Accept: 'application/json' } })
    .then((res) => (res.ok ? res.json() : null))
    .then((data) => {
      if (data) livePricing.value = normalize(data)
    })
    .catch(() => {
      /* keep the static fallback */
    })
}

/**
 * normalize flattens the API payload into the shape the pricing page needs:
 * one representative plan per tier (the cheapest by sort order) plus the free
 * tier's quotas.
 */
function normalize(data) {
  const cheapest = (list) => (Array.isArray(list) && list.length ? list[0] : null)
  return {
    free: data.free || null,
    pro: cheapest(data.personal),
    business: cheapest(data.business),
    personalPlans: Array.isArray(data.personal) ? data.personal : [],
    businessPlans: Array.isArray(data.business) ? data.business : [],
    payment: data.payment || null,
  }
}

export default { livePricing, loadLivePricing }
