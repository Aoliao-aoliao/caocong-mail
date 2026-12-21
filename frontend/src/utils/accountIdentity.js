const NODELOC_LEVEL_CODES = new Set(['tl0', 'tl1', 'tl2', 'tl3', 'tl4', 'tl5', 'tl6', 'tl7', 'tl8'])

export function normalizeAccountProvider(source) {
  const provider = source && typeof source === 'object' && !Array.isArray(source)
    ? source.provider
    : source
  return String(provider || 'local').trim().toLowerCase()
}

export function findOAuthBinding(source, provider) {
  const bindings = Array.isArray(source) ? source : source?.oauth_bindings
  if (!Array.isArray(bindings)) return null
  const expected = normalizeAccountProvider(provider)
  return bindings.find((binding) =>
    normalizeAccountProvider(binding?.provider) === expected,
  ) || null
}

export function findNodeLocBinding(source) {
  return findOAuthBinding(source, 'nodeloc')
}

// Registration source and linked identities are separate facts. A local user
// remains a local account after linking NodeLoc, while a legacy standalone
// NodeLoc user is still recognized even before its binding row is backfilled.
export function hasNodeLocIdentity(user, bindings = user?.oauth_bindings) {
  return normalizeAccountProvider(user) === 'nodeloc' || findNodeLocBinding(bindings) !== null
}

// Only a canonical TL0-TL8 value may become a membership label. In particular,
// the local `user.level` quota tier must never be used as a NodeLoc tier.
export function nodeLocLevelCode(source) {
  const raw = String(findNodeLocBinding(source)?.external_level_code || '').trim().toLowerCase()
  return NODELOC_LEVEL_CODES.has(raw) ? raw : ''
}
