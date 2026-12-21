<template>
  <div class="flex-1 flex flex-col h-full">
    <div class="border-b border-border px-4 md:px-6 py-4">
      <h1 class="text-xl font-semibold">{{ $t('nav.sharing') }}</h1>
    </div>

    <div class="flex-1 overflow-y-auto p-4 md:p-6">
      <div class="max-w-5xl mx-auto space-y-6">
        <section class="bg-card border border-border rounded-lg p-4 md:p-6">
          <h2 class="text-lg font-semibold mb-4">{{ $t('sharing.create') }}</h2>

          <div class="grid gap-4 lg:grid-cols-2">
            <div>
              <label class="block text-sm font-medium mb-2">{{ $t('sharing.selectMailbox') }}</label>
              <select v-model="form.mailboxId" @change="onMailboxChange" class="w-full px-3 py-2 border border-input rounded-md bg-background">
                <option value="">{{ $t('sharing.pickMailbox') }}</option>
                <option v-for="mailbox in ownedMailboxes" :key="mailbox.id" :value="mailbox.id">{{ mailbox.address }}</option>
              </select>
            </div>

            <div>
              <label class="block text-sm font-medium mb-2">{{ $t('sharing.selectRecipients') }}</label>
              <UserSearchInput v-model="form.grantees" :multiple="true" :placeholder="$t('sharing.searchUserPlaceholder')" />
            </div>
          </div>

          <div v-if="form.mailboxId" class="mt-5 pt-5 border-t border-border space-y-4">
            <div class="flex items-center gap-4 flex-wrap">
              <span class="text-sm font-medium">{{ $t('sharing.scope') }}</span>
              <label class="flex items-center gap-2 text-sm cursor-pointer">
                <input v-model="form.scopeType" type="radio" value="all" class="w-4 h-4" />
                <span>{{ $t('sharing.scopeAll') }}</span>
              </label>
              <label class="flex items-center gap-2 text-sm cursor-pointer">
                <input v-model="form.scopeType" type="radio" value="selective" class="w-4 h-4" />
                <span>{{ $t('sharing.scopeCustom') }}</span>
              </label>
            </div>

            <div v-if="form.scopeType === 'selective'" class="grid gap-4 lg:grid-cols-3">
              <div class="space-y-2">
                <div class="text-sm font-medium">{{ $t('sharing.systemFolders') }}</div>
                <div class="flex flex-wrap gap-2">
                  <label v-for="folder in systemFolders" :key="folder.id" :class="chipClass(form.sysFolders.has(folder.id))">
                    <input type="checkbox" class="sr-only" :checked="form.sysFolders.has(folder.id)" @change="toggleSet(form.sysFolders, folder.id)" />
                    <span>{{ folder.name }}</span>
                  </label>
                </div>
              </div>

              <div class="space-y-2">
                <div class="text-sm font-medium">{{ $t('sharing.customFolders') }}</div>
                <div v-if="customFolders.length > 0" class="flex flex-wrap gap-2">
                  <label v-for="folder in customFolders" :key="folder.id" :class="chipClass(form.customFolders.has(folder.id))">
                    <input type="checkbox" class="sr-only" :checked="form.customFolders.has(folder.id)" @change="toggleSet(form.customFolders, folder.id)" />
                    <span>{{ folder.icon || '[]' }} {{ folder.name }}</span>
                  </label>
                </div>
                <p v-else class="text-sm text-muted-foreground">{{ $t('sharing.noCustomFolders') }}</p>
              </div>

              <div class="space-y-2">
                <div class="text-sm font-medium">{{ $t('nav.labels') }}</div>
                <div v-if="labels.length > 0" class="flex flex-wrap gap-2">
                  <label v-for="label in labels" :key="label.id" :class="chipClass(form.tags.has(label.id))">
                    <input type="checkbox" class="sr-only" :checked="form.tags.has(label.id)" @change="toggleSet(form.tags, label.id)" />
                    <span class="w-2.5 h-2.5 rounded-full" :style="{ backgroundColor: label.color || '#888' }"></span>
                    <span>{{ label.name }}</span>
                  </label>
                </div>
                <p v-else class="text-sm text-muted-foreground">{{ $t('sharing.noLabels') }}</p>
              </div>
            </div>

            <p v-if="form.scopeType === 'selective' && !hasSelectiveScope" class="text-sm text-destructive">
              {{ $t('sharing.scopeCustomHint') }}
            </p>

            <div class="flex justify-end">
              <button @click="sendInvitation" :disabled="submitting || !isInvitationValid" class="px-4 py-2 bg-primary text-primary-foreground rounded-md hover:opacity-90 disabled:opacity-50">
                {{ submitting ? $t('sharing.sending') : $t('sharing.sendShare') }}
              </button>
            </div>
          </div>
        </section>

        <section v-if="loading" class="bg-card border border-border rounded-lg p-8 text-center text-sm text-muted-foreground">
          {{ $t('sharing.loading') }}
        </section>

        <template v-else>
          <section v-if="grantedGroups.length > 0" class="bg-card border border-border rounded-lg p-4 md:p-6">
            <h2 class="text-lg font-semibold mb-4">{{ $t('sharing.outgoing') }}</h2>

            <div class="space-y-5">
              <div v-for="group in grantedGroups" :key="group.mailboxId" class="space-y-3">
                <div class="flex items-center justify-between gap-4">
                  <div class="font-medium break-all">{{ group.mailboxAddress }}</div>
                  <button @click="revokeAll(group.mailboxId, group.mailboxAddress)" class="px-3 py-1.5 text-sm border border-destructive text-destructive rounded-md hover:bg-destructive/10">
                    {{ $t('sharing.revokeAll') }}
                  </button>
                </div>

                <div class="space-y-2">
                  <div v-for="item in group.items" :key="item.id" class="border border-border rounded-lg overflow-hidden">
                    <div class="px-4 py-3 flex items-center justify-between gap-4">
                      <div class="min-w-0">
                        <div class="flex items-center gap-2 flex-wrap">
                          <span class="font-medium">{{ item.granteeName }}</span>
                          <span class="text-xs px-2 py-0.5 rounded-full bg-green-100 text-green-700 dark:bg-green-900/30 dark:text-green-400">{{ $t('sharing.active') }}</span>
                          <span v-if="hasScope(item)" class="text-xs text-muted-foreground">{{ $t('sharing.partial') }}</span>
                        </div>
                        <div class="text-sm text-muted-foreground mt-1">{{ formatAllowed(item) }}</div>
                        <div class="text-xs text-muted-foreground mt-1">{{ $t('sharing.readActivity', { summary: formatActivity(item.id) }) }}</div>
                      </div>

                      <div class="flex items-center gap-2 flex-wrap">
                        <button @click="startEditScope(item)" class="px-3 py-1.5 text-sm border border-border rounded-md hover:bg-accent">
                          {{ $t('sharing.editScope') }}
                        </button>
                        <button @click="revokeShare(item.id)" class="px-3 py-1.5 text-sm border border-destructive text-destructive rounded-md hover:bg-destructive/10">
                          {{ $t('sharing.revoke') }}
                        </button>
                      </div>
                    </div>

                    <div v-if="editingShare === item.id" class="px-4 pb-4 pt-1 border-t border-border space-y-4">
                      <div class="flex items-center gap-4 flex-wrap">
                        <label class="flex items-center gap-2 text-sm cursor-pointer">
                          <input v-model="editForm.scopeType" type="radio" value="all" class="w-4 h-4" />
                          <span>{{ $t('sharing.scopeAll') }}</span>
                        </label>
                        <label class="flex items-center gap-2 text-sm cursor-pointer">
                          <input v-model="editForm.scopeType" type="radio" value="selective" class="w-4 h-4" />
                          <span>{{ $t('sharing.scopeCustom') }}</span>
                        </label>
                      </div>

                      <div v-if="editForm.scopeType === 'selective'" class="grid gap-4 lg:grid-cols-3">
                        <div class="space-y-2">
                          <div class="text-sm font-medium">{{ $t('sharing.systemFolders') }}</div>
                          <div class="flex flex-wrap gap-2">
                            <label v-for="folder in systemFolders" :key="`edit-sys-${folder.id}`" :class="chipClass(editForm.sysFolders.has(folder.id))">
                              <input type="checkbox" class="sr-only" :checked="editForm.sysFolders.has(folder.id)" @change="toggleSet(editForm.sysFolders, folder.id)" />
                              <span>{{ folder.name }}</span>
                            </label>
                          </div>
                        </div>

                        <div class="space-y-2">
                          <div class="text-sm font-medium">{{ $t('sharing.customFolders') }}</div>
                          <div v-if="customFolders.length > 0" class="flex flex-wrap gap-2">
                            <label v-for="folder in customFolders" :key="`edit-custom-${folder.id}`" :class="chipClass(editForm.customFolders.has(folder.id))">
                              <input type="checkbox" class="sr-only" :checked="editForm.customFolders.has(folder.id)" @change="toggleSet(editForm.customFolders, folder.id)" />
                              <span>{{ folder.icon || '[]' }} {{ folder.name }}</span>
                            </label>
                          </div>
                        </div>

                        <div class="space-y-2">
                          <div class="text-sm font-medium">{{ $t('nav.labels') }}</div>
                          <div v-if="labels.length > 0" class="flex flex-wrap gap-2">
                            <label v-for="label in labels" :key="`edit-tag-${label.id}`" :class="chipClass(editForm.tags.has(label.id))">
                              <input type="checkbox" class="sr-only" :checked="editForm.tags.has(label.id)" @change="toggleSet(editForm.tags, label.id)" />
                              <span class="w-2.5 h-2.5 rounded-full" :style="{ backgroundColor: label.color || '#888' }"></span>
                              <span>{{ label.name }}</span>
                            </label>
                          </div>
                        </div>
                      </div>

                      <p v-if="editForm.scopeType === 'selective' && !editHasScope" class="text-sm text-destructive">
                        {{ $t('sharing.scopeCustomHint') }}
                      </p>

                      <div class="flex justify-end gap-3">
                        <button @click="cancelEditScope" class="px-4 py-2 border border-border rounded-md hover:bg-accent">{{ $t('common.cancel') }}</button>
                        <button @click="saveScope(item)" :disabled="editForm.scopeType === 'selective' && !editHasScope" class="px-4 py-2 bg-primary text-primary-foreground rounded-md hover:opacity-90 disabled:opacity-50">
                          {{ $t('sharing.saveScope') }}
                        </button>
                      </div>
                    </div>
                  </div>
                </div>
              </div>
            </div>
          </section>

          <section v-if="receivedShares.length > 0" class="bg-card border border-border rounded-lg p-4 md:p-6">
            <h2 class="text-lg font-semibold mb-4">{{ $t('sharing.incoming') }}</h2>
            <div class="space-y-2">
              <div v-for="item in receivedShares" :key="item.id" class="px-4 py-3 border border-border rounded-lg flex items-center justify-between gap-4">
                <div class="min-w-0">
                  <div class="flex items-center gap-2 flex-wrap">
                    <span class="font-medium break-all">{{ item.mailboxAddress }}</span>
                    <span class="text-xs px-2 py-0.5 rounded-full bg-green-100 text-green-700 dark:bg-green-900/30 dark:text-green-400">{{ $t('sharing.active') }}</span>
                  </div>
                  <div class="text-sm text-muted-foreground mt-1">{{ $t('sharing.fromOwner', { name: item.ownerName }) }}</div>
                </div>
                <button @click="rejectShare(item.id)" class="px-3 py-1.5 text-sm border border-border rounded-md hover:bg-accent">
                  {{ $t('compose.remove') }}
                </button>
              </div>
            </div>
          </section>

          <section v-if="grantedGroups.length === 0 && receivedShares.length === 0" class="bg-card border border-border rounded-lg p-8 text-center">
            <div class="text-lg font-medium">{{ $t('sharing.empty') }}</div>
            <p class="text-sm text-muted-foreground mt-2">{{ $t('sharing.emptyHint') }}</p>
          </section>
        </template>
      </div>
    </div>
  </div>
