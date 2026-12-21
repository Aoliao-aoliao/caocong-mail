import { computed, ref } from 'vue'
import zh from './zh.js'
import en from './en.js'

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

/**
 * Resolve a dotted key against the active dictionary.
 * Arrays and objects are returned as-is so templates can v-for over them.
 * Missing keys fall back to English and finally to the key itself, which makes
 * a forgotten translation visible instead of rendering an empty element.
 */
export function translate(key, loc = locale.value) {
  const direct = lookup(messages[loc] || {}, key)
  if (direct !== undefined) return direct
  const fallback = lookup(messages[FALLBACK_LOCALE], key)
  if (fallback !== undefined) return fallback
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

export function setDocumentTitle(titleKey) {
  const brand = translate('meta.brand')
  const title = titleKey ? translate(titleKey) : ''
  document.title = title && title !== brand ? `${title} — ${brand}` : brand
}

export function useI18n() {
  return {
    locale,
    t: translate,
    setLocale,
    toggleLocale,
    isZh: computed(() => locale.value === 'zh'),
    /** Pick the matching half of a bilingual data field, e.g. { zh, en }. */
    pick: (field) => (field && typeof field === 'object' && !Array.isArray(field)
      ? (field[locale.value] ?? field[FALLBACK_LOCALE] ?? '')
      : field),
  }
}

export default { locale, translate, setLocale, toggleLocale, useI18n }
