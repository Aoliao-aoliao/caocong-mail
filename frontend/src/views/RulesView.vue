<template>
  <div class="flex-1 flex flex-col h-full">
    <div class="border-b border-border px-4 md:px-6 py-4">
      <div class="flex items-center justify-between">
        <h1 class="text-xl font-semibold">{{ $t('nav.rules') }}</h1>
        <button
          @click="openEditor()"
          class="px-4 py-2 bg-primary text-primary-foreground rounded-md hover:opacity-90 text-sm"
        >
          {{ $t('rules.new') }}
        </button>
      </div>
    </div>

    <div class="flex-1 overflow-y-auto p-4 md:p-6">
      <div class="max-w-4xl mx-auto space-y-6">
        <div v-if="loading" class="bg-card border border-border rounded-lg p-8 text-center text-sm text-muted-foreground">
          {{ $t('rules.loading') }}
        </div>

        <div v-else-if="rules.length === 0" class="bg-card border border-border rounded-lg p-8 text-center">
          <div class="text-4xl mb-3">{{ $t('rules.filterGlyph') }}</div>
          <div class="text-lg font-medium">{{ $t('rules.empty') }}</div>
          <p class="text-sm text-muted-foreground mt-2">
            {{ $t('rules.emptyHint') }}
          </p>
          <button
            @click="openEditor()"
            class="mt-4 px-4 py-2 bg-primary text-primary-foreground rounded-md hover:opacity-90"
          >
            {{ $t('rules.createFirst') }}
          </button>
        </div>

        <div v-else class="space-y-3">
          <div
            v-for="rule in rules"
            :key="rule.id"
            class="bg-card border border-border rounded-lg p-4"
          >
            <div class="flex flex-col md:flex-row md:items-start justify-between gap-4">
              <div class="min-w-0 flex-1">
                <div class="flex items-center gap-2 flex-wrap">
                  <h2 class="text-base font-semibold">{{ rule.name }}</h2>
                  <span
                    :class="[
                      'text-xs px-2 py-0.5 rounded-full',
                      rule.isActive
                        ? 'bg-green-100 text-green-700 dark:bg-green-900/30 dark:text-green-400'
                        : 'bg-muted text-muted-foreground'
                    ]"
                  >
                    {{ rule.isActive ? $t('rules.enabledBadge') : $t('common.disabled') }}
                  </span>
                </div>

                <p v-if="rule.description" class="mt-2 text-sm text-muted-foreground">
                  {{ rule.description }}
                </p>

                <div class="mt-3 space-y-1 text-sm text-muted-foreground">
                  <div>
                    <span class="font-medium text-foreground">{{ $t('rules.conditionsLabel') }}</span>{{ formatConditions(rule.conditions) }}
                  </div>
                  <div>
                    <span class="font-medium text-foreground">{{ $t('rules.actionsLabel') }}</span>{{ formatActions(rule.actions) }}
                  </div>
                </div>
              </div>

              <div class="flex items-center gap-2 flex-wrap">
                <button
                  @click="toggleRule(rule)"
                  class="px-3 py-1 text-sm border border-border rounded-md hover:bg-accent"
                >
                  {{ rule.isActive ? $t('common.disable') : $t('common.enable2') }}
                </button>
                <button
                  @click="openEditor(rule)"
                  class="px-3 py-1 text-sm border border-border rounded-md hover:bg-accent"
                >
                  {{ $t('common.edit') }}
                </button>
                <button
                  @click="deleteRule(rule)"
                  class="px-3 py-1 text-sm border border-destructive text-destructive rounded-md hover:bg-destructive/10"
                >
                  {{ $t('common.delete') }}
                </button>
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>

    <div
      v-if="editorOpen"
      class="fixed inset-0 z-50 bg-black/50 p-4 flex items-center justify-center"
      @click.self="closeEditor"
    >
      <div class="w-full max-w-4xl max-h-[90vh] bg-card border border-border rounded-lg shadow-lg flex flex-col">
        <div class="flex items-center justify-between p-4 md:p-6 border-b border-border">
          <h2 class="text-xl font-semibold">{{ currentRule ? $t('rules.edit') : $t('rules.new') }}</h2>
          <button @click="closeEditor" class="text-muted-foreground hover:text-foreground">{{ $t('common.close') }}</button>
        </div>

        <div class="flex-1 overflow-y-auto p-4 md:p-6 space-y-6">
          <div class="grid gap-4 md:grid-cols-2">
            <div>
              <label class="block text-sm font-medium mb-2">{{ $t('rules.name') }}</label>
              <input
                v-model.trim="ruleForm.name"
                type="text"
                maxlength="64"
                :placeholder="$t('rules.namePlaceholder')"
                class="w-full px-3 py-2 border border-input rounded-md bg-background focus:outline-none focus:ring-2 focus:ring-ring"
              />
            </div>

            <div>
              <label class="block text-sm font-medium mb-2">{{ $t('rules.description') }}</label>
              <input
                v-model.trim="ruleForm.description"
                type="text"
                maxlength="120"
                :placeholder="$t('rules.descriptionPlaceholder')"
                class="w-full px-3 py-2 border border-input rounded-md bg-background focus:outline-none focus:ring-2 focus:ring-ring"
              />
            </div>
          </div>

          <div class="space-y-3">
            <div class="flex items-center justify-between gap-3 flex-wrap">
              <div class="flex items-center gap-2">
                <label class="text-sm font-medium">{{ $t('rules.whenConditions') }}</label>
                <select
                  v-model="ruleForm.conditions.matchType"
                  class="px-3 py-1 border border-input rounded-md bg-background text-sm"
                >
                  <option value="all">{{ $t('rules.matchAll') }}</option>
                  <option value="any">{{ $t('rules.matchAny') }}</option>
                </select>
              </div>
              <button @click="addCondition" class="px-3 py-1 text-sm border border-border rounded-md hover:bg-accent">
                {{ $t('rules.addCondition') }}
              </button>
            </div>

            <div class="space-y-2">
              <div
                v-for="(condition, index) in ruleForm.conditions.rules"
                :key="index"
                class="grid gap-2 md:grid-cols-[180px_140px_minmax(0,1fr)_auto]"
              >
                <select
                  v-model="condition.field"
                  @change="onFieldChange(condition)"
                  class="px-3 py-2 border border-input rounded-md bg-background"
                >
                  <option value="from">{{ $t('rules.fieldSender') }}</option>
                  <option value="to">{{ $t('rules.fieldRecipient') }}</option>
                  <option value="subject">{{ $t('rules.fieldSubject') }}</option>
                  <option value="body">{{ $t('rules.fieldBody') }}</option>
                  <option value="cc">{{ $t('rules.fieldCc') }}</option>
                  <option value="reply_to">{{ $t('rules.fieldReplyTo') }}</option>
                  <option value="header">{{ $t('rules.fieldHeader') }}</option>
                  <option value="has_attachment">{{ $t('rules.fieldHasAttachmentOpt') }}</option>
                  <option value="size_gt">{{ $t('rules.fieldSizeGt') }}</option>
                  <option value="size_lt">{{ $t('rules.fieldSizeLt') }}</option>
                </select>

                <select
                  v-model="condition.operator"
                  class="px-3 py-2 border border-input rounded-md bg-background"
                >
                  <option v-if="isBooleanField(condition.field)" value="is_true">{{ $t('common.yes') }}</option>
                  <option v-if="isBooleanField(condition.field)" value="is_false">{{ $t('common.no') }}</option>
                  <option v-if="isSizeField(condition.field)" value="greater_than">{{ $t('rules.opGt') }}</option>
                  <option v-if="isSizeField(condition.field)" value="less_than">{{ $t('rules.opLt') }}</option>
                  <template v-if="!isBooleanField(condition.field) && !isSizeField(condition.field)">
                    <option value="contains">{{ $t('rules.opContains') }}</option>
                    <option value="not_contains">{{ $t('rules.opNotContains') }}</option>
                    <option value="equals">{{ $t('rules.opEquals') }}</option>
                  </template>
                </select>

                <div>
                  <input
                    v-if="!isBooleanField(condition.field)"
                    v-model="condition.value"
                    :type="isSizeField(condition.field) ? 'number' : 'text'"
                    min="0"
                    :placeholder="isSizeField(condition.field) ? $t('rules.bytesPlaceholder') : $t('rules.valuePlaceholder')"
                    class="w-full px-3 py-2 border border-input rounded-md bg-background focus:outline-none focus:ring-2 focus:ring-ring"
                  />
                  <div v-else class="h-full flex items-center text-sm text-muted-foreground">
                    {{ $t('rules.noValueNeeded') }}
                  </div>
                  <p v-if="isSizeField(condition.field) && condition.value" class="text-xs text-muted-foreground mt-1">
                    {{ formatBytes(condition.value) }}
                  </p>
                </div>

                <button
                  @click="removeCondition(index)"
                  :disabled="ruleForm.conditions.rules.length <= 1"
                  class="px-3 py-2 text-sm border border-border rounded-md hover:bg-accent disabled:opacity-50"
                >
                  {{ $t('common.delete') }}
                </button>
              </div>
            </div>
          </div>

          <div class="space-y-3">
            <div class="flex items-center justify-between gap-3 flex-wrap">
              <label class="text-sm font-medium">{{ $t('rules.thenActions') }}</label>
              <button @click="addAction" class="px-3 py-1 text-sm border border-border rounded-md hover:bg-accent">
                {{ $t('rules.addAction') }}
              </button>
            </div>

            <div class="space-y-2">
              <div
                v-for="(action, index) in ruleForm.actions.actions"
                :key="index"
                class="grid gap-2 md:grid-cols-[220px_minmax(0,1fr)_auto]"
              >
                <select
                  v-model="action.type"
                  @change="resetActionValue(action)"
                  class="px-3 py-2 border border-input rounded-md bg-background"
                >
                  <option value="add_tag">{{ $t('rules.actionAddTag') }}</option>
                  <option value="move_to_folder">{{ $t('rules.actionMoveFolder') }}</option>
                  <option value="mark_read">{{ $t('rules.actionMarkRead') }}</option>
                  <option value="mark_flagged">{{ $t('rules.actionStar') }}</option>
                  <option value="forward">{{ $t('rules.actionForward') }}</option>
                  <option value="delete">{{ $t('rules.actionDelete') }}</option>
                  <option value="mark_spam">{{ $t('rules.actionMarkSpam') }}</option>
                  <option value="notify">{{ $t('rules.actionNotify') }}</option>
                </select>

                <div>
                  <select
                    v-if="action.type === 'add_tag'"
                    v-model="action.value"
                    class="w-full px-3 py-2 border border-input rounded-md bg-background"
                  >
                    <option value="">{{ $t('rules.selectLabel') }}</option>
                    <option v-for="tag in tags" :key="tag.id" :value="String(tag.id)">{{ tag.name }}</option>
                  </select>

                  <select
                    v-else-if="action.type === 'move_to_folder'"
                    v-model="action.value"
                    class="w-full px-3 py-2 border border-input rounded-md bg-background"
                  >
                    <option value="">{{ $t('rules.selectFolder') }}</option>
                    <option value="system:inbox">{{ $t('nav.inbox') }}</option>
                    <option value="system:archived">{{ $t('rules.folderArchive') }}</option>
                    <option value="system:spam">{{ $t('nav.spam') }}</option>
                    <option value="system:trash">{{ $t('rules.folderTrash') }}</option>
                  </select>

                  <select
                    v-else-if="action.type === 'forward'"
                    v-model="action.value"
                    class="w-full px-3 py-2 border border-input rounded-md bg-background"
                  >
                    <option value="">{{ $t('rules.selectVerifiedMailbox') }}</option>
                    <option v-for="email in verifiedEmails" :key="email.id" :value="email.email">
                      {{ email.email }}
                    </option>
                  </select>

                  <div v-else class="h-full flex items-center text-sm text-muted-foreground">
                    {{ $t('rules.noParams') }}
                  </div>
                </div>

                <button
                  @click="removeAction(index)"
                  :disabled="ruleForm.actions.actions.length <= 1"
                  class="px-3 py-2 text-sm border border-border rounded-md hover:bg-accent disabled:opacity-50"
                >
                  {{ $t('common.delete') }}
                </button>
              </div>
            </div>
          </div>

          <label class="flex items-center gap-3 text-sm cursor-pointer">
            <input v-model="ruleForm.isActive" type="checkbox" class="w-4 h-4 rounded border-input" />
            <span>{{ $t('rules.enableOnSave') }}</span>
          </label>
        </div>

        <div class="flex justify-end gap-3 p-4 md:p-6 border-t border-border">
          <button @click="closeEditor" class="px-4 py-2 border border-border rounded-md hover:bg-accent">
            {{ $t('common.cancel') }}
          </button>
          <button
            @click="saveRule"
            :disabled="saving || !isFormValid"
            class="px-4 py-2 bg-primary text-primary-foreground rounded-md hover:opacity-90 disabled:opacity-50"
          >
            {{ saving ? $t('common.saving') : currentRule ? $t('rules.saveChanges') : $t('rules.create') }}
          </button>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup>
