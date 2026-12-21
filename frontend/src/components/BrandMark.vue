<script setup>
// Logo + name for the top-left corner of every shell (sidebar, admin, sign-in).
// Enterprises that reach the webmail through one of their own domains see their
// own logo and name here; everyone else sees the platform's.
import { computed, ref, watch } from 'vue'
import { useBrandingStore } from '@/stores/branding'
import { publicAsset } from '@/utils/appUrl'

const props = defineProps({
  // Empty string renders a plain element instead of a link.
  to: { type: String, default: '/' },
  // When set, renders a plain <a> tag (navigates outside the SPA).
  // Use "/" to link to the root domain from inside /app/.
  externalLink: { type: String, default: '' },
  size: { type: String, default: 'md' },
  showName: { type: Boolean, default: true },
  nameClass: { type: String, default: 'text-foreground' },
})

// Shipped in public/, so it resolves without a request to the API. This is the
// full-size mark; favicon.svg is a separate, chunkier cut for 16px tabs.
const PLATFORM_LOGO = publicAsset('brand/caocong-mail-mark.svg')

const branding = useBrandingStore()

// An organisation whose logo went missing should still get a usable mark.
const logoFailed = ref(false)
watch(() => branding.logoUrl, () => { logoFailed.value = false })

const logoSrc = computed(() => (branding.logoUrl && !logoFailed.value ? branding.logoUrl : PLATFORM_LOGO))
const logoBox = computed(() => ({ sm: 'h-6 w-6', md: 'h-8 w-8', lg: 'h-9 w-9' })[props.size] || 'h-8 w-8')
const nameSize = computed(() => ({ sm: 'text-base', md: 'text-lg', lg: 'text-[1.45rem]' })[props.size] || 'text-lg')
</script>

<template>
  <component :is="externalLink ? 'a' : (to ? 'RouterLink' : 'div')"
             :to="!externalLink && to ? to : undefined"
             :href="externalLink || undefined"
             class="flex min-w-0 items-center gap-2">
    <img :src="logoSrc" :alt="branding.brandName" :class="[logoBox, 'flex-shrink-0 rounded-lg object-contain']"
         @error="logoFailed = true" />
    <span v-if="showName" :class="[nameSize, nameClass, 'wordmark truncate leading-none']">
      {{ branding.brandName }}
    </span>
  </component>
</template>
