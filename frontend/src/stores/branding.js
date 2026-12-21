import { defineStore } from 'pinia'
import { computed, ref, watch } from 'vue'
import { publicAPI } from '@/api'
import { locale, translate as $t } from '@/i18n'

const DEFAULT_BRAND = '草丛 Mail'

/**
 * Branding resolved from the host the app is served on. When an enterprise
 * reaches the webmail through one of its own domains, the backend returns that
 * organization's name/logo/colour and we show those instead of the platform's.
 */
export const useBrandingStore = defineStore('branding', () => {
  const brandName = ref(DEFAULT_BRAND)
  const logoUrl = ref('')
  const primaryColor = ref('')
  const siteUrl = ref('')
  const isOrg = ref(false)
  const orgName = ref('')
  const loaded = ref(false)
  // Bot-challenge config for the auth forms. The backend only ever sends the
  // public site key here, and blanks it out when the challenge is off.
  const turnstileEnabled = ref(false)
  const turnstileSiteKey = ref('')
  const registrationEnabled = ref(true)
  // Local signup requires an address unless the administrator explicitly
  // disables verification. Default to the backend's fail-safe policy when an
  // older or incomplete public response omits this field.
  const emailVerificationEnabled = ref(true)

  const pageTitle = computed(() => $t('common.pageTitle', { brand: brandName.value }))

  // The title is written imperatively in apply(), so it has to be rewritten
  // when the user switches language.
  watch(locale, () => {
    document.title = pageTitle.value
  })

  let inflight = null

  async function load(force = false) {
    if (loaded.value && !force) return
    if (inflight) return inflight
    if (force) loaded.value = false
    inflight = publicAPI
      .branding()
      .then(({ data }) => {
        brandName.value = data?.brand_name || DEFAULT_BRAND
        logoUrl.value = data?.logo_url || ''
        primaryColor.value = data?.primary_color || ''
        siteUrl.value = data?.site_url || ''
        isOrg.value = !!data?.is_org
        orgName.value = data?.org_name || ''
        turnstileEnabled.value = !!data?.turnstile_enabled && !!data?.turnstile_site_key
        turnstileSiteKey.value = data?.turnstile_site_key || ''
        registrationEnabled.value = data?.registration_enabled !== false
        emailVerificationEnabled.value = data?.email_verification_enabled !== false
        apply()
      })
      .catch(() => {
        // Branding is cosmetic: keep the built-in defaults on failure.
      })
      .finally(() => {
        loaded.value = true
        inflight = null
      })
    return inflight
  }

  /** apply pushes the resolved brand into the document (title, favicon, accent). */
  function apply() {
    document.title = pageTitle.value
    if (logoUrl.value) {
      let icon = document.querySelector("link[rel='icon']")
      if (!icon) {
        icon = document.createElement('link')
        icon.rel = 'icon'
        document.head.appendChild(icon)
      }
      icon.removeAttribute('type')
      icon.href = logoUrl.value
    }
    if (primaryColor.value) {
      const hsl = hexToHsl(primaryColor.value)
      if (hsl) document.documentElement.style.setProperty('--primary', hsl)
    }
  }

  return {
    brandName, logoUrl, primaryColor, siteUrl, isOrg, orgName, loaded, pageTitle, load,
    turnstileEnabled, turnstileSiteKey, registrationEnabled, emailVerificationEnabled,
  }
})

/**
 * hexToHsl converts #RRGGBB into the "H S% L%" triplet Tailwind's CSS variables
 * expect (the theme declares colours as `hsl(var(--primary))`).
 */
function hexToHsl(hex) {
  const m = /^#([0-9a-f]{6})$/i.exec(hex.trim())
  if (!m) return null
  const int = parseInt(m[1], 16)
  const r = ((int >> 16) & 255) / 255
  const g = ((int >> 8) & 255) / 255
  const b = (int & 255) / 255
  const max = Math.max(r, g, b)
  const min = Math.min(r, g, b)
  const l = (max + min) / 2
  let h = 0
  let s = 0
  if (max !== min) {
    const d = max - min
    s = l > 0.5 ? d / (2 - max - min) : d / (max + min)
    if (max === r) h = ((g - b) / d + (g < b ? 6 : 0)) / 6
    else if (max === g) h = ((b - r) / d + 2) / 6
    else h = ((r - g) / d + 4) / 6
  }
  return `${Math.round(h * 360)} ${Math.round(s * 100)}% ${Math.round(l * 100)}%`
}
