<template>
  <div class="relative" ref="wrapperRef">
    <!-- Multiple mode: tag input -->
    <div
      v-if="multiple"
      class="flex flex-wrap items-center gap-1.5 min-h-[38px] px-2 py-1.5 border border-border rounded-md bg-background cursor-text focus-within:ring-2 focus-within:ring-ring"
      @click="focusInput"
    >
      <span
        v-for="user in selectedUsers"
        :key="user.id"
        class="inline-flex items-center gap-1 pl-2.5 pr-1 py-0.5 rounded-md bg-primary/10 text-primary text-sm max-w-[160px]"
      >
        <span class="truncate">{{ user.username }}</span>
        <button
          type="button"
          class="flex-shrink-0 w-4 h-4 flex items-center justify-center rounded-full hover:bg-primary/20 transition-colors"
          @mousedown.prevent="removeUser(user.id)"
        >
          <svg class="w-3 h-3" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round">
            <line x1="18" y1="6" x2="6" y2="18"/>
            <line x1="6" y1="6" x2="18" y2="18"/>
          </svg>
        </button>
      </span>
      <input
        ref="inputRef"
        v-model="query"
        type="text"
        :placeholder="selectedUsers.length === 0 ? placeholder : ''"
        :disabled="disabled"
        class="flex-1 min-w-[80px] bg-transparent text-sm outline-none border-none p-0 m-0"
        @input="onInput"
        @focus="showDropdown = true"
        @keydown.backspace="onBackspace"
      />
    </div>

    <!-- Single mode: regular input -->
    <template v-else>
      <input
        v-model="query"
        type="text"
        :placeholder="placeholder"
        :disabled="disabled"
        class="w-full px-3 py-2 border border-border rounded-md bg-background text-sm focus:outline-none focus:ring-2 focus:ring-ring"
        @input="onInput"
        @focus="showDropdown = true"
      />
      <div v-if="modelValue" class="mt-1.5 text-sm text-muted-foreground">
        {{ $t('common.selectedLabel') }} <span class="font-medium text-foreground">{{ modelValue.username }}</span>
        <span v-if="modelValue.nsUserId" class="text-xs ml-1">(NS: {{ modelValue.nsUserId }})</span>
      </div>
    </template>

    <!-- Loading indicator -->
    <div v-if="searching" class="absolute right-3 top-1/2 -translate-y-1/2 text-xs text-muted-foreground">
      {{ $t('common.searching') }}
    </div>

    <!-- Dropdown results -->
    <div
      v-if="showDropdown && filteredResults.length > 0"
      class="absolute z-10 mt-1 w-full bg-card border border-border rounded-md shadow-lg max-h-48 overflow-y-auto"
    >
      <button
        v-for="user in filteredResults"
        :key="user.id"
        type="button"
        class="w-full px-3 py-2 text-left text-sm hover:bg-accent flex items-center justify-between"
        @mousedown.prevent="selectUser(user)"
      >
        <span class="font-medium">{{ user.username }}</span>
        <span v-if="user.nsUserId" class="text-muted-foreground text-xs">NS: {{ user.nsUserId }}</span>
      </button>
    </div>
  </div>
</template>

<script setup>
import { translate as $t } from '@/i18n'
import { ref, computed, watch, onMounted, onBeforeUnmount } from 'vue'
import api from '@/api'

const props = defineProps({
  modelValue: { type: [Object, Array], default: null },
  multiple: { type: Boolean, default: false },
  placeholder: { type: String, default: $t('common.searchUsername') },
  disabled: { type: Boolean, default: false }
})

const emit = defineEmits(['update:modelValue'])

const query = ref('')
const results = ref([])
const searching = ref(false)
const showDropdown = ref(false)
const wrapperRef = ref(null)
const inputRef = ref(null)
let debounceTimer = null

// Selected users (for multiple mode)
const selectedUsers = computed(() => {
  if (!props.multiple) return []
  return Array.isArray(props.modelValue) ? props.modelValue : []
})

const selectedIds = computed(() => new Set(selectedUsers.value.map(u => u.id)))

// Filtered results (exclude already selected in multiple mode)
const filteredResults = computed(() =>
  props.multiple
    ? results.value.filter(u => !selectedIds.value.has(u.id))
    : results.value
)

function focusInput() {
  inputRef.value?.focus()
}

function onInput() {
  // In single mode, clear selection if query changes
  if (!props.multiple && props.modelValue && query.value !== props.modelValue.username) {
    emit('update:modelValue', null)
  }

  clearTimeout(debounceTimer)
  const q = query.value.trim()
  if (q.length < 2) {
    results.value = []
    return
  }

  searching.value = true
  debounceTimer = setTimeout(async () => {
    try {
      const res = await api.get('/users/search', { params: { q } })
      results.value = res.data || []
    } catch {
      results.value = []
    } finally {
      searching.value = false
    }
  }, 300)
}

function selectUser(user) {
  if (props.multiple) {
    if (!selectedIds.value.has(user.id)) {
      emit('update:modelValue', [...selectedUsers.value, user])
    }
    query.value = ''
    results.value = []
    showDropdown.value = false
    focusInput()
  } else {
    emit('update:modelValue', user)
    query.value = user.username
    results.value = []
    showDropdown.value = false
  }
}

function removeUser(userId) {
  emit('update:modelValue', selectedUsers.value.filter(u => u.id !== userId))
}

function onBackspace() {
  if (props.multiple && query.value === '' && selectedUsers.value.length > 0) {
    emit('update:modelValue', selectedUsers.value.slice(0, -1))
  }
}

function onClickOutside(e) {
  if (wrapperRef.value && !wrapperRef.value.contains(e.target)) {
    showDropdown.value = false
  }
}

// Sync query with single-mode modelValue
watch(() => props.modelValue, (val) => {
  if (!props.multiple && !val) {
    query.value = ''
    results.value = []
  }
})

onMounted(() => document.addEventListener('mousedown', onClickOutside))
onBeforeUnmount(() => document.removeEventListener('mousedown', onClickOutside))
</script>
