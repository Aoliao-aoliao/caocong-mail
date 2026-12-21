<template>
  <div class="bg-card border border-border rounded-lg p-4 md:p-6 mt-6">
    <div class="flex flex-col gap-3 md:flex-row md:items-start md:justify-between mb-4">
      <div>
        <h2 class="text-lg font-semibold">{{ $t('mailboxes.autoReply') }}</h2>
        <p class="text-sm text-muted-foreground mt-1">
          {{ $t('autoReply.intro') }}
        </p>
      </div>
      <label class="inline-flex items-center gap-2 text-sm">
        <input v-model="globalSetting.enabled" type="checkbox" class="w-4 h-4 rounded border-input" />
        <span>{{ globalSetting.enabled ? $t('common.enabled2') : $t('common.off') }}</span>
      </label>
    </div>

    <div class="space-y-4">
      <div class="rounded-lg border border-border bg-accent/20 p-4 space-y-4">
        <div class="flex items-center justify-between gap-4">
          <div>
            <div class="text-sm font-medium">{{ $t('autoReply.global') }}</div>
            <div class="text-xs text-muted-foreground mt-1">{{ $t('autoReply.globalHint') }}</div>
          </div>
          <span class="text-xs text-muted-foreground">{{ globalSetting.replyScope === 'external_only' ? $t('autoReply.scopeExternal') : $t('autoReply.scopeAll') }}</span>
        </div>

        <div>
          <label class="block text-sm font-medium mb-1.5">{{ $t('autoReply.scope') }}</label>
          <select v-model="globalSetting.replyScope" class="px-3 py-2 border border-input rounded-md bg-background text-sm w-full">
            <option value="all">{{ $t('autoReply.scopeAll') }}</option>
            <option value="external_only">{{ $t('autoReply.scopeExternal') }}</option>
          </select>
        </div>

        <div>
          <label class="block text-sm font-medium mb-1.5">{{ $t('mailboxes.autoReplySubject') }}</label>
          <input v-model="globalSetting.subject" class="w-full px-3 py-2 border border-input rounded-md bg-background focus:outline-none focus:ring-2 focus:ring-ring text-sm" :placeholder="$t('autoReply.subjectPlaceholder')" />
        </div>

        <div class="grid gap-3 md:grid-cols-2">
          <div>
            <label class="block text-sm font-medium mb-1.5">{{ $t('autoReply.startTime') }}</label>
            <input v-model="globalSetting.startAt" type="datetime-local" class="w-full px-3 py-2 border border-input rounded-md bg-background focus:outline-none focus:ring-2 focus:ring-ring text-sm" />
          </div>
          <div>
            <label class="block text-sm font-medium mb-1.5">{{ $t('autoReply.endTime') }}</label>
            <input v-model="globalSetting.endAt" type="datetime-local" class="w-full px-3 py-2 border border-input rounded-md bg-background focus:outline-none focus:ring-2 focus:ring-ring text-sm" />
          </div>
        </div>

        <div>
          <label class="block text-sm font-medium mb-1.5">{{ $t('mailboxes.autoReplyBody') }}</label>
          <textarea v-model="globalSetting.bodyText" rows="6" class="w-full px-3 py-2 border border-input rounded-md bg-background focus:outline-none focus:ring-2 focus:ring-ring resize-y text-sm" :placeholder="$t('autoReply.bodyPlaceholder')"></textarea>
        </div>

        <div class="text-xs text-muted-foreground space-y-1">
          <div>{{ $t('autoReply.fromHint') }}</div>
          <div>{{ $t('autoReply.skipHint') }}</div>
        </div>

        <div class="flex gap-2">
          <button @click="saveGlobal" class="px-4 py-2 bg-primary text-primary-foreground rounded-md text-sm font-medium hover:opacity-90 transition-opacity">{{ $t('autoReply.saveGlobal') }}</button>
        </div>
      </div>

      <div class="rounded-lg border border-border p-4 space-y-4">
        <div class="flex flex-col gap-2 md:flex-row md:items-start md:justify-between">
          <div>
            <div class="text-sm font-medium">{{ $t('autoReply.perMailbox') }}</div>
            <div class="text-xs text-muted-foreground mt-1">{{ $t('autoReply.perMailboxHint') }}</div>
          </div>
          <div class="text-xs text-muted-foreground">{{ $t('autoReply.noOverridesCount') }}</div>
        </div>

        <div class="grid gap-3 md:grid-cols-2">
          <div>
            <label class="block text-sm font-medium mb-1.5">{{ $t('sharing.selectMailbox') }}</label>
            <select v-model="selectedMailbox" class="w-full px-3 py-2 border border-input rounded-md bg-background text-sm">
              <option value="">{{ $t('sharing.pickMailbox') }}</option>
              <option v-for="m in mailboxes" :key="m.id" :value="m.id">{{ m.address }}</option>
            </select>
          </div>
          <div class="rounded-lg border border-border bg-muted/20 p-3">
            <div class="text-xs font-medium text-muted-foreground mb-2">{{ $t('autoReply.existingOverrides') }}</div>
            <div class="text-xs text-muted-foreground">{{ $t('autoReply.noOverrides') }}</div>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup>
import { ref } from 'vue'

defineProps({
  mailboxes: {
    type: Array,
    required: true
  }
})

const globalSetting = ref({
  enabled: false,
  replyScope: 'all',
  subject: '',
  bodyText: '',
  startAt: '',
  endAt: ''
})

const selectedMailbox = ref('')

function saveGlobal() {}
</script>
