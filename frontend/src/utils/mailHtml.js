// Makes a received mail body survive a narrow viewport.
//
// Senders author for desktop clients, so a layout table pinned to a fixed pixel
// width is the norm, and the @media rules that would collapse it on a phone are
// gone by the time we render: sanitisation drops <style>. Capping boxes with a
// percentage max-width in CSS is not enough on its own, because a percentage
// max-width is ignored while the browser measures min-content, so an inner
// <table width="688"> still reports 688px to its parent and the outer table
// refuses to shrink below that.
//
// Rewriting "width: Npx" into "max-width: Npx; width: 100%" removes that floor.
// On a wide reader the max-width binds and the mail renders exactly as before;
// on a narrow one the percentage takes over and the layout reflows.

const PX_VALUE = /^\s*(\d+(?:\.\d+)?)\s*(?:px)?\s*$/i
// A leading ^ or ; keeps these off the `width` inside `max-width`.
const WIDTH_DECL = /(?:^|;)\s*width\s*:[^;]*/gi
const MAX_WIDTH_DECL = /(?:^|;)\s*max-width\s*:[^;]*/gi

function inlineValue(el, prop) {
  const found = new RegExp(`(?:^|;)\\s*${prop}\\s*:\\s*([^;]+)`, 'i').exec(el.getAttribute('style') || '')
  return found ? found[1] : ''
}

// declaredPx reads an author-specified pixel width, preferring the inline style
// over the presentational attribute the same way the cascade does. Percentage
// and keyword widths return 0: they already scale.
function declaredPx(el) {
  const match = PX_VALUE.exec(inlineValue(el, 'width') || el.getAttribute('width') || '')
  return match ? parseFloat(match[1]) : 0
}

// replaceWidth swaps the element's width declaration for `decl` (or drops it
// entirely when empty) and retires the attribute so only one source remains.
// Any existing max-width is dropped when the replacement supplies its own, so
// the element never ends up carrying two caps.
function replaceWidth(el, decl) {
  let rest = (el.getAttribute('style') || '').replace(WIDTH_DECL, '')
  if (decl.includes('max-width')) rest = rest.replace(MAX_WIDTH_DECL, '')
  const style = [rest.replace(/^\s*;+/, '').trim(), decl].filter(Boolean).join(';')
  if (style) el.setAttribute('style', style)
  else el.removeAttribute('style')
  el.removeAttribute('width')
}

export function fitFixedWidths(html) {
  if (!html || !html.includes('width')) return html

  const tpl = document.createElement('template')
  tpl.innerHTML = html

  // Widths are collected before anything is rewritten so a cell can still see
  // the width its table was authored with.
  const widths = new Map()
  for (const el of tpl.content.querySelectorAll('*')) {
    const px = declaredPx(el)
    if (px > 0) widths.set(el, px)
  }

  for (const [el, px] of widths) {
    // Images are left alone: they are replaced elements, so the stylesheet's
    // max-width caps them once their ancestors have a definite width, and
    // stretching a 72px icon to 100% of its cell would be worse than the bug.
    if (el.tagName === 'IMG') continue

    if (el.tagName === 'TD' || el.tagName === 'TH') {
      // A pixel width on a cell is a floor for its column, so it has to go.
      // Expressing it as a share of the table keeps the column proportions the
      // sender designed while letting the whole table scale.
      const table = el.closest('table')
      const tableWidth = table ? widths.get(table) || 0 : 0
      const share = tableWidth && px <= tableWidth ? `width:${((px / tableWidth) * 100).toFixed(3)}%` : ''
      replaceWidth(el, share)
      continue
    }

    // A sender who already capped the element meant that cap, so never widen
    // past it: the narrower of the two limits wins.
    const capMatch = PX_VALUE.exec(inlineValue(el, 'max-width'))
    const cap = capMatch ? Math.min(parseFloat(capMatch[1]), px) : px
    replaceWidth(el, `max-width:${cap}px;width:100%`)
  }

  return tpl.innerHTML
}
