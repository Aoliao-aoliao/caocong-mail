<script setup>
import BaseIcon from '@/components/BaseIcon.vue'
import { useI18n } from '@/i18n/index.js'

const { t } = useI18n()

const FOLDER_ICONS = ['inbox', 'star', 'pencil', 'send', 'shield']
const AVATAR_TONES = ['bg-brand-500', 'bg-indigo-500', 'bg-rose-400']
</script>

<template>
  <!-- Product screenshot stand-in: drawn with CSS/SVG so no binary asset is needed. -->
  <figure class="relative">
    <div class="overflow-hidden rounded-panel border border-ink-200/80 bg-white shadow-lift">
      <div class="flex items-center gap-3 border-b border-ink-200/70 bg-ink-50/80 px-5 py-4">
        <span class="flex gap-1.5" aria-hidden="true">
          <span class="h-3 w-3 rounded-full bg-ink-300"></span>
          <span class="h-3 w-3 rounded-full bg-ink-300/70"></span>
          <span class="h-3 w-3 rounded-full bg-ink-300/50"></span>
        </span>
        <p class="truncate text-xs font-medium text-ink-600">{{ t('home.mock.windowTitle') }}</p>
        <span class="ml-auto hidden items-center gap-2 rounded-full border border-ink-200 bg-white px-3.5 py-1.5 text-[11px] text-ink-500 sm:flex">
          <BaseIcon name="eye" :size="13" />
          {{ t('home.mock.searchPlaceholder') }}
        </span>
      </div>

      <div class="grid grid-cols-1 sm:grid-cols-[11rem_1fr]">
        <div class="hidden flex-col gap-5 border-r border-ink-200/70 bg-ink-50/50 p-5 sm:flex">
          <span class="inline-flex items-center justify-center gap-1.5 rounded-full bg-brand-500 px-4 py-2 text-[11px] font-semibold text-white shadow-cta">
            <BaseIcon name="pencil" :size="13" />
            {{ t('home.mock.compose') }}
          </span>
          <ul class="space-y-1">
            <li
              v-for="(folder, i) in t('home.mock.folders')"
              :key="folder.label"
              class="flex items-center gap-2 rounded-xl px-2.5 py-2 text-[11px]"
              :class="i === 0 ? 'bg-brand-100 font-semibold text-brand-700' : 'text-ink-600'"
            >
              <BaseIcon :name="FOLDER_ICONS[i] || 'folder'" :size="13" />
              <span class="truncate">{{ folder.label }}</span>
              <span v-if="folder.count" class="ml-auto text-[10px] text-ink-400">{{ folder.count }}</span>
            </li>
          </ul>
          <p class="mt-auto truncate rounded-xl border border-ink-200 bg-white px-2.5 py-2 text-[10px] text-ink-500">
            {{ t('home.mock.accountLabel') }}
          </p>
        </div>

        <ul class="divide-y divide-ink-200/60">
          <li
            v-for="(msg, i) in t('home.mock.messages')"
            :key="msg.subject"
            class="flex gap-3.5 p-5"
            :class="i === 0 ? 'bg-brand-50/60' : ''"
          >
            <span
              class="mt-0.5 flex h-8 w-8 shrink-0 items-center justify-center rounded-full text-[11px] font-semibold text-white"
              :class="AVATAR_TONES[i % AVATAR_TONES.length]"
              aria-hidden="true"
            >{{ msg.from.slice(0, 1) }}</span>
            <div class="min-w-0 flex-1">
              <div class="flex items-baseline gap-2">
                <p class="truncate text-[0.8125rem] font-semibold text-ink-900">{{ msg.from }}</p>
                <span class="ml-auto shrink-0 text-[10px] text-ink-400">{{ msg.time }}</span>
              </div>
              <p class="mt-1 truncate text-[0.8125rem] font-medium text-ink-800">{{ msg.subject }}</p>
              <p class="mt-1 line-clamp-2 text-[11px] leading-relaxed text-ink-500">{{ msg.preview }}</p>
              <span v-if="msg.tag" class="mt-2.5 inline-flex rounded-full bg-brand-100 px-2.5 py-1 text-[10px] font-medium text-brand-700">
                {{ msg.tag }}
              </span>
            </div>
          </li>
        </ul>
      </div>
    </div>
    <figcaption class="mt-4 text-center text-[11px] text-ink-400">{{ t('home.mock.note') }}</figcaption>
  </figure>
</template>
