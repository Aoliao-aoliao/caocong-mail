import fs from 'node:fs'
import path from 'node:path'

const root = path.resolve(import.meta.dirname, '..', '..')
const routerSource = fs.readFileSync(path.join(root, 'backend/internal/api/v1/router.go'), 'utf8')
const frontendRoot = path.join(root, 'frontend/src')

function walk(dir) {
  return fs.readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
    const full = path.join(dir, entry.name)
    return entry.isDirectory() ? walk(full) : [full]
  })
}

function normalize(route) {
  return route
    .replace(/\$\{[^}]+\}/g, ':param')
    .replace(/\/:([A-Za-z][A-Za-z0-9]*)/g, '/:param')
}

const prefixes = { api: '', authGroup: '/auth', protected: '', admin: '/admin' }
const backend = new Set()
const routePattern = /\b(api|authGroup|protected|admin)\.(Get|Post|Put|Patch|Delete)\("([^"]+)"/g
for (const match of routerSource.matchAll(routePattern)) {
  backend.add(`${match[2].toUpperCase()} ${normalize(prefixes[match[1]] + match[3])}`)
}

const frontend = new Set()
const callPattern = /\bapi\.(get|post|put|patch|delete)\(\s*([`'"])(.*?)\2/gs
for (const file of walk(frontendRoot).filter((name) => /\.(js|vue)$/.test(name))) {
  const source = fs.readFileSync(file, 'utf8')
  for (const match of source.matchAll(callPattern)) {
    frontend.add(`${match[1].toUpperCase()} ${normalize(match[3])}`)
  }
}

const missing = [...frontend].filter((route) => !backend.has(route)).sort()
if (missing.length) {
  console.error('Frontend API calls without matching backend routes:')
  for (const route of missing) console.error(`  ${route}`)
  process.exit(1)
}
console.log(`API contract OK — ${frontend.size} frontend method/path pairs match backend routes.`)