import { translate as $t } from '@/i18n'
import { computed, onMounted, ref } from 'vue'
import { domainAPI, labelAPI, ruleAPI } from '@/api'
import { useUIStore } from '@/stores/ui'

const ui = useUIStore()

const rules = ref([])
const tags = ref([])
const verifiedEmails = ref([])

const loading = ref(false)
const editorOpen = ref(false)
const currentRule = ref(null)
const saving = ref(false)
const ruleForm = ref(createDefaultForm())

const booleanFields = new Set(['has_attachment'])
const sizeFields = new Set(['size_gt', 'size_lt'])
const noValueActions = new Set(['mark_read', 'mark_flagged', 'delete', 'mark_spam', 'notify'])

const fieldLabels = {
  from: $t('rules.fieldSender'),
  to: $t('rules.fieldRecipient'),
  subject: $t('rules.fieldSubject'),
  body: $t('rules.fieldBody'),
  cc: $t('rules.fieldCc'),
  reply_to: $t('rules.fieldReplyTo'),
  header: $t('rules.fieldHeader'),
  has_attachment: $t('rules.fieldHasAttachment'),
  size_gt: $t('rules.fieldSizeGt'),
  size_lt: $t('rules.fieldSizeLt')
}

const operatorLabels = {
  contains: $t('rules.opContains'),
  not_contains: $t('rules.opNotContains'),
  equals: $t('rules.opEquals'),
  is_true: $t('common.yes'),
  is_false: $t('common.no'),
  greater_than: $t('rules.opGt'),
  less_than: $t('rules.opLt')
}

