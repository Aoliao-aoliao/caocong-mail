<script setup>
import { ref } from 'vue'
import BaseIcon from '@/components/BaseIcon.vue'

const props = defineProps({
  items: { type: Array, default: () => [] },
  idPrefix: { type: String, default: 'faq' },
})

const openIndex = ref(0)

function toggle(index) {
  openIndex.value = openIndex.value === index ? -1 : index
}
</script>

<template>
  <div class="divide-y divide-ink-200/70 overflow-hidden rounded-card border border-ink-200/70 bg-white">
    <div v-for="(item, i) in props.items" :key="i">
      <h3>
        <button
          type="button"
          class="flex w-full items-center justify-between gap-5 px-6 py-6 text-left transition-colors hover:bg-brand-50/50 sm:px-8"
          :id="`${props.idPrefix}-trigger-${i}`"
          :aria-expanded="openIndex === i"
          :aria-controls="`${props.idPrefix}-panel-${i}`"
          @click="toggle(i)"
        >
          <span class="text-base font-semibold text-ink-900 sm:text-lg">{{ item.q }}</span>
          <span
            class="flex h-8 w-8 shrink-0 items-center justify-center rounded-full bg-brand-100 text-brand-600 transition-transform duration-200"
            :class="openIndex === i ? 'rotate-180' : ''"
          >
            <BaseIcon name="chevronDown" :size="17" />
          </span>
        </button>
      </h3>
      <div
        v-show="openIndex === i"
        :id="`${props.idPrefix}-panel-${i}`"
        role="region"
        :aria-labelledby="`${props.idPrefix}-trigger-${i}`"
        class="px-6 pb-7 sm:px-8"
      >
        <p class="max-w-3xl text-[0.9375rem] leading-[1.75] text-ink-600">{{ item.a }}</p>
      </div>
    </div>
  </div>
</template>
