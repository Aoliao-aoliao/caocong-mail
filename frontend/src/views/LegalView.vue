<template>
  <div class="h-dvh bg-background text-foreground overflow-y-auto">
    <div class="max-w-4xl mx-auto px-4 py-10 space-y-6">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <div>
          <div class="text-sm text-muted-foreground">{{ $t('legal.publicDocs') }}</div>
          <h1 class="text-3xl font-bold mt-1">{{ title }}</h1>
        </div>
        <div class="flex items-center gap-2">
          <LangSwitch />
          <router-link to="/legal/terms" :class="kind === 'terms' ? 'btn btn-sm btn-primary' : 'btn btn-sm btn-outline'">
            {{ $t('common.terms') }}
          </router-link>
          <router-link to="/legal/privacy" :class="kind === 'privacy' ? 'btn btn-sm btn-primary' : 'btn btn-sm btn-outline'">
            {{ $t('common.privacy') }}
          </router-link>
          <router-link to="/login" class="btn btn-ghost btn-sm">{{ $t('common.backToLogin') }}</router-link>
        </div>
      </div>

      <div class="card">
        <div class="p-6 space-y-4">
          <div class="border-b border-border pb-4">
            <div class="text-2xl font-semibold">{{ title }}</div>
          </div>
          <div class="whitespace-pre-wrap break-words text-sm leading-7">{{ content }}</div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import { translate as $t } from '@/i18n'
import LangSwitch from '@/components/LangSwitch.vue'

const route = useRoute()
const kind = computed(() => route.params.kind)

const title = computed(() => (kind.value === 'terms' ? $t('common.terms') : $t('common.privacy')))
const content = computed(() => $t(kind.value === 'terms' ? 'legal.termsText' : 'legal.privacyText'))
</script>
