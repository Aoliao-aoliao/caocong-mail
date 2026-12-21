// Render untrusted mail with one policy for images, responsive images and CSS.
// URL parsing matches browser handling of //hosts, backslashes and whitespace.
export function isTrustedMailImage(value, origin) {
  try {
    const url = new URL(String(value || '').trim(), origin)
    if (url.protocol === 'data:') return /^data:image\/(png|jpeg|gif|webp|avif|bmp);/i.test(value)
    if (!['http:', 'https:'].includes(url.protocol)) return false
    return url.origin === new URL(origin).origin ||
      url.hostname === 'image.adbog.com' || url.hostname.endsWith('.adbog.com')
  } catch { return false }
}

// Presentation-only CSS cannot initiate network requests. An allowlist avoids
// CSS escapes, image-set(), custom properties and future URL-bearing properties.
const safeStyles = new Set(`color background-color font font-family font-size font-weight font-style
  font-variant line-height letter-spacing word-spacing text-align text-decoration text-indent
  text-transform white-space word-break overflow-wrap vertical-align display width height min-width
  max-width min-height max-height margin margin-top margin-right margin-bottom margin-left padding
  padding-top padding-right padding-bottom padding-left border border-top border-right border-bottom
  border-left border-width border-style border-color border-radius border-collapse border-spacing
  table-layout box-sizing overflow overflow-x overflow-y float clear list-style-type list-style-position`.split(/\s+/))

export function sanitizeMailHTML(purifier, html, { origin, allowRemoteContent = false, blockedImageAlt = '' }) {
  let blocked = false
  const fragment = purifier.sanitize(html, {
    ALLOWED_TAGS: ['p','br','b','i','u','strong','em','a','ul','ol','li','h1','h2','h3','h4','h5','h6',
      'blockquote','pre','code','img','table','thead','tbody','tr','th','td','div','span','hr',
      'font','center','sub','sup','small','big','strike','s','del','ins','mark'],
    ALLOWED_ATTR: ['href','src','srcset','alt','title','class','style','width','height',
      'border','cellpadding','cellspacing','align','valign','bgcolor','color','size','face'],
    ALLOW_DATA_ATTR: false, RETURN_DOM_FRAGMENT: true, FORCE_BODY: true,
  })
  for (const el of fragment.querySelectorAll('*')) {
    if (el.tagName === 'A') {
      el.setAttribute('target', '_blank')
      el.setAttribute('rel', 'noopener noreferrer')
    }
    if (allowRemoteContent) continue
    if (el.hasAttribute('style')) {
      const declarations = [...el.style].map(name => [name, el.style.getPropertyValue(name), el.style.getPropertyPriority(name)])
      // Background shorthand can contain both a color and a URL. Retain its
      // color while dropping the network-capable declaration.
      const backgroundColor = el.style.backgroundColor
      el.removeAttribute('style')
      for (const [name, value, priority] of declarations) {
        if (safeStyles.has(name)) el.style.setProperty(name, value, priority)
        else if (/background|image|mask|cursor|content|filter/i.test(name) || /url|image-set|\\/i.test(value)) blocked = true
      }
      if (backgroundColor) el.style.backgroundColor = backgroundColor
    }
    if (el.tagName === 'IMG') {
      // A srcset can fetch independently of src; omit responsive candidates
      // until the user permits remote content. The safe src still renders.
      if (el.hasAttribute('srcset')) {
        el.removeAttribute('srcset')
        blocked = true
      }
      const src = el.getAttribute('src')
      if (src && !isTrustedMailImage(src, origin)) {
        el.removeAttribute('src')
        el.setAttribute('alt', el.getAttribute('alt') || blockedImageAlt)
        el.classList.add('remote-blocked')
        blocked = true
      }
    }
  }
  const container = fragment.ownerDocument.createElement('div')
  container.append(fragment)
  return { html: container.innerHTML, blocked }
}