const systemFolderLabels = {
  'system:inbox': $t('nav.inbox'),
  'system:archived': $t('rules.folderArchive'),
  'system:spam': $t('nav.spam'),
  'system:trash': $t('rules.folderTrash')
}

const actionLabels = {
  add_tag: $t('rules.actionAddTag'),
  move_to_folder: $t('rules.actionMoveFolder'),
  mark_read: $t('rules.actionMarkRead'),
  mark_flagged: $t('rules.actionStar'),
  forward: $t('rules.actionForward'),
  delete: $t('rules.actionDelete'),
  mark_spam: $t('rules.actionMarkSpam'),
  notify: $t('rules.actionNotify')
}

function createDefaultForm() {
  return {
    name: '',
    description: '',
    conditions: {
      matchType: 'all',
      rules: [{ field: 'from', operator: 'contains', value: '' }]
    },
    actions: {
      actions: [{ type: 'add_tag', value: '' }]
    },
    isActive: true
  }
}

const isFormValid = computed(() => {
  if (!ruleForm.value.name.trim()) return false

  const hasValidCondition = ruleForm.value.conditions.rules.every((condition) => {
    if (isBooleanField(condition.field)) return true
    return String(condition.value ?? '').trim() !== ''
  })

  if (!hasValidCondition) return false

  return ruleForm.value.actions.actions.every((action) => {
    if (noValueActions.has(action.type)) return true
    return String(action.value ?? '').trim() !== ''
  })
})

