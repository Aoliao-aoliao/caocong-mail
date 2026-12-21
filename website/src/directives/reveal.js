/*
 * v-reveal fades an element up as it enters the viewport.
 *
 * `v-reveal.stagger` walks the element's direct children instead of the
 * element itself, so a card grid cascades in rather than sliding as one slab.
 *
 * Nothing is hidden unless the directive runs, which keeps the page readable
 * when JavaScript, IntersectionObserver or motion are unavailable.
 */

const STEP_MS = 70
const MAX_STEPS = 6

function motionAllowed() {
  return !(
    typeof window !== 'undefined'
    && typeof window.matchMedia === 'function'
    && window.matchMedia('(prefers-reduced-motion: reduce)').matches
  )
}

export const reveal = {
  getSSRProps: () => ({}),

  mounted(el, binding) {
    if (typeof IntersectionObserver === 'undefined' || !motionAllowed()) return

    const targets = binding.modifiers.stagger ? Array.from(el.children) : [el]
    if (!targets.length) return

    targets.forEach((node, i) => {
      node.classList.add('reveal')
      if (i > 0) node.style.setProperty('--reveal-delay', `${Math.min(i, MAX_STEPS) * STEP_MS}ms`)
    })

    const observer = new IntersectionObserver((entries) => {
      entries.forEach((entry) => {
        if (!entry.isIntersecting) return
        entry.target.classList.add('reveal-in')
        observer.unobserve(entry.target)
      })
    }, { rootMargin: '0px 0px -8% 0px', threshold: 0.05 })

    // Observing on the next frame stops `.reveal` and `.reveal-in` from landing
    // in the same paint, which would skip the transition for anything already
    // on screen at mount.
    requestAnimationFrame(() => targets.forEach((node) => observer.observe(node)))
    el.$revealObserver = observer
  },

  unmounted(el) {
    el.$revealObserver?.disconnect()
    delete el.$revealObserver
  },
}