</template>

<script setup>
import { translate as $t } from '@/i18n'
import { computed, onMounted, ref } from 'vue'
import UserSearchInput from '@/components/UserSearchInput.vue'
import { folderAPI, labelAPI, mailboxAPI, sharingAPI } from '@/api'
import { useUIStore } from '@/stores/ui'
import { useUserStore } from '@/stores/user'

const ui = useUIStore()
const userStore = useUserStore()

const loading = ref(true)
const submitting = ref(false)
const editingShare = ref(null)

const ownedMailboxes = ref([])
const grantedShares = ref([])
const receivedShares = ref([])
const customFolders = ref([])
const labels = ref([])
const activities = ref({})

const systemFolders = [
  { id: 'inbox', name: $t('nav.inbox') },
  { id: 'sent', name: $t('nav.sent') },
  { id: 'flagged', name: $t('nav.flagged') },
  { id: 'archived', name: $t('nav.archived') },
  { id: 'snoozed', name: $t('nav.snoozed') },
  { id: 'drafts', name: $t('nav.drafts') },
  { id: 'trash', name: $t('rules.folderTrash') },
  { id: 'spam', name: $t('nav.spam') }
]

function createScopeForm() {
  return {
    mailboxId: '',
    grantees: [],
    scopeType: 'all',
    sysFolders: new Set(),
    customFolders: new Set(),
    tags: new Set()
  }
}