function isBooleanField(field) {
  return booleanFields.has(field)
}

function isSizeField(field) {
  return sizeFields.has(field)
}

function normalizeRule(rule) {
  return {
    ...rule,
    isActive: Boolean(rule.isActive),
    conditions: {
      matchType: rule?.conditions?.matchType || rule?.conditions?.logic || 'all',
      rules: Array.isArray(rule?.conditions?.rules)
        ? rule.conditions.rules.map((condition) => ({
            field: condition.field || 'from',
            operator: condition.operator || condition.op || 'contains',
            value: normalizeValue(condition.value)
          }))
        : [{ field: 'from', operator: 'contains', value: '' }]
    },
    actions: {
      actions: Array.isArray(rule?.actions?.actions)
        ? rule.actions.actions.map((action) => ({
            type: action.type || 'mark_read',
            value: normalizeValue(action.value)
          }))
        : [{ type: 'mark_read', value: '' }]
    }
  }
}

function normalizeValue(value) {
  if (value === undefined || value === null) return ''
  if (typeof value === 'string') return value
  return String(value)
}

async function loadData() {
  loading.value = true
  try {
    const [ruleRes, tagRes, emailRes] = await Promise.allSettled([
      ruleAPI.list(),
      labelAPI.list(),
      domainAPI.listVerifiedEmails()
    ])

    if (ruleRes.status === 'fulfilled') {
      rules.value = Array.isArray(ruleRes.value.data) ? ruleRes.value.data.map(normalizeRule) : []
    } else {
      ui.toast($t('rules.loadFailed'), 'error')
    }

    if (tagRes.status === 'fulfilled') {
      tags.value = Array.isArray(tagRes.value.data) ? tagRes.value.data : []
    } else {
      tags.value = []
    }

    if (emailRes.status === 'fulfilled') {
      verifiedEmails.value = Array.isArray(emailRes.value.data)
        ? emailRes.value.data.filter((item) => item.status === 'verified')
        : []
    } else {
      verifiedEmails.value = []
    }
  } finally {
    loading.value = false
  }
}

