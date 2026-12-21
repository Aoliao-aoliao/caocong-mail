import assert from 'node:assert/strict'
import { JSDOM } from 'jsdom'
import createDOMPurify from 'dompurify'
import { sanitizeMailHTML } from '../src/utils/mailContentSanitizer.js'
const window = new JSDOM('', { url: 'https://example.com/app/' }).window
const purifier = createDOMPurify(window)
const render = (html, allowRemoteContent = false) => {
  const result = sanitizeMailHTML(purifier, html, { origin: window.location.origin, allowRemoteContent })
  const body = window.document.createElement('div')
  body.innerHTML = result.html
  return { ...result, body }
}
for (const src of ['https://tracker.example/pixel', '//tracker.example/pixel', '\\\\tracker.example/pixel', 'https:\t//tracker.example/pixel']) {
  const { body, blocked } = render(`<img src="${src}">`)
  assert.equal(body.querySelector('img').hasAttribute('src'), false, src)
  assert.equal(blocked, true)
}
for (const src of ['/api/v1/attachments/id/download', 'https://image.adbog.com/a.png', 'data:image/png;base64,aGVsbG8=']) {
  const { body, blocked } = render(`<img src="${src}">`)
  assert.equal(body.querySelector('img').getAttribute('src'), src)
  assert.equal(blocked, false)
}
const responsive = render('<img src="/safe.png" srcset="https://tracker.example/pixel 2x">')
assert.equal(responsive.body.querySelector('img').hasAttribute('srcset'), false)
assert.equal(responsive.body.querySelector('img').getAttribute('src'), '/safe.png')
assert.equal(responsive.blocked, true)
for (const css of ['background-image:url(//tracker.example/pixel)', 'background-image:image-set("https://tracker.example/pixel" 1x)', 'background-image:u\\72l(https://tracker.example/pixel)', 'cursor:url(https://tracker.example/pixel),auto', '--image:url(https://tracker.example/pixel)']) {
  const { body } = render(`<div style='${css}; color:red; font-size:14px'>mail</div>`)
  assert.equal(body.querySelector('div').style.color, 'red')
  assert.equal(body.querySelector('div').style.fontSize, '14px')
  assert.doesNotMatch(body.innerHTML, /tracker\.example/)
}
const allowed = render('<img src="//tracker.example/a" srcset="https://tracker.example/b 2x"><div style="background-image:url(https://tracker.example/c)"></div>', true)
assert.equal(allowed.body.querySelector('img').getAttribute('src'), '//tracker.example/a')
assert.equal(allowed.body.querySelector('img').hasAttribute('srcset'), true)
assert.equal(allowed.blocked, false)
for (const allowed of [false, true]) {
  const { body } = render('<script>alert(1)</script><img src="/a" onerror="alert(1)"><a href="javascript:alert(1)">click</a><iframe src="https://tracker.example"></iframe>', allowed)
  assert.equal(body.querySelector('script,iframe,[onerror]'), null)
  assert.equal(body.querySelector('a').hasAttribute('href'), false)
  assert.equal(body.querySelector('a').getAttribute('rel'), 'noopener noreferrer')
}
window.close()
console.log('Mail HTML privacy and script-injection regressions passed')
