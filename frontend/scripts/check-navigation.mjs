import fs from 'node:fs'
import path from 'node:path'

const frontendRoot = path.resolve(import.meta.dirname, '..')
const srcRoot = path.join(frontendRoot, 'src')
const routerPath = path.join(srcRoot, 'router/index.js')
const routerSource = fs.readFileSync(routerPath, 'utf8')

function walk(dir) {
  return fs.readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
    const full = path.join(dir, entry.name)
    return entry.isDirectory() ? walk(full) : [full]
  })
}

const errors = []
const declaredPaths = new Set()

// Top-level routes use absolute paths.
for (const match of routerSource.matchAll(/\bpath:\s*['"](\/[^'"]*)['"]/g)) {
  declaredPaths.add(match[1])
}

function collectChildren(startMarker, endMarker, prefix, ignored = []) {
  const start = routerSource.indexOf(startMarker)
  const end = routerSource.indexOf(endMarker, start + startMarker.length)
  if (start < 0 || end < 0) {
    errors.push(`Could not locate ${prefix} route section`)
    return
  }
  const section = routerSource.slice(start, end)
  for (const match of section.matchAll(/\bpath:\s*['"]([^/'"][^'"]*|)['"]/g)) {
    const child = match[1]
    if (!child || ignored.includes(child)) continue
    declaredPaths.add(`${prefix}/${child}`)
  }
}

collectChildren("path: 'manage'", "path: '/manage/developer/docs'", '/manage', ['manage'])
collectChildren("path: '/admin'", "path: '/oauth/callback/:provider'", '/admin')

function routePattern(routePath) {
  if (routePath === '/') return /^\/$/
  const parts = routePath.split('/').slice(1).map((segment) => {
    if (!segment.startsWith(':')) return segment.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
    const custom = segment.match(/^:[^(]+\((.*)\)\*?$/)?.[1]
    return custom || '[^/]+'
  })
  return new RegExp(`^/${parts.join('/')}$`)
}

const routePatterns = [...declaredPaths].map(routePattern)
const navigationTargets = new Map()

function addTarget(rawTarget, file) {
  if (!rawTarget?.startsWith('/')) return
  const target = rawTarget.replace(/\$\{[^}]+\}/g, '__param__').split(/[?#]/, 1)[0]
  if (!navigationTargets.has(target)) navigationTargets.set(target, new Set())
  navigationTargets.get(target).add(path.relative(frontendRoot, file))
}

for (const file of walk(srcRoot).filter((name) => /\.(?:js|vue)$/.test(name))) {
  const source = fs.readFileSync(file, 'utf8')
  for (const match of source.matchAll(/<(?:router-link|RouterLink)\b[^>]*\bto=['"](\/[^'"]+)['"]/gs)) {
    addTarget(match[1], file)
  }
  for (const match of source.matchAll(/\b(?:router|\$router)\.(?:push|replace)\(\s*['"](\/[^'"]+)['"]/g)) {
    addTarget(match[1], file)
  }
  for (const match of source.matchAll(/:to=['"]`(\/[^`]+)`['"]/g)) {
    addTarget(match[1], file)
  }
}

// Sidebar entries are data-driven, so they are not covered by literal `to=`.
for (const relative of ['src/layouts/MainLayout.vue', 'src/layouts/AdminLayout.vue']) {
  const file = path.join(frontendRoot, relative)
  const source = fs.readFileSync(file, 'utf8')
  for (const match of source.matchAll(/\bpath:\s*['"](\/[^'"]+)['"]/g)) addTarget(match[1], file)
}

for (const [target, files] of navigationTargets) {
  if (!routePatterns.some((pattern) => pattern.test(target))) {
    errors.push(`Navigation target ${target} has no route (${[...files].join(', ')})`)
  }
}

let componentCount = 0
for (const match of routerSource.matchAll(/import\(['"]@\/([^'"]+)['"]\)/g)) {
  componentCount += 1
  const componentPath = path.join(srcRoot, match[1])
  if (!fs.existsSync(componentPath)) errors.push(`Route component does not exist: src/${match[1]}`)
}

const mainGuarded = /component:\s*\(\)\s*=>\s*import\(['"]@\/layouts\/MainLayout\.vue['"]\)[\s\S]{0,160}?meta:\s*\{\s*requiresAuth:\s*true\s*\}/.test(routerSource)
const adminGuarded = /path:\s*['"]\/admin['"][\s\S]{0,220}?meta:\s*\{[^}]*requiresAuth:\s*true[^}]*requiresAdmin:\s*true[^}]*\}/.test(routerSource)
const developerDocsGuarded = /path:\s*['"]\/manage\/developer\/docs['"][\s\S]{0,180}?meta:\s*\{\s*requiresAuth:\s*true\s*\}/.test(routerSource)
if (!mainGuarded) errors.push('Main user route tree must require authentication')
if (!adminGuarded) errors.push('Admin route tree must require authentication and administrator access')
if (!developerDocsGuarded) errors.push('Developer documentation route must require authentication')
if (!/to\.meta\.requiresAuth/.test(routerSource) || !/to\.meta\.requiresAdmin/.test(routerSource)) {
  errors.push('Router guard must enforce requiresAuth and requiresAdmin metadata')
}

if (errors.length) {
  console.error('Navigation contract failed:')
  for (const error of errors) console.error(`  ${error}`)
  process.exit(1)
}

console.log(`Navigation contract OK — ${navigationTargets.size} targets, ${declaredPaths.size} routes and ${componentCount} lazy components verified.`)