function openEditor(rule = null) {
  currentRule.value = rule
  ruleForm.value = rule ? structuredClone(normalizeRule(rule)) : createDefaultForm()
  editorOpen.value = true
}

function closeEditor() {
  editorOpen.value = false
  currentRule.value = null
  ruleForm.value = createDefaultForm()
}

function addCondition() {
  ruleForm.value.conditions.rules.push({ field: 'from', operator: 'contains', value: '' })
}

function removeCondition(index) {
  if (ruleForm.value.conditions.rules.length <= 1) return
  ruleForm.value.conditions.rules.splice(index, 1)
}

function addAction() {
  ruleForm.value.actions.actions.push({ type: 'mark_read', value: '' })
}

function removeAction(index) {
  if (ruleForm.value.actions.actions.length <= 1) return
  ruleForm.value.actions.actions.splice(index, 1)
}

function onFieldChange(condition) {
  if (isBooleanField(condition.field)) {
    condition.operator = 'is_true'
    condition.value = ''
    return
  }

  if (isSizeField(condition.field)) {
    condition.operator = condition.field === 'size_lt' ? 'less_than' : 'greater_than'
    condition.value = ''
    return
  }

  condition.operator = 'contains'
  condition.value = ''
}

function resetActionValue(action) {
  action.value = ''
}

