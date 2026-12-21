import assert from 'node:assert/strict'
import { createServer } from 'vite'
import { createPinia } from 'pinia'
const storage = new Map()
globalThis.localStorage = {
  getItem: k => storage.get(k) ?? null,
  setItem: (k, v) => storage.set(k, String(v)),
  removeItem: k => storage.delete(k),
}
const vite = await createServer({ server: { middlewareMode: true, hmr: false }, appType: 'custom' })
try {
  const { useUserStore } = await vite.ssrLoadModule('/src/stores/user.js')
  const { api } = await vite.ssrLoadModule('/src/api/index.js')
  const store = useUserStore(createPinia())
  api.defaults.adapter = async config => ({ data: { requires_totp: true }, status: 200, config, headers: {} })
  const result = await store.loginOAuth('nodeloc', 'code', 'https://example.com/app/oauth/nodeloc', 'state')
  assert.equal(result.requires_totp, true)
  assert.equal(store.isLoggedIn, false)
  assert.equal(storage.has('user'), false)
  api.defaults.adapter = async config => { throw { config, response: { status: 401, data: { error: 'invalid code' } } } }
  await assert.rejects(store.completeOAuthTOTP('000000'))
  assert.equal(store.isLoggedIn, false)
  assert.equal(storage.has('user'), false)
  api.defaults.adapter = async config => {
    assert.equal(config.url, '/auth/oauth/totp/verify')
    assert.deepEqual(JSON.parse(config.data), { code: '123456' })
    return { data: { user: { id: 'test-user', totp_enabled: true } }, status: 200, config, headers: {} }
  }
  await store.completeOAuthTOTP('123456')
  assert.equal(store.isLoggedIn, true)
  assert.equal(store.user.totpEnabled, true)
  assert.equal(JSON.parse(storage.get('user')).id, 'test-user')
  console.log('OAuth second-factor frontend session transitions passed')
} finally {
  await vite.close()
  storage.clear()
}
