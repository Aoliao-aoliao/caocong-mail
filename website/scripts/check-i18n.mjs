// Fails if the two dictionaries drift apart. Run with: pnpm check:i18n
import zh from '../src/i18n/zh.js'
import en from '../src/i18n/en.js'

function collect(node, prefix, out) {
  if (Array.isArray(node)) {
    out.add(`${prefix}[]:${node.length}`)
    node.forEach((child, i) => collect(child, `${prefix}[${i}]`, out))
    return out
  }
  if (node && typeof node === 'object') {
    for (const key of Object.keys(node)) {
      collect(node[key], prefix ? `${prefix}.${key}` : key, out)
    }
    return out
  }
  out.add(prefix)
  return out
}

const zhKeys = collect(zh, '', new Set())
const enKeys = collect(en, '', new Set())

const missingInEn = [...zhKeys].filter((k) => !enKeys.has(k))
const missingInZh = [...enKeys].filter((k) => !zhKeys.has(k))

if (missingInEn.length || missingInZh.length) {
  if (missingInEn.length) console.error('Missing in en.js:\n  ' + missingInEn.join('\n  '))
  if (missingInZh.length) console.error('Missing in zh.js:\n  ' + missingInZh.join('\n  '))
  process.exit(1)
}

console.log(`i18n OK — ${zhKeys.size} leaf keys match across zh and en.`)
