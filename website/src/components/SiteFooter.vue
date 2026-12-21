<script setup>
import BrandLogo from '@/components/BrandLogo.vue'
import LangSwitch from '@/components/LangSwitch.vue'
import ThemeToggle from '@/components/ThemeToggle.vue'
import { useI18n } from '@/i18n/index.js'
import { LOGIN_URL, REGISTER_URL, SUPPORT_URL } from '@/config.js'

const { t } = useI18n()

const columns = [
  {
    titleKey: 'footer.columns.product',
    links: [
      { key: 'footer.links.features', to: '/features' },
      { key: 'footer.links.pricing', to: '/pricing' },
      { key: 'footer.links.security', to: '/security' },
      { key: 'footer.links.developers', to: '/developers' },
    ],
  },
  {
    titleKey: 'footer.columns.business',
    links: [
      { key: 'footer.links.business', to: '/business' },
      { key: 'footer.links.customDomain', to: '/business#dns' },
      { key: 'footer.links.deliverability', to: '/business#deliverability' },
      { key: 'footer.links.adminConsole', to: '/business#admin' },
    ],
  },
  {
    titleKey: 'footer.columns.resources',
    links: [
      { key: 'footer.links.protocols', to: '/developers#protocols' },
      { key: 'footer.links.signIn', href: LOGIN_URL },
      { key: 'footer.links.register', href: REGISTER_URL },
    ],
  },
  {
    titleKey: 'footer.columns.legal',
    links: [
      { key: 'footer.links.terms', to: '/legal/terms' },
      { key: 'footer.links.privacy', to: '/legal/privacy' },
      { key: 'footer.links.support', href: SUPPORT_URL },
    ],
  },
]
</script>

<template>
  <footer class="on-dark canvas-night text-brand-200">
    <div class="shell py-16 sm:py-20">
      <div class="grid gap-10 lg:grid-cols-[1.2fr_2.8fr]">
        <div>
          <RouterLink to="/" class="inline-flex rounded-lg" :aria-label="t('meta.brand')">
            <BrandLogo dark />
          </RouterLink>
          <p class="mt-4 max-w-xs text-sm leading-relaxed text-brand-200/80">{{ t('footer.tagline') }}</p>
          <div class="mt-6">
            <p class="text-xs font-semibold uppercase tracking-[0.15em] text-brand-300/70">{{ t('footer.languageTitle') }}</p>
            <div class="mt-2 flex items-center gap-2">
              <LangSwitch dark />
              <ThemeToggle dark />
            </div>
          </div>
        </div>

        <nav :aria-label="t('a11y.footerNav')" class="grid grid-cols-2 gap-8 sm:grid-cols-4">
          <div v-for="col in columns" :key="col.titleKey">
            <h2 class="text-sm font-semibold text-white">{{ t(col.titleKey) }}</h2>
            <ul class="mt-3 space-y-2.5 text-sm">
              <li v-for="link in col.links" :key="link.key">
                <RouterLink v-if="link.to" :to="link.to" class="link-dark">{{ t(link.key) }}</RouterLink>
                <a v-else :href="link.href" class="link-dark" rel="noopener">{{ t(link.key) }}</a>
              </li>
            </ul>
          </div>
        </nav>
      </div>

      <div class="mt-12 flex flex-col gap-3 border-t border-white/10 pt-8 text-xs text-brand-300/70 sm:flex-row sm:items-center sm:justify-between">
        <p>{{ t('footer.copyright') }}</p>
      </div>
    </div>
  </footer>
</template>
