<script setup>
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import BaseIcon from '@/components/BaseIcon.vue'
import BrandLogo from '@/components/BrandLogo.vue'
import { useI18n } from '@/i18n/index.js'
import { APP_URL, LOGIN_URL, REGISTER_URL } from '@/config.js'
import { loadSession, sessionUser } from '@/data/session.js'

const { t } = useI18n()
const route = useRoute()

const open = ref(false)
const scrolled = ref(false)

const links = [
  { key: 'nav.features', to: '/features' },
  { key: 'nav.business', to: '/business' },
  { key: 'nav.security', to: '/security' },
  { key: 'nav.pricing', to: '/pricing' },
  { key: 'nav.developers', to: '/developers' },
]

// The header is transparent over the hero and only grows a hairline once the
// page scrolls, the way proton.me does it.
function onScroll() {
  scrolled.value = window.scrollY > 8
}

onMounted(() => {
  loadSession()
  onScroll()
  window.addEventListener('scroll', onScroll, { passive: true })
})

onBeforeUnmount(() => window.removeEventListener('scroll', onScroll))

watch(() => route.fullPath, () => { open.value = false })
</script>

<template>
  <header
    class="sticky top-0 z-50 [transform:translateZ(0)] will-change-transform transition-colors duration-300"
    :class="scrolled || open
      ? 'header-scrolled border-b border-ink-200/70 bg-white/95 backdrop-blur-xl'
      : 'border-b border-transparent bg-transparent'"
  >
    <div class="shell flex h-20 items-center justify-between gap-6">
      <RouterLink to="/" class="inline-flex rounded-lg" :aria-label="t('meta.brand')">
        <BrandLogo />
      </RouterLink>

      <nav class="hidden lg:block" :aria-label="t('a11y.mainNav')">
        <ul class="flex items-center gap-1">
          <li v-for="link in links" :key="link.to">
            <RouterLink
              :to="link.to"
              class="rounded-full px-4 py-2 text-[0.9375rem] font-medium text-ink-700 transition-colors hover:bg-brand-50 hover:text-brand-600 dark:text-ink-200 dark:hover:bg-white/5 dark:hover:text-brand-300"
              active-class="text-brand-600 dark:text-brand-300"
            >{{ t(link.key) }}</RouterLink>
          </li>
        </ul>
      </nav>

      <div class="hidden items-center gap-4 lg:flex">
        <template v-if="sessionUser">
          <span class="text-[0.9375rem] font-medium text-ink-600 dark:text-ink-300">{{ sessionUser.username }}</span>
          <a :href="APP_URL + '/'" class="btn-primary">{{ t('actions.openMailbox') }}</a>
        </template>
        <template v-else>
          <a :href="LOGIN_URL" class="text-[0.9375rem] font-semibold text-ink-900 transition-colors hover:text-brand-600 dark:text-ink-100 dark:hover:text-brand-300">{{ t('actions.signIn') }}</a>
          <a :href="REGISTER_URL" class="btn-primary">{{ t('actions.getStarted') }}</a>
        </template>
      </div>

      <div class="flex items-center gap-2 lg:hidden">
        <button
          type="button"
          class="flex h-11 w-11 items-center justify-center rounded-full border border-ink-200 text-ink-900 dark:border-white/15 dark:text-ink-100"
          :aria-label="open ? t('a11y.closeMenu') : t('a11y.openMenu')"
          :aria-expanded="open"
          aria-controls="mobile-menu"
          @click="open = !open"
        >
          <BaseIcon :name="open ? 'close' : 'menu'" :size="20" />
        </button>
      </div>
    </div>

    <div
      v-show="open"
      id="mobile-menu"
      class="header-mobile border-t border-ink-200/70 bg-white lg:hidden"
    >
      <nav class="shell py-6" :aria-label="t('a11y.mainNav')">
        <ul class="space-y-1">
          <li v-for="link in links" :key="link.to">
            <RouterLink
              :to="link.to"
              class="block rounded-2xl px-4 py-3 text-base font-medium text-ink-800 hover:bg-brand-50 dark:text-ink-200 dark:hover:bg-white/5"
              active-class="bg-brand-50 text-brand-600 dark:bg-white/5 dark:text-brand-300"
            >{{ t(link.key) }}</RouterLink>
          </li>
        </ul>
        <div class="mt-6 grid gap-3">
          <template v-if="sessionUser">
            <a :href="APP_URL + '/'" class="btn-primary btn-lg w-full">{{ t('actions.openMailbox') }}</a>
          </template>
          <template v-else>
            <a :href="REGISTER_URL" class="btn-primary btn-lg w-full">{{ t('actions.getStarted') }}</a>
            <a :href="LOGIN_URL" class="btn-secondary btn-lg w-full">{{ t('actions.signIn') }}</a>
          </template>
        </div>
      </nav>
    </div>
  </header>
</template>
