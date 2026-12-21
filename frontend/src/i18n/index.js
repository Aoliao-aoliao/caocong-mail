import { computed, ref } from 'vue'
import zh from './zh.js'
import en from './en.js'

/**
 * The SPA is served from /app/ on the same origin as the marketing site, so the
 * two share this localStorage key: whichever language a visitor picked on the
 * marketing site is the language the mailbox opens in, and switching here
 * carries back the other way. Keep the key in sync with website/src/i18n.
 */
export const STORAGE_KEY = 'caocong_mail_locale'

export const SUPPORTED_LOCALES = ['zh', 'en']

/** BCP-47 value written to <html lang>. */
export const HTML_LANG = { zh: 'zh-CN', en: 'en' }

/** Label shown on the header toggle for each locale. */
export const LOCALE_LABEL = { zh: '中', en: 'EN' }

const messages = { zh, en }

const FALLBACK_LOCALE = 'en'

function readStored() {
  try {
    const saved = window.localStorage.getItem(STORAGE_KEY)
    return SUPPORTED_LOCALES.includes(saved) ? saved : null
  } catch {
    return null
  }
}

function detectLocale() {
  const stored = readStored()
  if (stored) return stored
  const preferred = typeof navigator !== 'undefined'
    ? (navigator.language || (navigator.languages && navigator.languages[0]) || '')
    : ''
  return /^zh/i.test(preferred) ? 'zh' : 'en'
}

export const locale = ref(detectLocale())

function lookup(dict, key) {
  let node = dict
  for (const part of key.split('.')) {
    if (node == null || typeof node !== 'object') return undefined
    node = node[part]
  }
  return node
}

/** Fill {placeholders}; a param that was not supplied is left visible as-is. */
function interpolate(value, params) {
  if (typeof value !== 'string' || !params) return value
  return value.replace(/\{(\w+)\}/g, (whole, name) => (
    params[name] === undefined || params[name] === null ? whole : String(params[name])
  ))
}

/**
 * Resolve a dotted key against the active dictionary.
 * Arrays and objects are returned as-is so templates can v-for over them.
 * Missing keys fall back to English and finally to the key itself, which makes
 * a forgotten translation visible instead of rendering an empty element.
 */
export function translate(key, params, loc = locale.value) {
  const direct = lookup(messages[loc] || {}, key)
  if (direct !== undefined) return interpolate(direct, params)
  const fallback = lookup(messages[FALLBACK_LOCALE], key)
  if (fallback !== undefined) return interpolate(fallback, params)
  if (import.meta.env.DEV) console.warn(`[i18n] missing key: ${key}`)
  return key
}

export function setLocale(next) {
  if (!SUPPORTED_LOCALES.includes(next) || next === locale.value) return
  locale.value = next
  try {
    window.localStorage.setItem(STORAGE_KEY, next)
  } catch {
    /* storage can be unavailable in private modes; the in-memory ref still works */
  }
  syncDocumentLang()
}

export function toggleLocale() {
  setLocale(locale.value === 'zh' ? 'en' : 'zh')
}

export function syncDocumentLang() {
  document.documentElement.lang = HTML_LANG[locale.value] || 'en'
}

/** BCP-47 tag for Intl / toLocaleString, so dates follow the UI language. */
export function dateLocale() {
  return locale.value === 'zh' ? 'zh-CN' : 'en-US'
}

/**
 * Pick the matching half of a bilingual field coming from the API, e.g. a plan
 * name stored as { zh, en }. Plain strings pass through untouched, which is what
 * most backend fields still are.
 */
export function pick(field) {
  if (field && typeof field === 'object' && !Array.isArray(field)) {
    return field[locale.value] ?? field[FALLBACK_LOCALE] ?? ''
  }
  return field
}

export function useI18n() {
  return {
    locale,
    t: translate,
    setLocale,
    toggleLocale,
    isZh: computed(() => locale.value === 'zh'),
    pick,
  }
}

export default { locale, translate, setLocale, toggleLocale, useI18n }