const form = ref(createScopeForm())
const editForm = ref(createScopeForm())

const grantedGroups = computed(() => {
  const groups = new Map()
  for (const share of grantedShares.value) {
    if (!groups.has(share.mailboxId)) {
      groups.set(share.mailboxId, {
        mailboxId: share.mailboxId,
        mailboxAddress: share.mailboxAddress,
        items: []
      })
    }
    groups.get(share.mailboxId).items.push(share)
  }
  return Array.from(groups.values())
})

const hasSelectiveScope = computed(() =>
  form.value.sysFolders.size > 0 || form.value.customFolders.size > 0 || form.value.tags.size > 0
)

const editHasScope = computed(() =>
  editForm.value.sysFolders.size > 0 || editForm.value.customFolders.size > 0 || editForm.value.tags.size > 0
)

const isInvitationValid = computed(() => {
  if (!form.value.mailboxId || form.value.grantees.length === 0) return false
  return form.value.scopeType === 'all' || hasSelectiveScope.value
})

function chipClass(active) {
  return [
    'inline-flex items-center gap-1.5 px-2.5 py-1.5 rounded-md border text-sm cursor-pointer transition-colors',
    active ? 'border-primary bg-primary/5 text-primary' : 'border-border hover:border-primary/40'
  ]
}

