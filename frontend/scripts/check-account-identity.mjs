import assert from 'node:assert/strict'
import {
  findNodeLocBinding,
  hasNodeLocIdentity,
  nodeLocLevelCode,
  normalizeAccountProvider,
} from '../src/utils/accountIdentity.js'

assert.equal(normalizeAccountProvider({ provider: ' NodeLoc ' }), 'nodeloc')

const ordinary = { provider: 'local', level: 2, oauth_bindings: [] }
assert.equal(hasNodeLocIdentity(ordinary), false)
assert.equal(nodeLocLevelCode(ordinary), '')

for (let level = 0; level <= 8; level += 1) {
  const code = `tl${level}`
  const linked = {
    provider: 'local',
    level: 4 - level,
    oauth_bindings: [{ provider: 'NodeLoc', external_level_code: code.toUpperCase() }],
  }
  assert.equal(hasNodeLocIdentity(linked), true)
  assert.equal(findNodeLocBinding(linked)?.provider, 'NodeLoc')
  assert.equal(nodeLocLevelCode(linked), code)
}

const legacyNodeLoc = { provider: 'nodeloc', external_id: '42', level: 2, oauth_bindings: [] }
assert.equal(hasNodeLocIdentity(legacyNodeLoc), true)
assert.equal(nodeLocLevelCode(legacyNodeLoc), '')

const unrecognized = {
  provider: 'local',
  oauth_bindings: [{ provider: 'nodeloc', external_level_code: 'gold' }],
}
assert.equal(hasNodeLocIdentity(unrecognized), true)
assert.equal(nodeLocLevelCode(unrecognized), '')

console.log('Account identity display contract passed')