function formatConditions(conditions) {
  const items = conditions?.rules || []
  if (items.length === 0) return $t('rules.noConditions')

  const text = items.map((condition) => {
    const field = fieldLabels[condition.field] || condition.field
    const operator = operatorLabels[condition.operator] || condition.operator

    if (isBooleanField(condition.field)) {
      return $t('rules.condBoolean', { field, operator })
    }

    if (isSizeField(condition.field)) {
      return $t('rules.condSize', { field, operator, value: formatBytes(condition.value) })
    }

    return $t('rules.condText', { field, operator, value: condition.value })
  })

  return text.join(conditions?.matchType === 'any' ? $t('rules.joinAny') : $t('rules.joinAll'))
}

function formatActions(actions) {
  const items = actions?.actions || []
  if (items.length === 0) return $t('rules.noActions')

  return items.map((action) => {
    switch (action.type) {
      case 'add_tag': {
        const tag = tags.value.find((item) => String(item.id) === String(action.value))
        return $t('rules.actAddTag', { name: tag?.name || action.value || $t('rules.notSelected') })
      }
      case 'move_to_folder':
        return $t('rules.actMoveTo', { name: systemFolderLabels[action.value] || action.value || $t('rules.notSelected') })
      case 'forward':
        return $t('rules.actForward', { address: action.value || $t('rules.notSelected') })
      default:
        return actionLabels[action.type] || action.type
    }
  }).join($t('rules.joinActions'))
}

function formatBytes(bytes) {
  const value = Number(bytes) || 0
  if (!value) return '0 B'
  if (value >= 1024 * 1024) return `${(value / (1024 * 1024)).toFixed(1)} MB`
  if (value >= 1024) return `${(value / 1024).toFixed(1)} KB`
  return `${value} B`
}

async function saveRule() {
  if (!isFormValid.value) return

  saving.value = true
  try {
    const payload = {
      name: ruleForm.value.name.trim(),
      description: ruleForm.value.description.trim(),
      conditions: {
        matchType: ruleForm.value.conditions.matchType,
        rules: ruleForm.value.conditions.rules.map((condition) => ({
          field: condition.field,
          operator: condition.operator,
          value: isBooleanField(condition.field) ? '' : normalizeValue(condition.value).trim()
        }))
      },
      actions: {
        actions: ruleForm.value.actions.actions.map((action) => ({
          type: action.type,
          value: normalizeValue(action.value).trim()
        }))
      },
      isActive: ruleForm.value.isActive
    }

    if (currentRule.value) {
      await ruleAPI.update(currentRule.value.id, payload)
    } else {
      await ruleAPI.create(payload)
    }

    ui.toast(currentRule.value ? $t('rules.updated') : $t('rules.created'), 'success')
    closeEditor()
    await loadData()
  } catch (error) {
    ui.toast(currentRule.value ? $t('rules.updateFailed') : $t('rules.createFailed'), 'error')
  } finally {
    saving.value = false
  }
}

async function toggleRule(rule) {
  try {
    const response = await ruleAPI.toggle(rule.id)
    rule.isActive = Boolean(response?.data?.is_enabled ?? !rule.isActive)
    ui.toast(rule.isActive ? $t('rules.enabledToast') : $t('rules.disabledToast'), 'success')
  } catch (error) {
    ui.toast($t('rules.toggleFailed'), 'error')
  }
}

function deleteRule(rule) {
  ui.showConfirm(
    $t('rules.deleteTitle'),
    $t('rules.deleteConfirm', { name: rule.name }),
    async () => {
      try {
        await ruleAPI.delete(rule.id)
        ui.toast($t('rules.deleted'), 'success')
        await loadData()
      } catch (error) {
        ui.toast($t('rules.deleteFailed'), 'error')
      }
    }
  )
}

onMounted(() => {
  loadData()
})
</script>