function toggleSet(target, value) {
  if (target.has(value)) target.delete(value)
  else target.add(value)
}

function resetScope(target) {
  target.scopeType = 'all'
  target.sysFolders = new Set()
  target.customFolders = new Set()
  target.tags = new Set()
}

function normalizeArray(value) {
  return Array.isArray(value) ? value : []
}

function parseMaybeJson(value) {
  if (!value) return null
  if (typeof value === 'string') {
    try {
      return JSON.parse(value)
    } catch {
      return null
    }
  }
  return value
}

function hasScope(item) {
  const folders = parseMaybeJson(item.allowedFolders)
  const tags = parseMaybeJson(item.allowedTags)
  return Boolean(
    normalizeArray(folders?.system).length ||
    normalizeArray(folders?.custom).length ||
    normalizeArray(tags).length
  )
}

function formatAllowed(item) {
  if (!hasScope(item)) return $t('sharing.scopeAllLabel')

  const entries = []
  const folders = parseMaybeJson(item.allowedFolders) || {}
  const tags = normalizeArray(parseMaybeJson(item.allowedTags))

  for (const id of normalizeArray(folders.system)) {
    entries.push(systemFolders.find((folder) => folder.id === id)?.name || id)
  }
  for (const id of normalizeArray(folders.custom)) {
    const match = customFolders.value.find((folder) => String(folder.id) === String(id))
    entries.push(match ? `${match.icon || '[]'} ${match.name}` : $t('sharing.folderN', { id }))
  }
  for (const id of tags) {
    const match = labels.value.find((label) => String(label.id) === String(id))
    entries.push($t('sharing.labelN', { id: match ? match.name : id }))
  }

  return $t('sharing.scopeList', { list: entries.join($t('stats.listSeparator')) })
}

function formatActivity(id) {
  const summary = activities.value[id]?.summary
  if (!summary || !summary.uniqueMails) return $t('sharing.noActivity')
  return $t('sharing.readSummary', { mails: summary.uniqueMails, reads: summary.totalReads })
}

async function loadScopeOptions(mailboxId) {
  if (!mailboxId) {
    labels.value = []
    customFolders.value = []
    return
  }

  const [labelRes, folderRes] = await Promise.allSettled([labelAPI.list(), folderAPI.list(mailboxId)])
  labels.value = labelRes.status === 'fulfilled' && Array.isArray(labelRes.value.data) ? labelRes.value.data : []
  customFolders.value = folderRes.status === 'fulfilled' && Array.isArray(folderRes.value.data) ? folderRes.value.data : []
}

async function onMailboxChange() {
  resetScope(form.value)
  form.value.mailboxId = form.value.mailboxId || ''
  await loadScopeOptions(form.value.mailboxId)
}

async function loadActivities(items) {
  await Promise.all(items.map(async (item) => {
    if (activities.value[item.id]) return
    try {
      const response = await sharingAPI.getActivity(item.id)
      activities.value[item.id] = response.data
    } catch {
      activities.value[item.id] = { summary: { uniqueMails: 0, totalReads: 0, lastActive: null } }
    }
  }))
}

async function loadData() {
  loading.value = true
  try {
    const [mailboxesRes, grantedRes, receivedRes] = await Promise.all([
      mailboxAPI.list(),
      sharingAPI.listGranted(),
      sharingAPI.listReceived()
    ])
    ownedMailboxes.value = Array.isArray(mailboxesRes.data)
      ? mailboxesRes.data.filter((mailbox) => String(mailbox.user_id ?? mailbox.userId ?? '') === String(userStore.user?.id ?? ''))
      : []
    grantedShares.value = Array.isArray(grantedRes.data) ? grantedRes.data : []
    receivedShares.value = Array.isArray(receivedRes.data) ? receivedRes.data : []
    await loadActivities(grantedShares.value)
  } catch (error) {
    ui.toast(error?.response?.data?.error || $t('sharing.loadFailed'), 'error')
  } finally {
    loading.value = false
  }
}

async function sendInvitation() {
  if (!isInvitationValid.value) return
  submitting.value = true
  try {
    const payload = { mailboxId: form.value.mailboxId }
    if (form.value.scopeType === 'selective') {
      payload.allowedFolders = {
        system: Array.from(form.value.sysFolders),
        custom: Array.from(form.value.customFolders)
      }
      payload.allowedTags = Array.from(form.value.tags)
    }

    const failedUsers = []
    for (const user of form.value.grantees) {
      try {
        await sharingAPI.createInvitation({ ...payload, granteeId: user.id })
      } catch {
        failedUsers.push(user.username)
      }
    }

    if (failedUsers.length > 0) {
      ui.toast($t('sharing.failedUsers', { users: failedUsers.join($t('stats.listSeparator')) }), 'error')
    } else {
      ui.success($t('sharing.shared'))
    }

    const mailboxId = form.value.mailboxId
    form.value = createScopeForm()
    form.value.mailboxId = mailboxId
    await onMailboxChange()
    await loadData()
  } finally {
    submitting.value = false
  }
}

function revokeAll(mailboxId, mailboxAddress) {
  ui.showConfirm(
    $t('sharing.revokeAll'),
    $t('sharing.revokeAllConfirm', { address: mailboxAddress }),
    async () => {
      try {
        await sharingAPI.revokeAll(mailboxId)
        ui.success($t('sharing.allRevoked'))
        await loadData()
      } catch (error) {
        ui.error(error?.response?.data?.error || $t('sharing.revokeFailed'))
      }
    },
    { confirmText: $t('sharing.confirmRevoke') }
  )
}

async function revokeShare(id) {
  try {
    await sharingAPI.revoke(id)
    ui.success($t('sharing.revoked'))
    await loadData()
  } catch (error) {
    ui.error(error?.response?.data?.error || $t('sharing.revokeFailed'))
  }
}

async function rejectShare(id) {
  try {
    await sharingAPI.reject(id)
    ui.success($t('sharing.removed'))
    await loadData()
  } catch (error) {
    ui.error(error?.response?.data?.error || $t('sharing.removeFailed'))
  }
}

async function startEditScope(item) {
  editingShare.value = item.id
  await loadScopeOptions(item.mailboxId)

  if (!hasScope(item)) {
    resetScope(editForm.value)
    return
  }

  const folders = parseMaybeJson(item.allowedFolders) || {}
  const tags = normalizeArray(parseMaybeJson(item.allowedTags))
  editForm.value.scopeType = 'selective'
  editForm.value.sysFolders = new Set(normalizeArray(folders.system))
  editForm.value.customFolders = new Set(normalizeArray(folders.custom))
  editForm.value.tags = new Set(tags)
}

function cancelEditScope() {
  editingShare.value = null
  resetScope(editForm.value)
}

async function saveScope(item) {
  try {
    const payload = {}
    if (editForm.value.scopeType === 'selective') {
      payload.allowedFolders = {
        system: Array.from(editForm.value.sysFolders),
        custom: Array.from(editForm.value.customFolders)
      }
      payload.allowedTags = Array.from(editForm.value.tags)
    }
    await sharingAPI.updateScope(item.id, payload)
    ui.success($t('sharing.scopeUpdated'))
    cancelEditScope()
    await loadData()
  } catch (error) {
    ui.error(error?.response?.data?.error || $t('sharing.scopeUpdateFailed'))
  }
}

onMounted(() => {
  loadData()
})
</script>
