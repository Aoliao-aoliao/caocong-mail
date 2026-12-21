<template>
  <div class="flex-1 flex h-full min-h-0 min-w-0 flex-col overflow-hidden">
    <div class="min-w-0 border-b border-border">
      <div class="px-4 md:px-6 pt-4 pb-0">
        <h1 class="text-xl font-semibold mb-3">{{ $t('nav.account') }}</h1>
        <div class="-mx-1 -mb-px flex gap-1 overflow-x-auto px-1">
          <button
            v-for="tab in tabs"
            :key="tab.key"
            class="px-4 py-2 text-sm font-medium border-b-2 transition-colors whitespace-nowrap"
            :class="
              activeTab === tab.key
                ? 'border-primary text-primary'
                : 'border-transparent text-muted-foreground hover:text-foreground hover:border-border'
            "
            @click="activeTab = tab.key"
          >
            {{ tab.label }}
          </button>
        </div>
      </div>
    </div>

    <div class="min-h-0 min-w-0 flex-1 overflow-y-auto p-4 md:p-6">
      <div class="mx-auto max-w-4xl min-w-0 space-y-6">
        <template v-if="activeTab === 'account'">
          <section class="bg-card border border-border rounded-lg p-4 md:p-6">
            <h2 class="text-lg font-semibold mb-4">{{ $t('settings.accountInfo') }}</h2>
            <div class="space-y-4">
              <div class="flex items-center justify-between gap-4">
                <span class="text-muted-foreground">{{ $t('common.username') }}</span>
                <span class="font-medium text-right break-all">{{
                  displayUsername
                }}</span>
              </div>
              <div class="flex items-center justify-between gap-4">
                <span class="text-muted-foreground">{{ canUsePasswordRecovery ? $t('settings.recoveryEmail') : $t('common.email') }}</span>
                <span class="font-medium text-right break-all">{{
                  displayEmail
                }}</span>
              </div>
              <div class="flex items-center justify-between gap-4">
                <span class="text-muted-foreground">{{ $t('settings.accountIdentity') }}</span>
                <span class="font-medium text-right">{{ accountIdentityLabel }}</span>
              </div>
              <div
                v-if="nodeLocBindingAccount"
                class="flex items-center justify-between gap-4"
              >
                <span class="text-muted-foreground">{{ $t('settings.nodeLocAccount') }}</span>
                <span class="font-medium text-right break-all">{{
                  nodeLocBindingAccount
                }}</span>
              </div>
              <div
                v-if="nodeLocExternalID"
                class="flex items-center justify-between gap-4"
              >
                <span class="text-muted-foreground">{{ $t('settings.nodeLocId') }}</span>
                <span class="font-medium text-right break-all">{{
                  nodeLocExternalID
                }}</span>
              </div>
              <div
                v-if="hasNodeLocIdentity"
                class="flex items-center justify-between gap-4"
              >
                <span class="text-muted-foreground">{{ $t('settings.nodeLocLevel') }}</span>
                <span class="font-medium text-right">{{ nodeLocLevelLabel }}</span>
              </div>
              <div class="flex items-center justify-between gap-4">
                <span class="text-muted-foreground">{{ $t('settings.systemQuotaLevel') }}</span>
                <span class="font-medium text-right">{{
                  formatSystemQuotaLevel(normalizedLevel)
                }}</span>
              </div>
              <div class="flex items-center justify-between gap-4">
                <span class="text-muted-foreground">{{ $t('settings.timezone') }}</span>
                <select
                  v-model="timezone"
                  class="px-2 py-1 text-sm border border-input rounded-md bg-background focus:outline-none focus:ring-1 focus:ring-ring"
                  @change="saveTimezone"
                >
                  <option
                    v-for="item in timezoneOptions"
                    :key="item.value"
                    :value="item.value"
                  >
                    {{ item.label }}
                  </option>
                </select>
              </div>
            </div>
          </section>

          <section v-if="normalizedProvider === 'local'" class="bg-card border border-border rounded-lg p-4 md:p-6">
            <div class="mb-4">
              <h2 class="text-lg font-semibold">{{ $t('settings.nodeLocBindingTitle') }}</h2>
              <p class="mt-1 text-sm text-muted-foreground">{{ $t('settings.nodeLocBindingHint') }}</p>
            </div>

            <div v-if="nodeLocBinding" class="rounded-lg border border-border bg-accent/20 p-4">
              <div class="grid gap-3 sm:grid-cols-[150px_1fr]">
                <span class="text-sm text-muted-foreground">{{ $t('settings.bindingStatus') }}</span>
                <span class="text-sm font-medium" :class="nodeLocBinding.needs_reauth ? 'text-amber-600 dark:text-amber-400' : 'text-green-600 dark:text-green-400'">{{ nodeLocSyncStatusLabel }}</span>
                <span class="text-sm text-muted-foreground">{{ $t('settings.nodeLocAccount') }}</span>
                <span class="text-sm font-medium break-all">{{ nodeLocBindingAccount || '-' }}</span>
                <span class="text-sm text-muted-foreground">{{ $t('settings.nodeLocLevel') }}</span>
                <span class="text-sm font-medium">{{ nodeLocLevelLabel }}</span>
                <span class="text-sm text-muted-foreground">{{ $t('settings.systemQuotaLevel') }}</span>
                <span class="text-sm font-medium">{{ formatSystemQuotaLevel(normalizedLevel) }}</span>
                <span class="text-sm text-muted-foreground">{{ $t('settings.nodeLocLastSynced') }}</span>
                <span class="text-sm font-medium">{{ nodeLocLastSyncedLabel }}</span>
              </div>
              <p class="mt-4 text-xs text-muted-foreground">{{ $t('settings.nodeLocSyncHint') }}</p>
            </div>

            <div class="mt-4 space-y-4 rounded-lg border border-dashed border-border p-4">
              <p v-if="!nodeLocBinding" class="text-sm text-muted-foreground">{{ $t('settings.nodeLocNotBoundHint') }}</p>
              <p v-else class="text-sm text-muted-foreground">{{ $t('settings.nodeLocReauthorizeHint') }}</p>
              <div class="grid gap-4 sm:grid-cols-2">
                <div>
                  <label class="block text-sm font-medium mb-1.5">{{ $t('settings.currentPassword') }}</label>
                  <input
                    v-model="nodeLocBindForm.currentPassword"
                    type="password"
                    class="input w-full"
                    :placeholder="$t('settings.currentPasswordPlaceholder')"
                    autocomplete="current-password"
                  />
                </div>
                <div v-if="user.totp_enabled">
                  <label class="block text-sm font-medium mb-1.5">{{ $t('settings.orTotpCode') }}</label>
                  <input
                    v-model.trim="nodeLocBindForm.totpCode"
                    type="text"
                    inputmode="numeric"
                    maxlength="6"
                    class="input w-full sm:max-w-40 text-center tracking-widest font-mono"
                    placeholder="000000"
                    autocomplete="one-time-code"
                  />
                </div>
              </div>
              <p class="text-xs text-muted-foreground">{{ $t('settings.nodeLocBindReauthHint') }}</p>
              <TurnstileWidget
                v-if="branding.turnstileEnabled"
                ref="nodeLocTurnstile"
                v-model="nodeLocTurnstileToken"
                :site-key="branding.turnstileSiteKey"
              />
              <p v-if="nodeLocBindError" class="text-sm text-destructive">{{ nodeLocBindError }}</p>
              <button class="btn btn-primary btn-sm" :disabled="nodeLocBindBusy || !canStartNodeLocBind" @click="startNodeLocBind">
                {{ nodeLocBindBusy ? $t('settings.redirecting') : (nodeLocBinding ? $t('settings.reauthorizeNodeLoc') : $t('settings.bindNodeLoc')) }}
              </button>
            </div>
          </section>

          <section v-if="walletCost > 0 || walletTransferCost > 0 || walletBalance > 0" class="bg-card border border-border rounded-lg p-4 md:p-6">
            <h2 class="text-lg font-semibold mb-4">{{ $t('settings.energyBalance') }}</h2>
            <div class="flex flex-wrap items-center gap-4">
              <div>
                <div class="text-3xl font-semibold">{{ walletBalance }} <span class="text-sm font-normal text-muted-foreground">{{ $t('settings.energyUnit') }}</span></div>
                <div class="text-xs text-muted-foreground mt-1">
                  {{ $t('settings.sendCost', { cost: walletCost > 0 ? $t('settings.perRecipient', { n: walletCost }) : $t('settings.freeNow') }) }}
                </div>
                <div class="text-xs text-muted-foreground mt-1">
                  {{ $t('settings.transferCost', { cost: walletTransferCost > 0 ? $t('settings.perTransfer', { n: walletTransferCost }) : $t('settings.freeNow') }) }}
                </div>
              </div>
            </div>

            <div class="mt-4 grid gap-4 sm:grid-cols-2">
              <div class="border border-border rounded-md p-3">
                <div class="text-sm font-medium">{{ $t('settings.transferIn') }}</div>
                <p class="text-xs text-muted-foreground mt-1">{{ $t('settings.transferInHint') }}</p>
                <div class="mt-2 flex items-end gap-2">
                  <div>
                    <label class="text-xs text-muted-foreground">{{ $t('settings.amount') }}</label>
                    <input v-model.number="topupAmount" type="number" min="1" :placeholder="$t('settings.amountPlaceholder')"
                      class="mt-1 w-28 px-3 py-2 border border-input rounded-md bg-background text-sm" />
                  </div>
                  <button @click="doTopup" :disabled="!topupAmount || topupAmount <= 0 || topupBusy"
                    class="px-4 py-2 bg-primary text-primary-foreground rounded-md text-sm disabled:opacity-50">
                    {{ topupBusy ? $t('settings.processing') : $t('settings.transferIn') }}
                  </button>
                </div>
              </div>

              <div v-if="cnyProviders.length" class="border border-border rounded-md p-3">
                <div class="text-sm font-medium">{{ $t('settings.topUp') }}</div>
                <p class="text-xs text-muted-foreground mt-1">{{ $t('settings.topUpHint') }}</p>
                <div class="mt-2 flex flex-wrap items-end gap-2">
                  <div>
                    <label class="text-xs text-muted-foreground">{{ $t('settings.amount') }}</label>
                    <input v-model.number="topupCNYAmount" type="number" min="1" :placeholder="$t('settings.amountPlaceholder')"
                      class="mt-1 w-28 px-3 py-2 border border-input rounded-md bg-background text-sm" />
                  </div>
                  <div>
                    <label class="text-xs text-muted-foreground">{{ $t('checkout.paymentMethod') }}</label>
                    <select v-model="topupCNYProvider" class="mt-1 px-2 py-2 border border-input rounded-md bg-background text-sm">
                      <option v-for="p in cnyProviders" :key="p.name" :value="p.name">{{ p.label }}</option>
                    </select>
                  </div>
                  <button @click="doTopupCNY" :disabled="!topupCNYAmount || topupCNYAmount <= 0 || topupCNYBusy"
                    class="px-4 py-2 bg-primary text-primary-foreground rounded-md text-sm disabled:opacity-50">
                    {{ topupCNYBusy ? $t('settings.processing') : $t('settings.topUp') }}
                  </button>
                </div>
                <p v-if="topupCNYAmount > 0" class="text-xs text-muted-foreground mt-1">{{ $t('settings.amountDue', { amount: (topupCNYAmount / 100).toFixed(2) }) }}</p>
              </div>
            </div>

            <div class="mt-4 border-t border-border pt-3">
              <button @click="toggleLedger" class="text-sm text-primary hover:underline">{{ showLedger ? $t('settings.hideLedger') : $t('settings.showLedger') }}</button>
              <div v-if="showLedger" class="mt-3">
                <table class="w-full text-sm">
                  <thead class="text-muted-foreground"><tr class="text-left"><th class="py-1">{{ $t('settings.time') }}</th><th class="py-1">{{ $t('ticket.type') }}</th><th class="py-1">{{ $t('rules.description') }}</th><th class="py-1 text-right">{{ $t('settings.change') }}</th><th class="py-1 text-right">{{ $t('settings.balance') }}</th></tr></thead>
                  <tbody>
                    <tr v-for="(l, i) in ledger" :key="i" class="border-t border-border/50">
                      <td class="py-1.5 text-xs text-muted-foreground whitespace-nowrap">{{ fmtTime(l.created_at) }}</td>
                      <td class="py-1.5">{{ ledgerType(l.type) }}</td>
                      <td class="py-1.5 text-xs text-muted-foreground">{{ l.note }}</td>
                      <td :class="['py-1.5 text-right font-medium', l.delta >= 0 ? 'text-green-600 dark:text-green-400' : 'text-destructive']">{{ l.delta >= 0 ? '+' : '' }}{{ l.delta }}</td>
                      <td class="py-1.5 text-right text-muted-foreground">{{ l.balance_after }}</td>
                    </tr>
                    <tr v-if="ledger.length === 0"><td colspan="5" class="py-4 text-center text-muted-foreground">{{ $t('settings.noRecordsYet') }}</td></tr>
                  </tbody>
                </table>
                <div v-if="ledgerTotal > ledgerPerPage" class="flex items-center justify-end gap-2 mt-2 text-sm">
                  <button @click="ledgerPage--; loadLedger()" :disabled="ledgerPage <= 1" class="px-2 py-1 border border-border rounded disabled:opacity-40">{{ $t('common.prevPage') }}</button>
                  <span class="text-muted-foreground">{{ ledgerPage }} / {{ Math.ceil(ledgerTotal / ledgerPerPage) }}</span>
                  <button @click="ledgerPage++; loadLedger()" :disabled="ledgerPage >= Math.ceil(ledgerTotal / ledgerPerPage)" class="px-2 py-1 border border-border rounded disabled:opacity-40">{{ $t('common.nextPage') }}</button>
                </div>
              </div>
            </div>
          </section>

          <section class="bg-card border border-border rounded-lg p-4 md:p-6">
            <div class="mb-4 flex items-center justify-between gap-3">
              <div class="flex items-center gap-2">
                <h2 class="text-lg font-semibold">{{ $t('settings.storageCapacity') }}</h2>
                <div class="relative inline-flex group">
                  <span
                    :title="storageLevelTip"
                    class="inline-flex items-center px-2 py-0.5 rounded-full text-[11px] bg-violet-100 text-violet-700 dark:bg-violet-900/30 dark:text-violet-400 cursor-help underline decoration-dotted underline-offset-2"
                  >
                    {{ $t('settings.tierQuota') }}
                  </span>
                  <div
                    class="absolute left-1/2 top-full z-20 mt-2 w-72 -translate-x-1/2 rounded-md border border-border bg-popover px-3 py-2 text-xs leading-5 text-popover-foreground shadow-lg opacity-0 invisible transition-all pointer-events-none whitespace-normal group-hover:opacity-100 group-hover:visible"
                  >
                    <div
                      v-for="line in storageLevelTipLines"
                      :key="`storage-${line}`"
                    >
                      {{ line }}
                    </div>
                  </div>
                </div>
              </div>
              <router-link to="/manage/cleanup" class="btn btn-outline btn-sm"
                >{{ $t('nav.cleanup') }}</router-link
              >
            </div>
            <div class="mb-1 text-sm text-muted-foreground">
              {{ $t('settings.byLevelQuotaPrefix') }}
              <span class="font-medium text-foreground">{{
                formatSystemQuotaLevel(normalizedLevel)
              }}</span>
              {{ $t('settings.byLevelQuotaSuffix') }}
            </div>
            <div class="mb-3 text-xs text-muted-foreground">
              {{ $t('settings.storageQuotaNow', { mb: Number(quota.storage_mb || 0).toFixed(1) }) }}
              <span class="mx-1">·</span>
              {{ $t('settings.usedSpace', { size: formatBytes(quota.used_bytes) }) }}
            </div>
            <div class="flex items-center justify-between text-sm mb-2">
              <span class="text-muted-foreground"
                >{{ formatBytes(quota.used_bytes) }} /
                {{ Number(quota.storage_mb || 0).toFixed(1) }} MB</span
              >
              <span class="text-muted-foreground">{{ storagePercent }}%</span>
            </div>
            <div class="h-2 bg-muted rounded-full overflow-hidden">
              <div
                class="h-full rounded-full transition-all duration-500 bg-primary"
                :style="{ width: `${storagePercent}%` }"
              />
            </div>
          </section>

          <section class="bg-card border border-border rounded-lg p-4 md:p-6">
            <div class="flex items-center justify-between gap-3 mb-4">
              <h2 class="text-lg font-semibold">{{ $t('settings.accountQuota') }}</h2>
              <span class="text-xs text-muted-foreground"
                >{{ $t('settings.quotaLiveHint') }}</span
              >
            </div>
            <div class="grid gap-3 md:grid-cols-2">
              <div class="rounded-lg border border-border bg-accent/20 p-4">
                <div class="flex items-center gap-2 mb-2">
                  <div class="font-medium">{{ $t('settings.mailboxCreation') }}</div>
                  <div class="relative inline-flex group">
                    <span
                      :title="mailboxLevelTip"
                      class="inline-flex items-center px-2 py-0.5 rounded-full text-[11px] bg-violet-100 text-violet-700 dark:bg-violet-900/30 dark:text-violet-400 cursor-help underline decoration-dotted underline-offset-2"
                    >
                      {{ $t('settings.tierQuota') }}
                    </span>
                    <div
                      class="absolute left-1/2 top-full z-20 mt-2 w-72 -translate-x-1/2 rounded-md border border-border bg-popover px-3 py-2 text-xs leading-5 text-popover-foreground shadow-lg opacity-0 invisible transition-all pointer-events-none whitespace-normal group-hover:opacity-100 group-hover:visible"
                    >
                      <div
                        v-for="line in mailboxLevelTipLines"
                        :key="`mailbox-${line}`"
                      >
                        {{ line }}
                      </div>
                    </div>
                  </div>
                </div>
                <div class="mb-1 text-xs text-muted-foreground">
                  {{ $t('settings.byLevelQuota', { level: formatSystemQuotaLevel(normalizedLevel) }) }}
                </div>
                <div class="text-sm text-muted-foreground space-y-1">
                  <div>{{ $t('settings.mailboxesOwned', { n: quota.mailbox_count }) }}</div>
                  <div>
                    {{ $t('settings.mailboxesCreated', { used: quota.mailbox_count, limit: quota.mailbox_limit }) }}
                  </div>
                  <div>
                    {{ $t('settings.mailboxesLeft', { n: Math.max(quota.mailbox_limit - quota.mailbox_count, 0) }) }}
                  </div>
                </div>
                <div
                  v-if="quota.mailbox_cooldown_threshold > 0"
                  class="mt-3 text-sm text-amber-600 dark:text-amber-400"
                >
                  {{ $t('settings.mailboxCooldown', { n: quota.mailbox_cooldown_threshold }) }}
                </div>
              </div>

              <div class="rounded-lg border border-border bg-accent/20 p-4">
                <div class="font-medium mb-2">{{ $t('settings.sendRate') }}</div>
                <div class="text-sm text-muted-foreground space-y-1">
                  <div>{{ $t('settings.sendPerDay', { n: quota.send_per_day }) }}</div>
                  <div>{{ $t('settings.sentToday', { n: quota.sent_today }) }}</div>
                  <div class="text-xs">{{ $t('settings.byLevelTier', { level: formatSystemQuotaLevel(normalizedLevel) }) }}</div>
                </div>
              </div>

              <div class="rounded-lg border border-border bg-accent/20 p-4">
                <div class="font-medium mb-2">{{ $t('settings.appPasswords') }}</div>
                <div class="text-sm text-muted-foreground space-y-1">
                  <div>{{ $t('settings.appPasswordsCreated', { n: quota.app_passwords }) }}</div>
                  <div>{{ $t('settings.appPasswordLimit') }}</div>
                </div>
              </div>

              <div class="rounded-lg border border-border bg-accent/20 p-4 md:col-span-2">
                <div class="font-medium mb-2">{{ $t('settings.protocolRate') }}</div>
                <div class="text-sm text-muted-foreground space-y-1">
                  <div>{{ $t('settings.imapRate', { n: quota.imap_rate_limit || 200 }) }}</div>
                  <div>{{ $t('settings.pop3Rate', { n: quota.pop3_rate_limit || 150 }) }}</div>
                  <div class="text-xs">{{ $t('settings.smtpSubmission', { host: clientHost(mailboxes[0] || {}) }) }}</div>
                </div>
              </div>
            </div>
          </section>

        </template>

        <template v-else-if="activeTab === 'mail'">
          <section class="bg-card border border-border rounded-lg p-4 md:p-6">
            <h2 class="text-lg font-semibold mb-4">{{ $t('settings.labels') }}</h2>
            <div class="flex flex-col sm:flex-row gap-2 mb-4">
              <input
                v-model.trim="labelForm.name"
                type="text"
                :placeholder="$t('nav.labelName')"
                class="flex-1 px-3 py-2 border border-input rounded-md bg-background focus:outline-none focus:ring-2 focus:ring-ring"
              />
              <div class="flex gap-2">
                <input
                  v-model="labelForm.color"
                  type="color"
                  class="w-12 h-10 rounded-md border border-input cursor-pointer"
                />
                <button
                  class="btn btn-primary btn-md whitespace-nowrap"
                  :disabled="!labelForm.name || labelBusy"
                  @click="createLabel"
                >
                  {{ labelBusy ? $t('common.creating') : $t('common.create') }}
                </button>
              </div>
            </div>
            <div class="flex flex-wrap gap-2">
              <div
                v-for="label in labels"
                :key="label.id"
                class="group flex items-center gap-1.5 px-3 py-1.5 border border-border rounded-full text-sm"
              >
                <div
                  class="w-3 h-3 rounded-full flex-shrink-0"
                  :style="{ backgroundColor: label.color || '#6d4aff' }"
                />
                <span>{{ label.name }}</span>
                <button
                  v-if="!isSystemLabel(label.name)"
                  class="text-muted-foreground opacity-60 transition hover:text-destructive hover:opacity-100"
                  @click="removeLabel(label)"
                >
                  ×
                </button>
              </div>
              <div
                v-if="labels.length === 0"
                class="text-sm text-muted-foreground"
              >
                {{ $t('inbox.noTags') }}
              </div>
            </div>
          </section>

          <section class="bg-card border border-border rounded-lg p-4 md:p-6">
            <h2 class="text-lg font-semibold mb-4">{{ $t('settings.whitelist') }}</h2>
            <p class="text-sm text-muted-foreground mb-4">
              {{ $t('settings.whitelistHint') }}
            </p>
            <div class="flex flex-col sm:flex-row gap-2 mb-4">
              <input
                v-model.trim="whitelistForm.pattern"
                type="text"
                :placeholder="$t('settings.whitelistPlaceholder')"
                class="flex-1 px-3 py-2 border border-input rounded-md bg-background focus:outline-none focus:ring-2 focus:ring-ring"
              />
              <button
                class="btn btn-primary btn-md whitespace-nowrap"
                :disabled="!whitelistForm.pattern || whitelistBusy"
                @click="addWhitelist"
              >
                {{ whitelistBusy ? $t('settings.adding') : $t('settings.add') }}
              </button>
            </div>
            <div class="space-y-2">
              <template v-if="whitelistItems.length > 0">
                <div
                  v-for="item in whitelistItems"
                  :key="item.id"
                  class="flex items-center justify-between gap-3 rounded-md border border-border p-3"
                >
                  <span class="text-sm break-all">{{ item.emailPattern }}</span>
                  <button
                    class="btn btn-soft-danger btn-sm"
                    @click="deleteWhitelist(item.id)"
                  >
                    {{ $t('common.delete') }}
                  </button>
                </div>
              </template>
              <div v-else class="text-center text-muted-foreground py-4">
                {{ $t('settings.whitelistEmpty') }}
              </div>
            </div>
          </section>

          <section class="bg-card border border-border rounded-lg p-4 md:p-6">
            <div class="flex items-center justify-between gap-3 mb-4">
              <div>
                <h2 class="text-lg font-semibold">{{ $t('settings.signatures') }}</h2>
                <p class="text-sm text-muted-foreground mt-1">
                  {{ $t('settings.signaturesHint') }}
                </p>
              </div>
              <span class="text-xs text-muted-foreground"
                >{{ $t('settings.signatureCount', { n: signatures.length }) }}</span
              >
            </div>
            <div
              class="rounded-lg border border-border bg-accent/20 p-4 mb-4 space-y-4"
            >
              <div class="grid gap-3 md:grid-cols-2">
                <div>
                  <label class="block text-sm font-medium mb-1.5"
                    >{{ $t('settings.signatureName') }}</label
                  >
                  <input
                    v-model.trim="signatureForm.name"
                    class="input"
                    :placeholder="$t('settings.signatureNamePlaceholder')"
                  />
                </div>
                <div>
                  <label class="block text-sm font-medium mb-1.5"
                    >{{ $t('settings.boundMailbox') }}</label
                  >
                  <select
                    v-model="signatureForm.mailbox_id"
                    class="select w-full"
                  >
                    <option value="">{{ $t('settings.globalSignature') }}</option>
                    <option
                      v-for="mailbox in mailboxes"
                      :key="mailbox.id"
                      :value="mailbox.id"
                    >
                      {{ mailbox.address }}
                    </option>
                  </select>
                </div>
              </div>
              <div>
                <label class="block text-sm font-medium mb-1.5">{{ $t('settings.signatureBody') }}</label>
                <textarea
                  v-model="signatureForm.content"
                  rows="4"
                  class="w-full px-3 py-2 border border-input rounded-md bg-background focus:outline-none focus:ring-2 focus:ring-ring resize-y"
                  :placeholder="$t('settings.signatureBodyPlaceholder')"
                />
              </div>
              <label class="inline-flex items-center gap-2 text-sm">
                <input
                  v-model="signatureForm.is_default"
                  type="checkbox"
                  class="w-4 h-4 rounded border-input"
                />
                <span>{{ $t('settings.setAsDefault') }}</span>
              </label>
              <div class="flex gap-2">
                <button
                  class="btn btn-primary btn-md"
                  :disabled="
                    !signatureForm.name ||
                    !signatureForm.content ||
                    signatureBusy
                  "
                  @click="saveSignature"
                >
                  {{
                    signatureBusy
                      ? $t('common.saving')
                      : signatureForm.id
                        ? $t('rules.saveChanges')
                        : $t('settings.createSignature')
                  }}
                </button>
                <button
                  v-if="signatureForm.id"
                  class="btn btn-outline btn-md"
                  @click="resetSignatureForm"
                >
                  {{ $t('settings.cancelEdit') }}
                </button>
              </div>
            </div>
            <div v-if="signatures.length === 0" class="text-sm text-muted-foreground text-center py-6">
              {{ $t('settings.noSignatures') }}
            </div>
            <div v-else class="space-y-3">
              <div
                v-for="sig in signatures"
                :key="sig.id"
                class="rounded-lg border border-border p-4"
              >
                <div
                  class="flex flex-col gap-3 md:flex-row md:items-start md:justify-between"
                >
                  <div class="min-w-0">
                    <div class="flex flex-wrap items-center gap-2">
                      <span class="font-medium">{{ sig.name }}</span>
                      <span
                        class="text-xs px-2 py-0.5 rounded-full bg-accent text-muted-foreground"
                        >{{ signatureMailboxLabel(sig) }}</span
                      >
                      <span
                        v-if="sig.is_default"
                        class="text-xs px-2 py-0.5 rounded-full bg-primary/10 text-primary"
                        >{{ $t('settings.default') }}</span
                      >
                    </div>
                    <div
                      class="mt-2 text-sm text-muted-foreground whitespace-pre-line"
                    >
                      {{ sig.content }}
                    </div>
                  </div>
                  <div class="flex gap-2 md:flex-shrink-0">
                    <button
                      v-if="!sig.is_default"
                      class="btn btn-outline btn-sm"
                      @click="makeSignatureDefault(sig)"
                    >
                      {{ $t('settings.makeDefault') }}
                    </button>
                    <button
                      class="btn btn-outline btn-sm"
                      @click="editSignature(sig)"
                    >
                      {{ $t('common.edit') }}
                    </button>
                    <button
                      class="btn btn-soft-danger btn-sm"
                      @click="deleteSignature(sig.id)"
                    >
                      {{ $t('common.delete') }}
                    </button>
                  </div>
                </div>
              </div>
            </div>
          </section>

          <section class="bg-card border border-border rounded-lg p-4 md:p-6">
            <div class="flex flex-col gap-2 sm:flex-row sm:items-start sm:justify-between mb-4">
              <div>
                <h2 class="text-lg font-semibold">{{ $t('settings.imageHost') }}</h2>
                <p class="text-sm text-muted-foreground mt-1">
                  {{ $t('settings.imageHostHint') }}
                </p>
              </div>
              <span
                :class="[
                  'inline-flex w-fit items-center rounded-full px-2.5 py-1 text-xs',
                  imageHostApiKeyConfigured
                    ? 'bg-emerald-500/10 text-emerald-600 dark:text-emerald-400'
                    : 'bg-muted text-muted-foreground'
                ]"
              >
                {{ imageHostApiKeyConfigured ? $t('settings.ownKeySet') : $t('settings.siteDefault') }}
              </span>
            </div>
            <div class="space-y-4">
              <div class="rounded-md border border-border bg-accent/20 px-3 py-2 text-sm text-muted-foreground">
                {{
                  imageHostApiKeyConfigured
                    ? $t('settings.ownKeySetHint')
                    : $t('settings.noOwnKeyHint')
                }}
              </div>
              <div class="flex flex-col sm:flex-row gap-2">
                <input
                  v-model.trim="imageHostApiKey"
                  type="password"
                  autocomplete="new-password"
                  :placeholder="imageHostApiKeyConfigured ? $t('settings.imageHostKeyConfiguredPlaceholder') : $t('settings.imageHostKeyPlaceholder')"
                  class="flex-1 px-3 py-2 border border-input rounded-md bg-background focus:outline-none focus:ring-2 focus:ring-ring text-sm font-mono"
                />
                <div class="flex gap-2">
                  <button
                    class="btn btn-primary btn-md whitespace-nowrap"
                    :disabled="imageHostBusy"
                    @click="saveImageHostApiKey"
                  >
                    {{ imageHostBusy ? $t('common.saving') : $t('common.save') }}
                  </button>
                  <button
                    v-if="imageHostApiKeyConfigured"
                    class="btn btn-outline btn-md whitespace-nowrap"
                    :disabled="imageHostBusy"
                    @click="clearImageHostApiKey"
                  >
                    {{ $t('settings.clear') }}
                  </button>
                </div>
              </div>
              <p class="text-xs text-muted-foreground">
                {{ $t('settings.imageHostFallbackHint') }}
              </p>
              <p class="text-xs text-muted-foreground">
                <a
                  href="https://image.adbog.com"
                  target="_blank"
                  rel="noopener noreferrer"
                  class="text-primary underline"
                  >{{ $t('settings.goToImageHost') }}</a
                >
              </p>
            </div>
          </section>

          <section class="bg-card border border-border rounded-lg p-4 md:p-6">
            <div
              class="flex flex-col gap-3 md:flex-row md:items-start md:justify-between mb-4"
            >
              <div>
                <h2 class="text-lg font-semibold">{{ $t('mailboxes.autoReply') }}</h2>
                <p class="text-sm text-muted-foreground mt-1">
                  {{ $t('autoReply.intro') }}
                </p>
              </div>
              <label class="inline-flex items-center gap-2 text-sm">
                <input
                  v-model="autoReplyForm.is_enabled"
                  type="checkbox"
                  class="w-4 h-4 rounded border-input"
                />
                <span>{{
                  autoReplyForm.is_enabled ? $t('common.enabled') : $t('common.off')
                }}</span>
              </label>
            </div>
            <div class="space-y-4">
              <div
                class="rounded-lg border border-border bg-accent/20 p-4 space-y-4"
              >
                <div class="flex items-center justify-between gap-4">
                  <div>
                    <div class="text-sm font-medium">{{ $t('autoReply.global') }}</div>
                    <div class="text-xs text-muted-foreground mt-1">
                      {{ $t('autoReply.globalHint') }}
                    </div>
                  </div>
                  <span class="text-xs text-muted-foreground">{{
                    autoReplyForm.reply_scope === "external_only"
                      ? $t('autoReply.scopeExternal')
                      : $t('autoReply.scopeAll')
                  }}</span>
                </div>
                <div>
                  <label class="block text-sm font-medium mb-1.5"
                    >{{ $t('autoReply.scope') }}</label
                  >
                  <select v-model="autoReplyForm.reply_scope" class="input">
                    <option value="all">{{ $t('autoReply.scopeAll') }}</option>
                    <option value="external_only">{{ $t('autoReply.scopeExternal') }}</option>
                  </select>
                </div>
                <div>
                  <label class="block text-sm font-medium mb-1.5"
                    >{{ $t('mailboxes.autoReplySubject') }}</label
                  >
                  <input
                    v-model="autoReplyForm.subject"
                    class="input"
                    :placeholder="$t('autoReply.subjectPlaceholder')"
                  />
                </div>
                <div class="grid gap-3 md:grid-cols-2">
                  <div>
                    <label class="block text-sm font-medium mb-1.5"
                      >{{ $t('autoReply.startTime') }}</label
                    >
                    <input
                      v-model="autoReplyForm.start_at"
                      type="datetime-local"
                      class="input"
                    />
                  </div>
                  <div>
                    <label class="block text-sm font-medium mb-1.5"
                      >{{ $t('autoReply.endTime') }}</label
                    >
                    <input
                      v-model="autoReplyForm.end_at"
                      type="datetime-local"
                      class="input"
                    />
                  </div>
                </div>
                <div>
                  <label class="block text-sm font-medium mb-1.5"
                    >{{ $t('mailboxes.autoReplyBody') }}</label
                  >
                  <textarea
                    v-model="autoReplyForm.content"
                    rows="6"
                    class="w-full px-3 py-2 border border-input rounded-md bg-background focus:outline-none focus:ring-2 focus:ring-ring resize-y"
                    :placeholder="$t('autoReply.bodyPlaceholder')"
                  />
                </div>
                <label class="inline-flex items-center gap-2 text-sm">
                  <input
                    v-model="autoReplyForm.reply_once"
                    type="checkbox"
                    class="w-4 h-4 rounded border-input"
                  />
                  <span>{{ $t('settings.autoReplyOnce') }}</span>
                </label>
                <div class="text-xs text-muted-foreground space-y-1">
                  <div>{{ $t('autoReply.fromHint') }}</div>
                  <div>
                    {{ $t('autoReply.skipHint') }}
                  </div>
                </div>
                <div class="flex gap-2">
                  <button
                    class="btn btn-primary btn-md"
                    :disabled="autoReplyBusy"
                    @click="saveGlobalAutoReply"
                  >
                    {{ autoReplyBusy ? $t('common.saving') : $t('autoReply.saveGlobal') }}
                  </button>
                </div>
              </div>

              <div class="rounded-lg border border-border p-4 space-y-4">
                <div
                  class="flex flex-col gap-2 md:flex-row md:items-start md:justify-between"
                >
                  <div>
                    <div class="text-sm font-medium">{{ $t('autoReply.perMailbox') }}</div>
                    <div class="text-xs text-muted-foreground mt-1">
                      {{ $t('autoReply.perMailboxHint') }}
                    </div>
                  </div>
                </div>
                <div class="grid gap-3 md:grid-cols-2">
                  <div>
                    <label class="block text-sm font-medium mb-1.5"
                      >{{ $t('sharing.selectMailbox') }}</label
                    >
                    <select v-model="selectedAutoReplyMailboxId" class="input">
                      <option value="">{{ $t('sharing.pickMailbox') }}</option>
                      <option
                        v-for="mailbox in mailboxes"
                        :key="mailbox.id"
                        :value="mailbox.id"
                      >
                        {{ mailbox.address }}
                      </option>
                    </select>
                  </div>
                  <div class="rounded-lg border border-border bg-muted/20 p-3">
                    <div class="text-xs font-medium text-muted-foreground mb-2">
                      {{ $t('settings.existingOverrides') }}
                    </div>
                    <div class="text-xs text-muted-foreground">
                      {{ $t('settings.overrideHint') }}
                    </div>
                  </div>
                </div>
                <div v-if="selectedAutoReplyMailboxId" class="space-y-3">
                  <label class="inline-flex items-center gap-2 text-sm">
                    <input
                      v-model="mailboxAutoReplyForm.is_enabled"
                      type="checkbox"
                      class="w-4 h-4 rounded border-input"
                    />
                    <span>{{
                      mailboxAutoReplyForm.is_enabled
                        ? $t('settings.mailboxAutoReplyOn')
                        : $t('settings.mailboxAutoReplyOff')
                    }}</span>
                  </label>
                  <div>
                    <label class="block text-sm font-medium mb-1.5"
                      >{{ $t('autoReply.scope') }}</label
                    >
                    <select
                      v-model="mailboxAutoReplyForm.reply_scope"
                      class="input"
                    >
                      <option value="all">{{ $t('autoReply.scopeAll') }}</option>
                      <option value="external_only">{{ $t('autoReply.scopeExternal') }}</option>
                    </select>
                  </div>
                  <div>
                    <label class="block text-sm font-medium mb-1.5"
                      >{{ $t('mailboxes.autoReplySubject') }}</label
                    >
                    <input
                      v-model="mailboxAutoReplyForm.subject"
                      class="input"
                      :placeholder="$t('autoReply.subjectPlaceholder')"
                    />
                  </div>
                  <div class="grid gap-3 md:grid-cols-2">
                    <div>
                      <label class="block text-sm font-medium mb-1.5"
                        >{{ $t('autoReply.startTime') }}</label
                      >
                      <input
                        v-model="mailboxAutoReplyForm.start_at"
                        type="datetime-local"
                        class="input"
                      />
                    </div>
                    <div>
                      <label class="block text-sm font-medium mb-1.5"
                        >{{ $t('autoReply.endTime') }}</label
                      >
                      <input
                        v-model="mailboxAutoReplyForm.end_at"
                        type="datetime-local"
                        class="input"
                      />
                    </div>
                  </div>
                  <div>
                    <label class="block text-sm font-medium mb-1.5"
                      >{{ $t('mailboxes.autoReplyBody') }}</label
                    >
                    <textarea
                      v-model="mailboxAutoReplyForm.content"
                      rows="5"
                      class="w-full px-3 py-2 border border-input rounded-md bg-background focus:outline-none focus:ring-2 focus:ring-ring resize-y"
                      :placeholder="$t('settings.mailboxAutoReplyPlaceholder')"
                    />
                  </div>
                  <label class="inline-flex items-center gap-2 text-sm">
                    <input
                      v-model="mailboxAutoReplyForm.reply_once"
                      type="checkbox"
                      class="w-4 h-4 rounded border-input"
                    />
                    <span>{{ $t('settings.autoReplyOnce') }}</span>
                  </label>
                  <div class="flex flex-col gap-2 sm:flex-row">
                    <button
                      class="btn btn-primary btn-md"
                      :disabled="mailboxAutoReplyBusy"
                      @click="saveMailboxAutoReply"
                    >
                      {{
                        mailboxAutoReplyBusy ? $t('common.saving') : $t('settings.saveMailboxAutoReply')
                      }}
                    </button>
                    <button
                      class="btn btn-outline btn-md"
                      :disabled="mailboxAutoReplyBusy"
                      @click="resetMailboxAutoReply"
                    >
                      {{ $t('settings.clearOverride') }}
                    </button>
                  </div>
                </div>
              </div>
            </div>
          </section>
        </template>

        <template v-else-if="activeTab === 'notify'">
          <section class="bg-card border border-border rounded-lg p-4 md:p-6">
            <h2 class="text-lg font-semibold mb-4">{{ $t('settings.clients') }}</h2>
            <p class="text-sm text-muted-foreground mb-4">
              {{ $t('settings.clientsIntro') }}
            </p>

            <div
              v-if="revealedPassword"
              class="mb-4 rounded-lg border border-emerald-500/30 bg-emerald-500/10 p-4"
            >
              <div class="text-sm font-medium mb-2">{{ $t('settings.newAppPassword') }}</div>
              <div class="text-sm text-muted-foreground mb-2">
                {{ $t('settings.appPasswordOnce') }}
              </div>
              <div class="flex flex-col gap-2 sm:flex-row sm:items-center">
                <code
                  class="flex-1 rounded border border-border bg-background px-3 py-2 text-xs font-mono break-all"
                  >{{ revealedPassword.password }}</code
                >
                <button
                  class="btn btn-outline btn-sm"
                  @click="copyText(revealedPassword.password)"
                >
                  {{ $t('common.copy') }}
                </button>
              </div>
            </div>

            <div class="space-y-4">
              <div
                v-for="mailbox in mailboxes"
                :key="mailbox.id"
                class="border border-border rounded-md p-4"
              >
                <div class="flex items-center justify-between mb-2">
                  <span class="font-medium break-all">{{
                    mailbox.address
                  }}</span>
                  <label class="inline-flex items-center gap-2 text-sm">
                    <input
                      :checked="mailbox.protocolEnabled !== false"
                      type="checkbox"
                      class="w-4 h-4 rounded border-input"
                      @change="toggleMailboxProtocol(mailbox, $event)"
                    />
                    <span>{{
                      mailbox.protocolEnabled === false ? $t('common.off') : $t('common.enabled')
                    }}</span>
                  </label>
                </div>

                <div class="mt-2 flex flex-wrap gap-2">
                  <span
                    class="inline-flex items-center gap-1 px-2 py-0.5 rounded-full text-xs bg-green-100 text-green-700 dark:bg-green-900/30 dark:text-green-400"
                    :class="
                      mailbox.protocolEnabled === false
                        ? 'opacity-40'
                        : ''
                    "
                  >
                    <span class="w-1.5 h-1.5 rounded-full bg-green-500"></span
                    >IMAP
                  </span>
                  <span
                    class="inline-flex items-center gap-1 px-2 py-0.5 rounded-full text-xs bg-green-100 text-green-700 dark:bg-green-900/30 dark:text-green-400"
                    :class="
                      mailbox.protocolEnabled === false
                        ? 'opacity-40'
                        : ''
                    "
                  >
                    <span class="w-1.5 h-1.5 rounded-full bg-green-500"></span
                    >POP3
                  </span>
                  <span
                    class="inline-flex items-center gap-1 px-2 py-0.5 rounded-full text-xs bg-green-100 text-green-700 dark:bg-green-900/30 dark:text-green-400"
                    :class="
                      mailbox.protocolEnabled === false
                        ? 'opacity-40'
                        : ''
                    "
                  >
                    <span class="w-1.5 h-1.5 rounded-full bg-green-500"></span
                    >SMTP
                  </span>
                </div>
                <div class="mt-3 text-xs text-muted-foreground">
                  {{
                    mailbox.protocolEnabled === false
                      ? $t('settings.protocolOffHint')
                      : $t('settings.protocolOnHint')
                  }}
                </div>

                <div class="mt-6">
                  <div class="flex items-center justify-between mb-3">
                    <h3 class="font-medium">{{ $t('settings.appPasswords') }}</h3>
                    <button
                      class="btn btn-primary btn-sm"
                      :disabled="Boolean(appPasswordBusyByMailbox[mailbox.id])"
                      @click="createMailboxAppPassword(mailbox)"
                    >
                      {{
                        appPasswordBusyByMailbox[mailbox.id]
                          ? $t('settings.generating')
                          : $t('settings.generatePassword')
                      }}
                    </button>
                  </div>
                  <div
                    v-if="
                      (appPasswordsByMailbox[mailbox.id] || []).length === 0
                    "
                    class="text-sm text-muted-foreground text-center py-4"
                  >
                    {{ $t('settings.noAppPasswords') }}
                  </div>
                  <div v-else class="space-y-2">
                    <div
                      v-for="item in appPasswordsByMailbox[mailbox.id]"
                      :key="item.id"
                      class="flex items-center justify-between gap-3 rounded-md border border-border p-3"
                    >
                      <div class="min-w-0">
                        <div class="text-sm font-medium break-all">
                          {{ item.name || $t('settings.unnamedAppPassword') }}
                        </div>
                        <div class="text-xs text-muted-foreground mt-1">
                          {{ $t('settings.createdAt', { date: formatDate(item.created_at || item.createdAt) }) }}
                          <span v-if="item.last_used_at || item.lastUsedAt">
                            · {{ $t('settings.lastUsedAt', { date: formatDate(item.last_used_at || item.lastUsedAt) }) }}</span
                          >
                        </div>
                      </div>
                      <button
                        class="btn btn-soft-danger btn-sm"
                        @click="deleteMailboxAppPassword(mailbox.id, item.id)"
                      >
                        {{ $t('common.delete') }}
                      </button>
                    </div>
                  </div>
                </div>

                <div class="mt-6 p-4 bg-accent rounded-lg">
                  <h3 class="font-medium mb-3">{{ $t('settings.clientConfig') }}</h3>
                  <div class="space-y-2">
                    <div
                      class="flex flex-col sm:flex-row sm:items-center justify-between text-sm gap-1"
                    >
                      <span class="text-muted-foreground">{{ $t('settings.imapServer') }}</span>
                      <div class="flex items-center gap-2">
                        <code
                          class="px-2 py-0.5 bg-background rounded border border-border text-xs font-mono"
                          >{{ clientHost(mailbox) }}:993</code
                        >
                        <span class="text-xs text-green-600 dark:text-green-400"
                          >SSL</span
                        >
                        <button
                          class="p-1 hover:bg-background rounded transition-colors"
                          @click="copyText(`${clientHost(mailbox)}:993`)"
                        >
                          {{ $t('common.copy') }}
                        </button>
                      </div>
                    </div>
                    <div
                      class="flex flex-col sm:flex-row sm:items-center justify-between text-sm gap-1"
                    >
                      <span class="text-muted-foreground">{{ $t('settings.pop3Server') }}</span>
                      <div class="flex items-center gap-2">
                        <code
                          class="px-2 py-0.5 bg-background rounded border border-border text-xs font-mono"
                          >{{ clientHost(mailbox) }}:995</code
                        >
                        <span class="text-xs text-green-600 dark:text-green-400"
                          >SSL</span
                        >
                        <button
                          class="p-1 hover:bg-background rounded transition-colors"
                          @click="copyText(`${clientHost(mailbox)}:995`)"
                        >
                          {{ $t('common.copy') }}
                        </button>
                      </div>
                    </div>
                    <div
                      class="flex flex-col sm:flex-row sm:items-center justify-between text-sm gap-1"
                    >
                      <span class="text-muted-foreground">{{ $t('settings.smtpServer') }}</span>
                      <div class="flex items-center gap-2">
                        <code
                          class="px-2 py-0.5 bg-background rounded border border-border text-xs font-mono"
                          >{{ clientHost(mailbox) }}:587</code
                        >
                        <span class="text-xs text-green-600 dark:text-green-400"
                          >STARTTLS</span
                        >
                        <button
                          class="p-1 hover:bg-background rounded transition-colors"
                          @click="copyText(`${clientHost(mailbox)}:587`)"
                        >
                          {{ $t('common.copy') }}
                        </button>
                      </div>
                    </div>
                  </div>
                  <div class="border-t border-border pt-2 mt-3 space-y-1">
                    <div class="flex items-center justify-between text-sm">
                      <span class="text-muted-foreground">{{ $t('common.username') }}</span
                      ><span class="text-foreground">{{ $t('settings.fullAddress') }}</span>
                    </div>
                    <div class="flex items-center justify-between text-sm">
                      <span class="text-muted-foreground">{{ $t('common.password') }}</span
                      ><span class="text-foreground">{{ $t('settings.appPasswordAbove') }}</span>
                    </div>
                  </div>
                </div>
              </div>
            </div>
          </section>

          <section class="bg-card border border-border rounded-lg p-4 md:p-6">
            <h2 class="text-lg font-semibold mb-4">{{ $t('settings.mailPrivacy') }}</h2>
            <p class="text-sm text-muted-foreground mb-4">
              {{ $t('settings.privacyHint') }}
            </p>
            <div class="space-y-3">
              <label
                class="flex items-start gap-3 p-3 rounded-md border border-border cursor-pointer hover:bg-accent/50 transition-colors"
                :class="
                  notificationForm.remoteContentPolicy === 0
                    ? 'border-primary bg-primary/5'
                    : ''
                "
              >
                <input
                  v-model.number="notificationForm.remoteContentPolicy"
                  type="radio"
                  name="remoteContentPolicy"
                  class="mt-0.5"
                  :value="0"
                />
                <div>
                  <div class="font-medium text-sm">{{ $t('settings.blockAlways') }}</div>
                  <div class="text-xs text-muted-foreground">
                    {{ $t('settings.blockAlwaysHint') }}
                  </div>
                </div>
              </label>
              <label
                class="flex items-start gap-3 p-3 rounded-md border border-border cursor-pointer hover:bg-accent/50 transition-colors"
                :class="
                  notificationForm.remoteContentPolicy === 2
                    ? 'border-primary bg-primary/5'
                    : ''
                "
              >
                <input
                  v-model.number="notificationForm.remoteContentPolicy"
                  type="radio"
                  name="remoteContentPolicy"
                  class="mt-0.5"
                  :value="2"
                />
                <div>
                  <div class="font-medium text-sm">{{ $t('settings.allowWhitelisted') }}</div>
                  <div class="text-xs text-muted-foreground">
                    {{ $t('settings.allowWhitelistedHint') }}
                  </div>
                </div>
              </label>
              <label
                class="flex items-start gap-3 p-3 rounded-md border border-border cursor-pointer hover:bg-accent/50 transition-colors"
                :class="
                  notificationForm.remoteContentPolicy === 1
                    ? 'border-primary bg-primary/5'
                    : ''
                "
              >
                <input
                  v-model.number="notificationForm.remoteContentPolicy"
                  type="radio"
                  name="remoteContentPolicy"
                  class="mt-0.5"
                  :value="1"
                />
                <div>
                  <div class="font-medium text-sm">{{ $t('settings.loadAlways') }}</div>
                  <div
                    class="text-xs text-muted-foreground text-amber-600 dark:text-amber-400"
                  >
                    {{ $t('settings.loadAlwaysHint') }}
                  </div>
                </div>
              </label>
            </div>
          </section>

          <section class="bg-card border border-border rounded-lg p-4 md:p-6">
            <h2 class="text-lg font-semibold mb-4">{{ $t('settings.notifications') }}</h2>
            <div class="space-y-4">
              <div class="flex items-center justify-between">
                <div>
                  <div>{{ $t('settings.browserNotifications') }}</div>
                  <div class="text-xs text-muted-foreground">
                    {{ browserNotificationHint }}
                  </div>
                </div>
                <div class="flex items-center gap-2">
                  <button
                    class="btn btn-outline btn-sm"
                    @click="enableBrowserPush"
                  >
                    {{ browserNotificationButtonText }}
                  </button>
                  <button
                    v-if="notificationState.webpushEnabled"
                    class="btn btn-outline btn-sm"
                    @click="sendBrowserNotificationTest"
                  >
                    {{ $t('settings.testNotification') }}
                  </button>
                </div>
              </div>

              <div class="flex flex-col gap-2">
                <div class="flex items-center justify-between">
                  <div>
                    <div>{{ $t('onboarding.telegram') }}</div>
                    <div class="text-xs text-muted-foreground">
                      {{ telegramStatusHint }}
                    </div>
                  </div>
                  <input
                    :checked="notificationState.telegramEnabled"
                    type="checkbox"
                    disabled
                    class="w-5 h-5 rounded border-input"
                  />
                </div>
                <div
                  class="rounded-lg border border-border bg-accent/20 p-3 text-sm"
                >
                  <div class="flex items-center justify-between gap-3">
                    <span class="text-muted-foreground">{{ $t('settings.currentState') }}</span>
                    <span class="font-medium">{{
                      notificationState.telegramEnabled
                        ? $t('settings.tgBoundShort')
                        : $t('settings.tgNotBoundShort')
                    }}</span>
                  </div>
                  <div
                    v-if="
                      notificationState.telegramEnabled &&
                      notificationState.telegramAccount
                    "
                    class="mt-2 flex items-center justify-between gap-3"
                  >
                    <span class="text-muted-foreground">{{ $t('settings.linkAccount') }}</span>
                    <span class="font-medium break-all">{{
                      notificationState.telegramAccount
                    }}</span>
                  </div>
                  <div class="mt-2 text-xs text-muted-foreground">
                    {{ $t('settings.tgWidgetHint') }}
                  </div>
                  <div class="mt-3 flex flex-wrap gap-2">
                    <TelegramLoginButton
                      v-if="
                        notificationState.telegramConfigured &&
                        !notificationState.telegramEnabled
                      "
                      :telegram-configured="notificationState.telegramConfigured"
                      @bound="handleTelegramBound"
                      @error="handleTelegramBindError"
                    />
                    <button
                      v-if="notificationState.telegramEnabled"
                      class="btn btn-outline btn-sm"
                      :disabled="telegramBusy"
                      @click="sendTelegramTest"
                    >
                      {{ $t('settings.sendTest') }}
                    </button>
                    <button
                      v-if="notificationState.telegramEnabled"
                      class="btn btn-soft-danger btn-sm"
                      :disabled="telegramBusy"
                      @click="unbindTelegram"
                    >
                      {{ $t('settings.unlinkTelegram') }}
                    </button>
                    <button
                      class="btn btn-outline btn-sm"
                      :disabled="telegramBusy"
                      @click="refreshNotificationsOnly"
                    >
                      {{ $t('compose.refreshStatus') }}
                    </button>
                  </div>
                </div>
              </div>

              <div class="flex items-center justify-between">
                <div>
                  <div>{{ $t('settings.previewBeforeSend') }}</div>
                  <div class="text-xs text-muted-foreground">
                    {{ $t('settings.previewBeforeSendHint') }}
                  </div>
                </div>
                <input
                  v-model="notificationForm.sendPreview"
                  type="checkbox"
                  class="w-5 h-5 rounded border-input"
                />
              </div>

              <div class="rounded-lg border border-border bg-accent/20 p-3 text-xs text-muted-foreground space-y-1">
                <div>{{ $t('settings.notifNote1') }}</div>
                <div>{{ $t('settings.notifNote2') }}</div>
              </div>
            </div>
            <div class="mt-4 rounded-lg border border-border bg-accent/20 p-3 text-xs text-muted-foreground">
              {{ $t('settings.notifNote3') }}
            </div>
          </section>

          <section class="bg-card border border-border rounded-lg p-4 md:p-6">
            <h2 class="text-lg font-semibold mb-4">{{ $t('settings.doNotDisturb') }}</h2>
            <div class="flex items-center justify-between">
              <div>
                <div>{{ $t('settings.enableDnd') }}</div>
                <div class="text-xs text-muted-foreground">
                  {{ $t('settings.dndHint') }}
                </div>
              </div>
              <input
                v-model="notificationForm.dndEnabled"
                type="checkbox"
                class="w-5 h-5 rounded border-input"
              />
            </div>
          </section>

          <section class="bg-card border border-border rounded-lg p-4 md:p-6">
            <h2 class="text-lg font-semibold mb-4">{{ $t('settings.batching') }}</h2>
            <div class="space-y-3">
              <label class="flex items-center gap-2 cursor-pointer">
                <input
                  v-model="notificationForm.digestMode"
                  type="radio"
                  name="digestMode"
                  class="w-4 h-4"
                  value="instant"
                />
                <div>
                  <div class="text-sm">{{ $t('settings.instant') }}</div>
                  <div class="text-xs text-muted-foreground">
                    {{ $t('settings.instantHint') }}
                  </div>
                </div>
              </label>
              <label class="flex items-center gap-2 cursor-pointer">
                <input
                  v-model="notificationForm.digestMode"
                  type="radio"
                  name="digestMode"
                  class="w-4 h-4"
                  value="digest"
                />
                <div>
                  <div class="text-sm">{{ $t('settings.batched') }}</div>
                  <div class="text-xs text-muted-foreground">
                    {{ $t('settings.batchedHint') }}
                  </div>
                </div>
              </label>
              <div
                v-if="notificationForm.digestMode === 'digest'"
                class="max-w-xs space-y-2 pl-6"
              >
                <label class="block text-sm font-medium"
                  >{{ $t('settings.batchInterval') }}</label
                >
                <input
                  v-model.number="notificationForm.aggregationMinutes"
                  type="number"
                  min="1"
                  max="1440"
                  class="input"
                />
                <div class="text-xs text-muted-foreground">
                  {{ $t('settings.batchIntervalHint') }}
                </div>
              </div>
            </div>
          </section>

          <section class="bg-card border border-border rounded-lg p-4 md:p-6">
            <h2 class="text-lg font-semibold mb-4">{{ $t('settings.notificationLog') }}</h2>
            <div
              v-if="notificationLogs.length === 0"
              class="text-sm text-muted-foreground"
            >
              {{ $t('settings.noRecords') }}
            </div>
            <div v-else class="space-y-2">
              <div
                v-for="item in notificationLogs"
                :key="item.id"
                class="rounded-lg border border-border bg-accent/20 p-3"
              >
                <div
                  class="flex flex-col gap-2 sm:flex-row sm:items-start sm:justify-between"
                >
                  <div class="min-w-0">
                    <div class="text-sm font-medium">
                      {{ formatAuditAction(item) }}
                    </div>
                    <div
                      v-if="formatAuditMeta(item)"
                      class="mt-1 text-xs text-muted-foreground break-all"
                    >
                      {{ formatAuditMeta(item) }}
                    </div>
                  </div>
                  <div class="text-xs text-muted-foreground flex-shrink-0">
                    {{ formatDate(item.created_at || item.createdAt) }}
                  </div>
                </div>
              </div>
            </div>
          </section>

          <section class="bg-card border border-border rounded-lg p-4 md:p-6">
            <h2 class="text-lg font-semibold mb-2">{{ $t('settings.aiAnalysis') }}</h2>
            <p class="text-sm text-muted-foreground mb-4">
              {{ $t('settings.aiIntro') }}
            </p>
            <label class="flex items-center gap-3 cursor-pointer">
              <input
                v-model="notificationForm.aiSecurityEnabled"
                type="checkbox"
                class="rounded border-border w-4 h-4"
              />
              <span class="text-sm">{{ $t('settings.aiConsent') }}</span>
            </label>
            <div class="mt-3 rounded-lg border border-border bg-accent/20 p-3 text-xs text-muted-foreground space-y-1">
              <div>{{ $t('settings.aiState') }}</div>
              <div>{{ $t('settings.aiNote') }}</div>
            </div>
          </section>

          <div class="flex justify-end">
            <button
              class="btn btn-primary btn-md"
              :disabled="notificationBusy"
              @click="saveNotifications"
            >
              {{ notificationBusy ? $t('common.saving') : $t('settings.saveNotifications') }}
            </button>
          </div>
        </template>

        <template v-else-if="activeTab === 'security'">

          <!-- 找回邮箱 -->
          <section class="bg-card border border-border rounded-lg overflow-hidden">
            <div class="p-5 border-b border-border flex items-start justify-between gap-4">
              <div>
                <h2 class="text-base font-semibold">{{ $t('settings.recoveryEmail') }}</h2>
                <p class="text-xs text-muted-foreground mt-0.5">{{ $t('settings.recoveryEmailHint') }}</p>
              </div>
              <span
                v-if="!canUsePasswordRecovery"
                class="inline-flex items-center px-2 py-0.5 rounded text-xs font-medium bg-muted text-muted-foreground"
              >{{ $t('settings.managedExternally') }}</span>
              <span
                v-else-if="recoveryEmailVerified"
                class="inline-flex items-center px-2 py-0.5 rounded text-xs font-medium bg-green-100 text-green-700 dark:bg-green-900/30 dark:text-green-400"
              >{{ $t('settings.emailVerified') }}</span>
              <span
                v-else-if="accountRecoveryEmail"
                class="inline-flex items-center px-2 py-0.5 rounded text-xs font-medium bg-amber-100 text-amber-700 dark:bg-amber-900/30 dark:text-amber-400"
              >{{ $t('settings.emailPending') }}</span>
              <span
                v-else
                class="inline-flex items-center px-2 py-0.5 rounded text-xs font-medium bg-muted text-muted-foreground"
              >{{ $t('settings.emailNotBound') }}</span>
            </div>

            <div class="p-5">
              <div v-if="!canUsePasswordRecovery" class="space-y-2">
                <p class="text-sm text-muted-foreground">
                  {{ $t('settings.externalRecoveryHint', { provider: recoveryProviderLabel }) }}
                </p>
              </div>

              <div v-else-if="recoveryEmailStage === 'view'" class="space-y-4">
                <div>
                  <div class="text-sm font-medium break-all">
                    {{ accountRecoveryEmail || $t('settings.emailNotBound') }}
                  </div>
                  <p v-if="recoveryEmailVerified" class="text-xs text-muted-foreground mt-1">
                    {{ $t('settings.recoveryReadyHint') }}
                  </p>
                  <p v-else-if="accountRecoveryEmail" class="text-xs text-amber-600 dark:text-amber-400 mt-1">
                    {{ $t('settings.recoveryPendingHint') }}
                  </p>
                  <p v-else class="text-xs text-amber-600 dark:text-amber-400 mt-1">
                    {{ $t('settings.recoveryMissingHint') }}
                  </p>
                </div>
                <button class="btn btn-primary btn-sm" @click="startRecoveryEmailEdit">
                  {{ recoveryEmailVerified ? $t('settings.changeRecoveryEmail') : accountRecoveryEmail ? $t('settings.verifyRecoveryEmail') : $t('settings.bindRecoveryEmail') }}
                </button>
              </div>

              <div v-else-if="recoveryEmailStage === 'edit'" class="space-y-4">
                <div>
                  <label class="block text-sm font-medium mb-1.5">{{ $t('settings.newRecoveryEmail') }}</label>
                  <input
                    v-model.trim="recoveryEmailForm.email"
                    type="email"
                    class="input w-full max-w-sm"
                    :placeholder="$t('auth.recoveryEmailHint')"
                    autocomplete="email"
                    @keyup.enter="sendRecoveryEmailCode"
                  />
                </div>

                <div class="space-y-3 rounded-lg border border-border bg-muted/20 p-4">
                  <p class="text-xs text-muted-foreground">{{ $t('settings.reauthRecoveryHint') }}</p>
                  <div>
                    <label class="block text-sm font-medium mb-1.5">{{ $t('settings.currentPassword') }}</label>
                    <input
                      v-model="recoveryEmailForm.currentPassword"
                      type="password"
                      class="input w-full max-w-sm"
                      :placeholder="$t('settings.currentPasswordPlaceholder')"
                      autocomplete="current-password"
                    />
                  </div>
                  <div v-if="user.totp_enabled">
                    <label class="block text-sm font-medium mb-1.5">{{ $t('settings.orTotpCode') }}</label>
                    <input
                      v-model.trim="recoveryEmailForm.totpCode"
                      type="text"
                      inputmode="numeric"
                      maxlength="6"
                      class="input w-36 text-center tracking-widest font-mono"
                      placeholder="000000"
                      autocomplete="one-time-code"
                    />
                  </div>
                </div>

                <p v-if="recoveryEmailError" class="text-sm text-destructive">{{ recoveryEmailError }}</p>
                <div class="flex flex-wrap gap-2">
                  <button class="btn btn-primary btn-sm" :disabled="recoveryEmailBusy || !canSendRecoveryEmailCode" @click="sendRecoveryEmailCode">
                    {{ recoveryEmailBusy ? $t('auth.sending') : $t('auth.sendCode') }}
                  </button>
                  <button class="btn btn-sm" :disabled="recoveryEmailBusy" @click="cancelRecoveryEmailEdit">{{ $t('common.cancel') }}</button>
                </div>
              </div>

              <div v-else class="space-y-4">
                <p class="text-sm text-muted-foreground">
                  {{ $t('settings.recoveryCodeSent', { email: recoveryEmailForm.email }) }}
                </p>
                <div>
                  <label class="block text-sm font-medium mb-1.5">{{ $t('common.verifyCode') }}</label>
                  <input
                    v-model.trim="recoveryEmailForm.code"
                    type="text"
                    inputmode="numeric"
                    maxlength="6"
                    class="input w-36 text-center tracking-widest font-mono text-lg"
                    placeholder="000000"
                    autocomplete="one-time-code"
                    @keyup.enter="verifyRecoveryEmail"
                  />
                </div>
                <p v-if="recoveryEmailError" class="text-sm text-destructive">{{ recoveryEmailError }}</p>
                <div class="flex flex-wrap gap-2">
                  <button class="btn btn-primary btn-sm" :disabled="recoveryEmailBusy || recoveryEmailForm.code.length !== 6" @click="verifyRecoveryEmail">
                    {{ recoveryEmailBusy ? $t('auth.verifying') : $t('settings.verifyAndSaveRecoveryEmail') }}
                  </button>
                  <button class="btn btn-outline btn-sm" :disabled="recoveryEmailBusy" @click="sendRecoveryEmailCode">
                    {{ $t('auth.resendCode') }}
                  </button>
                  <button class="btn btn-sm" :disabled="recoveryEmailBusy" @click="recoveryEmailStage = 'edit'">{{ $t('auth.useAnotherEmail') }}</button>
                  <button class="btn btn-sm" :disabled="recoveryEmailBusy" @click="cancelRecoveryEmailEdit">{{ $t('common.cancel') }}</button>
                </div>
              </div>
            </div>
          </section>

          <!-- 修改密码 -->
          <section v-if="user.provider === 'local'" class="bg-card border border-border rounded-lg overflow-hidden">
            <div class="p-5 border-b border-border">
              <h2 class="text-base font-semibold">{{ $t('settings.changePassword') }}</h2>
            </div>
            <div class="p-5 space-y-4">
              <div>
                <label class="block text-sm font-medium mb-1.5">{{ $t('settings.currentPassword') }}</label>
                <input v-model="pwForm.old" type="password" class="input w-full max-w-sm" :placeholder="$t('settings.currentPasswordPlaceholder')" autocomplete="current-password" />
              </div>
              <div>
                <label class="block text-sm font-medium mb-1.5">{{ $t('common.newPassword') }}</label>
                <input v-model="pwForm.new1" type="password" class="input w-full max-w-sm" :placeholder="$t('auth.passwordHint')" autocomplete="new-password" />
              </div>
              <div>
                <label class="block text-sm font-medium mb-1.5">{{ $t('settings.confirmNewPassword') }}</label>
                <input v-model="pwForm.new2" type="password" class="input w-full max-w-sm" :placeholder="$t('settings.confirmNewPasswordPlaceholder')" autocomplete="new-password" />
              </div>
              <p v-if="pwError" class="text-sm text-destructive">{{ pwError }}</p>
              <button class="btn btn-primary btn-sm" :disabled="pwBusy" @click="doChangePassword">
                {{ pwBusy ? $t('common.saving') : $t('settings.saveNewPassword') }}
              </button>
            </div>
          </section>

          <!-- 两步验证 -->
          <section class="bg-card border border-border rounded-lg overflow-hidden">
            <div class="p-5 border-b border-border flex items-center justify-between">
              <div>
                <h2 class="text-base font-semibold">{{ $t('settings.totp') }}</h2>
                <p class="text-xs text-muted-foreground mt-0.5">{{ $t('settings.totpHint') }}</p>
              </div>
              <span v-if="user.totp_enabled" class="inline-flex items-center px-2 py-0.5 rounded text-xs font-medium bg-green-100 text-green-700 dark:bg-green-900/30 dark:text-green-400">{{ $t('common.enabled3') }}</span>
              <span v-else class="inline-flex items-center px-2 py-0.5 rounded text-xs font-medium bg-muted text-muted-foreground">{{ $t('settings.notEnabled') }}</span>
            </div>
            <div class="p-5">
              <!-- 未启用：显示开启流程 -->
              <template v-if="!user.totp_enabled">
                <div v-if="!totpSetup.qrUrl">
                  <p class="text-sm text-muted-foreground mb-4">{{ $t('settings.totpIntro') }}</p>
                  <button class="btn btn-primary btn-sm" :disabled="totpBusy" @click="startTOTPSetup">
                    {{ totpBusy ? $t('settings.generating') : $t('settings.startSetup') }}
                  </button>
                </div>
                <div v-else class="space-y-4">
                  <p class="text-sm text-muted-foreground">{{ $t('settings.totpStep1') }}</p>
                  <div class="flex flex-col sm:flex-row gap-4 items-start">
                    <img :src="totpSetup.qrImg" alt="TOTP QR Code" class="w-40 h-40 border border-border rounded-lg bg-white p-1" />
                    <div class="flex-1 space-y-2">
                      <p class="text-xs text-muted-foreground">{{ $t('settings.manualKey') }}</p>
                      <code class="block text-xs font-mono bg-muted px-3 py-2 rounded break-all select-all">{{ totpSetup.secret }}</code>
                    </div>
                  </div>
                  <p class="text-sm text-muted-foreground">{{ $t('settings.totpStep2') }}</p>
                  <div class="flex gap-2 items-center">
                    <input v-model="totpSetup.code" type="text" inputmode="numeric" maxlength="6" class="input w-36 text-center tracking-widest font-mono text-lg" placeholder="000000" @keyup.enter="confirmTOTP" />
                    <button class="btn btn-primary btn-sm" :disabled="totpBusy" @click="confirmTOTP">
                      {{ totpBusy ? $t('auth.verifying') : $t('settings.confirmEnable') }}
                    </button>
                    <button class="btn btn-sm" @click="totpSetup = { qrUrl: '', qrImg: '', secret: '', code: '' }">{{ $t('common.cancel') }}</button>
                  </div>
                  <p v-if="totpError" class="text-sm text-destructive">{{ totpError }}</p>
                </div>
              </template>
              <!-- 已启用：显示关闭选项 -->
              <template v-else>
                <p class="text-sm text-muted-foreground mb-4">{{ $t('settings.totpEnabledNotice') }}</p>
                <div v-if="!totpDisableMode">
                  <button class="btn btn-sm border border-destructive text-destructive hover:bg-destructive/10" @click="totpDisableMode = true">{{ $t('settings.disableTotp') }}</button>
                </div>
                <div v-else class="flex gap-2 items-center">
                  <input v-model="totpDisableCode" type="text" inputmode="numeric" maxlength="6" class="input w-36 text-center tracking-widest font-mono text-lg" placeholder="000000" @keyup.enter="doDisableTOTP" />
                  <button class="btn btn-sm border border-destructive text-destructive hover:bg-destructive/10" :disabled="totpBusy" @click="doDisableTOTP">
                    {{ totpBusy ? $t('ticket.closing') : $t('settings.confirmDisable') }}
                  </button>
                  <button class="btn btn-sm" @click="totpDisableMode = false; totpDisableCode = ''">{{ $t('common.cancel') }}</button>
                </div>
                <p v-if="totpError" class="text-sm text-destructive mt-2">{{ totpError }}</p>
              </template>
            </div>
          </section>

          <section class="bg-card border border-border rounded-lg overflow-hidden">
            <div class="p-5 border-b border-border">
              <h2 class="text-base font-semibold">{{ $t('settings.currentSession') }}</h2>
            </div>
            <div class="p-5">
              <div class="flex items-center gap-4">
                <div
                  class="w-10 h-10 rounded-full bg-green-100 dark:bg-green-900/30 flex items-center justify-center flex-shrink-0"
                >
                  <svg
                    class="w-5 h-5 text-green-600 dark:text-green-400"
                    fill="none"
                    stroke="currentColor"
                    viewBox="0 0 24 24"
                    stroke-width="2"
                  >
                    <path
                      stroke-linecap="round"
                      stroke-linejoin="round"
                      d="M9 12l2 2 4-4m5.618-4.016A11.955 11.955 0 0112 2.944a11.955 11.955 0 01-8.618 3.04A12.02 12.02 0 003 9c0 5.591 3.824 10.29 9 11.622 5.176-1.332 9-6.03 9-11.622 0-1.042-.133-2.052-.382-3.016z"
                    ></path>
                  </svg>
                </div>
                <div class="min-w-0">
                  <div class="text-sm font-medium">
                    {{ currentLoginIp }}
                  </div>
                  <div class="text-xs text-muted-foreground">
                    {{ $t('settings.lastLoginAt', { time: currentLoginTime }) }}
                  </div>
                </div>
              </div>
            </div>
          </section>

          <section class="bg-card border border-border rounded-lg overflow-hidden">
            <div class="p-5 border-b border-border flex items-center justify-between">
              <h2 class="text-base font-semibold">{{ $t('settings.loginHistory') }}</h2>
              <button
                class="p-1 text-muted-foreground hover:text-foreground transition-colors"
                :title="$t('common.refresh')"
                :disabled="securityBusy"
                @click="refreshSecurity"
              >
                <svg
                  class="w-4 h-4"
                  fill="none"
                  stroke="currentColor"
                  viewBox="0 0 24 24"
                  stroke-width="2"
                >
                  <path
                    stroke-linecap="round"
                    stroke-linejoin="round"
                    d="M4 4v5h.582m15.356 2A8.001 8.001 0 004.582 9m0 0H9m11 11v-5h-.581m0 0a8.003 8.003 0 01-15.357-2m15.357 2H15"
                  ></path>
                </svg>
              </button>
            </div>
            <div class="divide-y divide-border">
              <div
                v-if="securityLogs.length === 0"
                class="p-8 text-center text-muted-foreground text-sm"
              >
                {{ $t('settings.noLoginHistory') }}
              </div>
              <div
                v-for="item in securityLogs"
                :key="item.id"
                class="px-5 py-3.5 flex items-center gap-4 hover:bg-accent/30 transition-colors"
              >
                <div
                  class="w-9 h-9 rounded-lg bg-muted flex items-center justify-center flex-shrink-0"
                >
                  <svg
                    class="w-5 h-5 text-muted-foreground"
                    fill="none"
                    stroke="currentColor"
                    viewBox="0 0 24 24"
                    stroke-width="1.5"
                  >
                    <rect x="2" y="3" width="20" height="14" rx="2" ry="2"></rect>
                    <line x1="8" y1="21" x2="16" y2="21"></line>
                    <line x1="12" y1="17" x2="12" y2="21"></line>
                  </svg>
                </div>
                <div class="flex-1 min-w-0">
                  <div class="flex items-center gap-2 flex-wrap">
                    <span class="text-sm font-medium">{{
                      parseUserAgent(item.user_agent).browser
                    }}</span>
                    <span class="text-xs text-muted-foreground">{{
                      parseUserAgent(item.user_agent).os
                    }}</span>
                    <span
                      class="inline-flex items-center px-1.5 py-0.5 rounded text-[10px] font-medium bg-muted text-muted-foreground"
                    >
                      {{ loginMethodLabel(item) }}
                    </span>
                  </div>
                  <div class="text-xs text-muted-foreground mt-0.5">
                    {{ item.ip_addr || $t('settings.unknownIp') }}
                  </div>
                </div>
                <div class="text-xs text-muted-foreground text-right flex-shrink-0">
                  {{ formatRelativeTime(item.created_at) }}
                </div>
              </div>
            </div>
            <div
              v-if="securityTotalPages > 1"
              class="px-5 py-3 border-t border-border flex items-center justify-between text-xs text-muted-foreground"
            >
              <span>{{ $t('settings.securityPaging', { total: securityTotal, page: securityPage, pages: securityTotalPages }) }}</span>
              <div class="flex items-center gap-2">
                <button
                  class="px-2.5 py-1 rounded border border-border hover:bg-accent disabled:opacity-40 disabled:cursor-not-allowed transition-colors"
                  :disabled="securityPage <= 1 || securityBusy"
                  @click="goToSecurityPage(securityPage - 1)"
                >
                  {{ $t('common.prevPage') }}
                </button>
                <button
                  class="px-2.5 py-1 rounded border border-border hover:bg-accent disabled:opacity-40 disabled:cursor-not-allowed transition-colors"
                  :disabled="securityPage >= securityTotalPages || securityBusy"
                  @click="goToSecurityPage(securityPage + 1)"
                >
                  {{ $t('common.nextPage') }}
                </button>
              </div>
            </div>
          </section>

          <section class="bg-card border border-border rounded-lg overflow-hidden">
            <div class="p-5 border-b border-border flex items-center justify-between">
              <h2 class="text-base font-semibold">{{ $t('settings.tempSendRequests') }}</h2>
              <button
                class="p-1 text-muted-foreground hover:text-foreground transition-colors"
                :title="$t('common.refresh')"
                :disabled="securityBusy"
                @click="refreshSecurity"
              >
                <svg
                  class="w-4 h-4"
                  fill="none"
                  stroke="currentColor"
                  viewBox="0 0 24 24"
                  stroke-width="2"
                >
                  <path
                    stroke-linecap="round"
                    stroke-linejoin="round"
                    d="M4 4v5h.582m15.356 2A8.001 8.001 0 004.582 9m0 0H9m11 11v-5h-.581m0 0a8.003 8.003 0 01-15.357-2m15.357 2H15"
                  ></path>
                </svg>
              </button>
            </div>
            <div class="divide-y divide-border">
              <div
                v-if="sendPermissionRequests.length === 0"
                class="p-8 text-center text-muted-foreground text-sm"
              >
                {{ $t('settings.noSendRequests') }}
              </div>
              <div
                v-for="item in sendPermissionRequests"
                :key="item.id"
                class="px-5 py-3.5 flex items-center gap-4 hover:bg-accent/30 transition-colors"
              >
                <div
                  class="w-9 h-9 rounded-lg bg-muted flex items-center justify-center flex-shrink-0"
                >
                  <svg
                    class="w-5 h-5 text-muted-foreground"
                    fill="none"
                    stroke="currentColor"
                    viewBox="0 0 24 24"
                    stroke-width="1.5"
                  >
                    <path
                      stroke-linecap="round"
                      stroke-linejoin="round"
                      d="M12 19l9 2-9-18-9 18 9-2zm0 0v-8"
                    ></path>
                  </svg>
                </div>
                <div class="flex-1 min-w-0">
                  <div class="flex items-center gap-2 flex-wrap">
                    <span class="text-sm font-medium truncate">{{
                      item.mailbox || "-"
                    }}</span>
                    <span
                      class="inline-flex items-center px-1.5 py-0.5 rounded text-[10px] font-medium"
                      :class="sendPermissionStatusClass(item.status)"
                    >
                      {{ sendPermissionStatusLabel(item.status) }}
                    </span>
                  </div>
                  <div class="text-xs text-muted-foreground mt-0.5">
                    {{ formatSendPermissionSummary(item) }}
                  </div>
                </div>
                <div class="text-xs text-muted-foreground text-right flex-shrink-0">
                  {{ formatRelativeTime(item.created_at) }}
                </div>
              </div>
            </div>
          </section>

        </template>
      </div>
    </div>
  </div>
</template>

<script setup>
import { translate as $t, dateLocale } from '@/i18n'
import { computed, onMounted, ref, watch } from "vue";
import QRCode from "qrcode";
import { useRoute, useRouter } from "vue-router";
import {
  authAPI,
  labelAPI,
  mailboxAPI,
  sendPermissionAPI,
  settingsAPI,
  subscriptionAPI,
  walletAPI,
  whitelistAPI,
} from "@/api";
import { useUIStore } from "@/stores/ui";
import { useUserStore } from "@/stores/user";
import { useBrandingStore } from "@/stores/branding";
import { oauthCallbackUrl } from "@/utils/appUrl";
import {
  findNodeLocBinding,
  hasNodeLocIdentity as userHasNodeLocIdentity,
  nodeLocLevelCode,
  normalizeAccountProvider,
} from "@/utils/accountIdentity";
import TelegramLoginButton from "@/components/TelegramLoginButton.vue";
import TurnstileWidget from "@/components/TurnstileWidget.vue";

const OAUTH_BIND_STATE_PREFIX = "oauth_bind_state:";
const SYSTEM_LABELS = new Set([$t('billing.personal'), $t('nav.spam'), $t('settings.labelWork'), $t('settings.labelArchived'), $t('settings.labelImportant')]);

const tabs = [
  { key: "account", label: $t('settings.tabAccount') },
  { key: "mail", label: $t('nav.mail') },
  { key: "notify", label: $t('settings.tabNotifications') },
  { key: "security", label: $t('settings.tabSecurity') },
];

const ui = useUIStore();
const branding = useBrandingStore();
const route = useRoute();
const router = useRouter();

// Energy wallet
const walletBalance = ref(0);
const walletCost = ref(0);
const walletTransferCost = ref(0);
const topupAmount = ref(null);
const topupBusy = ref(false);
const cnyProviders = ref([]);
const topupCNYAmount = ref(null);
const topupCNYProvider = ref("");
const topupCNYBusy = ref(false);
const showLedger = ref(false);
const ledger = ref([]);
const ledgerPage = ref(1);
const ledgerPerPage = 20;
const ledgerTotal = ref(0);
function ledgerType(t) { return ({ topup: $t('settings.topUp'), send_charge: $t('settings.ledgerSendCharge'), transfer_charge: $t('settings.ledgerTransferCharge'), refund: $t('settings.ledgerRefund'), admin_adjust: $t('settings.ledgerAdminAdjust') })[t] || t; }
function fmtTime(t) { return new Date(t).toLocaleString(); }
async function loadLedger() {
  try {
    const { data } = await walletAPI.ledger({ page: ledgerPage.value, per_page: ledgerPerPage });
    ledger.value = data.items || [];
    ledgerTotal.value = data.total || 0;
  } catch { /* ignore */ }
}
function toggleLedger() {
  showLedger.value = !showLedger.value;
  if (showLedger.value) { ledgerPage.value = 1; loadLedger(); }
}
async function loadWallet() {
  try {
    const { data } = await walletAPI.get();
    walletBalance.value = data.balance ?? 0;
    walletCost.value = data.cost_per_email ?? 0;
    walletTransferCost.value = data.cost_per_transfer ?? 0;
  } catch { /* ignore */ }
}
async function loadPaymentMethods() {
  try {
    const { data } = await subscriptionAPI.paymentMethods();
    cnyProviders.value = data.cny_enabled ? (data.providers || []) : [];
    topupCNYProvider.value = cnyProviders.value[0]?.name || "";
  } catch { /* ignore */ }
}
async function doTopup() {
  topupBusy.value = true;
  try {
    const { data } = await walletAPI.topup(topupAmount.value);
    if (data.payment_url) window.location.href = data.payment_url;
    else ui.error($t('billing.noPayLink'));
  } catch (e) {
    ui.error(e.response?.data?.error || e.response?.data || $t('settings.topUpFailed'));
  } finally {
    topupBusy.value = false;
  }
}
async function doTopupCNY() {
  topupCNYBusy.value = true;
  try {
    const { data } = await walletAPI.topupCNY(topupCNYAmount.value, topupCNYProvider.value);
    if (data.payment_url) window.location.href = data.payment_url;
    else ui.error($t('billing.noPayLink'));
  } catch (e) {
    ui.error(e.response?.data?.error || e.response?.data || $t('settings.topUpFailed'));
  } finally {
    topupCNYBusy.value = false;
  }
}
function handleWalletPaymentResult() {
  const p = route.query.payment;
  if (!p) return;
  if (p === "success") { ui.success($t('settings.topUpDone')); loadWallet(); }
  else ui.error($t('plan.paidFailed'));
  router.replace({ query: { ...route.query, payment: undefined } });
}
const userStore = useUserStore();

const activeTab = ref("account");
const user = ref({});
const timezone = ref("Asia/Shanghai");
const bindings = ref([]);
const mailboxes = ref([]);
const labels = ref([]);
const whitelistItems = ref([]);
const signatures = ref([]);
const imageHostApiKey = ref("");
const imageHostApiKeyConfigured = ref(false);
const appPasswordsByMailbox = ref({});
const appPasswordBusyByMailbox = ref({});
const revealedPassword = ref(null);
const notificationLogs = ref([]);
const securityLogs = ref([]);
const securityPage = ref(1);
const securityPerPage = 10;
const securityTotal = ref(0);
const securityTotalPages = computed(() =>
  Math.max(1, Math.ceil(securityTotal.value / securityPerPage)),
);
const sendPermissionRequests = ref([]);
const notificationState = ref({
  telegramEnabled: false,
  telegramAccount: "",
  telegramConfigured: false,
  webpushEnabled: false,
  aggregationEnabled: false,
  aggregationMinutes: 30,
});

const labelBusy = ref(false);
const whitelistBusy = ref(false);
const signatureBusy = ref(false);
const imageHostBusy = ref(false);
const autoReplyBusy = ref(false);
const mailboxAutoReplyBusy = ref(false);
const notificationBusy = ref(false);
const telegramBusy = ref(false);
const securityBusy = ref(false);

// ── 修改密码 ──────────────────────────────────────────
const pwForm = ref({ old: '', new1: '', new2: '' });
const pwBusy = ref(false);
const pwError = ref('');

// ── 找回邮箱 ──────────────────────────────────────────
const recoveryEmailStage = ref('view');
const recoveryEmailBusy = ref(false);
const recoveryEmailError = ref('');
const recoveryEmailForm = ref({
  email: '',
  code: '',
  currentPassword: '',
  totpCode: '',
});
const nodeLocBindBusy = ref(false);
const nodeLocBindError = ref('');
const nodeLocBindForm = ref({ currentPassword: '', totpCode: '' });
const nodeLocTurnstile = ref(null);
const nodeLocTurnstileToken = ref('');

function resetRecoveryEmailForm() {
  recoveryEmailForm.value = {
    email: '',
    code: '',
    currentPassword: '',
    totpCode: '',
  };
  recoveryEmailError.value = '';
}

function startRecoveryEmailEdit() {
  resetRecoveryEmailForm();
  // An address saved during optional registration still needs verification.
  // Reuse it here; a verified address must be replaced with a different one.
  recoveryEmailForm.value.email = recoveryEmailVerified.value
    ? ''
    : accountRecoveryEmail.value;
  recoveryEmailStage.value = 'edit';
}

function cancelRecoveryEmailEdit() {
  resetRecoveryEmailForm();
  recoveryEmailStage.value = 'view';
}

async function sendRecoveryEmailCode() {
  if (!canSendRecoveryEmailCode.value || recoveryEmailBusy.value) return;
  recoveryEmailBusy.value = true;
  recoveryEmailError.value = '';
  try {
    await authAPI.bindEmail(recoveryEmailForm.value.email, {
      currentPassword: recoveryEmailForm.value.currentPassword,
      totpCode: recoveryEmailForm.value.totpCode,
    });
    recoveryEmailForm.value.code = '';
    recoveryEmailStage.value = 'code';
    ui.toast($t('settings.recoveryEmailCodeSent'), 'success');
  } catch (error) {
    recoveryEmailError.value = error?.response?.data?.error || $t('auth.sendFailed');
  } finally {
    recoveryEmailBusy.value = false;
  }
}

async function verifyRecoveryEmail() {
  if (recoveryEmailForm.value.code.length !== 6 || recoveryEmailBusy.value) return;
  recoveryEmailBusy.value = true;
  recoveryEmailError.value = '';
  try {
    const { data } = await authAPI.verifyEmailBind(
      recoveryEmailForm.value.email,
      recoveryEmailForm.value.code,
      {
        currentPassword: recoveryEmailForm.value.currentPassword,
        totpCode: recoveryEmailForm.value.totpCode,
      },
    );
    user.value = {
      ...user.value,
      email: data?.email || recoveryEmailForm.value.email,
      email_verified: true,
    };
    await userStore.fetchMe();
    resetRecoveryEmailForm();
    recoveryEmailStage.value = 'view';
    ui.toast($t('settings.recoveryEmailSaved'), 'success');
  } catch (error) {
    recoveryEmailError.value = error?.response?.data?.error || $t('onboarding.verifyFailed');
  } finally {
    recoveryEmailBusy.value = false;
  }
}

function createOAuthState() {
  const bytes = new Uint8Array(24);
  window.crypto.getRandomValues(bytes);
  return Array.from(bytes, (value) => value.toString(16).padStart(2, '0')).join('');
}

async function startNodeLocBind() {
  if (!canStartNodeLocBind.value || nodeLocBindBusy.value) return;
  nodeLocBindBusy.value = true;
  nodeLocBindError.value = '';
  try {
    const provider = 'nodeloc';
    const state = createOAuthState();
    const redirectURI = oauthCallbackUrl(provider);
    const { data: challenge } = await authAPI.oauthBindChallenge(
      provider,
      state,
      nodeLocTurnstileToken.value,
    );
    const { data } = await authAPI.oauthBindURL(provider, redirectURI, state, {
      currentPassword: nodeLocBindForm.value.currentPassword,
      totpCode: nodeLocBindForm.value.totpCode,
    }, challenge?.proof || '');
    sessionStorage.setItem(`${OAUTH_BIND_STATE_PREFIX}${provider}`, state);
    window.location.assign(data.url);
  } catch (error) {
    nodeLocBindError.value = error?.response?.data?.error || $t('settings.nodeLocBindFailed');
    nodeLocTurnstileToken.value = '';
    nodeLocTurnstile.value?.reset();
    nodeLocBindBusy.value = false;
  }
}

async function doChangePassword() {
  pwError.value = '';
  if (!pwForm.value.old) { pwError.value = $t('settings.enterCurrentPassword'); return; }
  if (pwForm.value.new1.length < 8) { pwError.value = $t('settings.newPasswordTooShort'); return; }
  if (pwForm.value.new1 !== pwForm.value.new2) { pwError.value = $t('settings.passwordsDiffer'); return; }
  pwBusy.value = true;
  try {
    await authAPI.changePassword(pwForm.value.old, pwForm.value.new1);
    ui.success($t('settings.passwordChanged'));
    pwForm.value = { old: '', new1: '', new2: '' };
    setTimeout(() => { userStore.logout(); }, 1500);
  } catch (e) {
    pwError.value = e.response?.data?.error || $t('settings.changeFailed');
  } finally {
    pwBusy.value = false;
  }
}

// ── 两步验证 ──────────────────────────────────────────
const totpSetup = ref({ qrUrl: '', qrImg: '', secret: '', code: '' });
const totpBusy = ref(false);
const totpError = ref('');
const totpDisableMode = ref(false);
const totpDisableCode = ref('');

async function startTOTPSetup() {
  totpBusy.value = true;
  totpError.value = '';
  try {
    const { data } = await authAPI.enableTOTP();
    totpSetup.value.secret = data.secret;
    totpSetup.value.qrUrl = data.qr_url;
    // Generate QR code client-side (no external dependency)
    totpSetup.value.qrImg = await QRCode.toDataURL(data.qr_url, { width: 200, margin: 1 });
  } catch (e) {
    totpError.value = e.response?.data?.error || $t('settings.initFailed');
  } finally {
    totpBusy.value = false;
  }
}

async function confirmTOTP() {
  if (!totpSetup.value.code) return;
  totpBusy.value = true;
  totpError.value = '';
  try {
    await authAPI.verifyTOTP(totpSetup.value.code);
    ui.success($t('settings.totpEnabled'));
    user.value = { ...user.value, totp_enabled: true };
    totpSetup.value = { qrUrl: '', qrImg: '', secret: '', code: '' };
    userStore.user && (userStore.user.totp_enabled = true);
  } catch (e) {
    totpError.value = e.response?.data?.error || $t('settings.wrongCode');
  } finally {
    totpBusy.value = false;
  }
}

async function doDisableTOTP() {
  if (!totpDisableCode.value) return;
  totpBusy.value = true;
  totpError.value = '';
  try {
    await authAPI.disableTOTP(totpDisableCode.value);
    ui.success($t('settings.totpDisabled'));
    user.value = { ...user.value, totp_enabled: false };
    userStore.user && (userStore.user.totp_enabled = false);
    totpDisableMode.value = false;
    totpDisableCode.value = '';
  } catch (e) {
    totpError.value = e.response?.data?.error || $t('settings.wrongCode');
  } finally {
    totpBusy.value = false;
  }
}

const labelForm = ref({ name: "", color: "#10b981" });
const whitelistForm = ref({ pattern: "" });
const signatureForm = ref({
  id: "",
  name: "",
  mailbox_id: "",
  content: "",
  is_default: false,
});
const autoReplyForm = ref({
  is_enabled: false,
  reply_scope: "all",
  subject: "",
  content: "",
  start_at: "",
  end_at: "",
  reply_once: true,
});
const selectedAutoReplyMailboxId = ref("");
const mailboxAutoReplyForm = ref({
  is_enabled: false,
  reply_scope: "all",
  subject: "",
  content: "",
  start_at: "",
  end_at: "",
  reply_once: true,
});
const notificationForm = ref({
  remoteContentPolicy: 0,
  sendPreview: false,
  dndEnabled: false,
  digestMode: "instant",
  aiSecurityEnabled: false,
  aggregationMinutes: 30,
});

const quota = ref({
  storage_mb: 60,
  used_bytes: 0,
  mailbox_limit: 25,
  mailbox_count: 0,
  mailbox_week_created: 0,
  mailbox_week_limit: 25,
  send_per_day: 50,
  sent_today: 0,
  app_passwords: 0,
  mailbox_cooldown_threshold: 0,
});

const timezoneOptions = [
  { value: "Asia/Shanghai", label: "Asia/Shanghai (UTC+8)" },
  { value: "Asia/Tokyo", label: "Asia/Tokyo (UTC+9)" },
  { value: "Asia/Singapore", label: "Asia/Singapore (UTC+8)" },
  { value: "Asia/Hong_Kong", label: "Asia/Hong_Kong (UTC+8)" },
  { value: "Asia/Taipei", label: "Asia/Taipei (UTC+8)" },
  { value: "America/New_York", label: "America/New_York (UTC-5)" },
  { value: "America/Los_Angeles", label: "America/Los_Angeles (UTC-8)" },
  { value: "America/Chicago", label: "America/Chicago (UTC-6)" },
  { value: "Europe/London", label: "Europe/London (UTC+0)" },
  { value: "Europe/Paris", label: "Europe/Paris (UTC+1)" },
  { value: "Europe/Berlin", label: "Europe/Berlin (UTC+1)" },
  { value: "Australia/Sydney", label: "Australia/Sydney (UTC+11)" },
  { value: "Pacific/Auckland", label: "Pacific/Auckland (UTC+12)" },
  { value: "UTC", label: "UTC (UTC+0)" },
];

const normalizedLevel = computed(() => Number(user.value?.level || 0));
const nodeLocBinding = computed(
  () => findNodeLocBinding(bindings.value),
);
const normalizedProvider = computed(() =>
  normalizeAccountProvider(user.value),
);
const accountRecoveryEmail = computed(() => String(user.value?.email || "").trim());
const recoveryEmailVerified = computed(
  () => user.value?.email_verified === true && accountRecoveryEmail.value !== "",
);
const canUsePasswordRecovery = computed(() => {
  if (user.value?.can_use_password_recovery !== undefined) {
    return user.value.can_use_password_recovery === true;
  }
  return normalizedProvider.value === "local";
});
const recoveryProviderLabel = computed(() => {
  const names = {
    nodeloc: "NodeLoc",
    google: "Google",
    github: "GitHub",
    microsoft: "Microsoft",
  };
  return names[normalizedProvider.value] || String(user.value?.provider || "第三方平台");
});
const canSendRecoveryEmailCode = computed(() => {
  const email = recoveryEmailForm.value.email.trim();
  if (!canUsePasswordRecovery.value || !email || !email.includes("@")) return false;
  return Boolean(
    recoveryEmailForm.value.currentPassword ||
      (user.value?.totp_enabled && /^\d{6}$/.test(recoveryEmailForm.value.totpCode)),
  );
});
const canStartNodeLocBind = computed(() =>
  normalizedProvider.value === 'local' &&
  branding.loaded &&
  (!branding.turnstileEnabled || Boolean(nodeLocTurnstileToken.value)) &&
  Boolean(
    nodeLocBindForm.value.currentPassword ||
      (user.value?.totp_enabled && /^\d{6}$/.test(nodeLocBindForm.value.totpCode)),
  ),
);
const hasNodeLocIdentity = computed(
  () => userHasNodeLocIdentity(user.value, bindings.value),
);
const nodeLocBindingAccount = computed(() => {
  const account = String(
    nodeLocBinding.value?.external_account_name || "",
  ).trim();
  const display = String(
    nodeLocBinding.value?.external_display_name || "",
  ).trim();
  if (account && display && account !== display)
    return `${account} - ${display}`;
  return display || account || "";
});
const nodeLocExternalID = computed(() => {
  const bindingID = String(nodeLocBinding.value?.external_id || "").trim();
  if (bindingID) return bindingID;
  if (normalizedProvider.value === "nodeloc") {
    return String(user.value?.external_id || "").trim();
  }
  return "";
});
const accountIdentityLabel = computed(() => {
  if (normalizedProvider.value === "local") {
    return $t('settings.ordinaryAccount');
  }
  const providerNames = {
    nodeloc: "NodeLoc",
    google: "Google",
    github: "GitHub",
    microsoft: "Microsoft",
  };
  const provider = providerNames[normalizedProvider.value] || String(user.value?.provider || "");
  return $t('settings.providerAccount', { provider });
});
const nodeLocLevelLabel = computed(() => {
  const levelCode = nodeLocLevelCode(bindings.value);
  return levelCode
    ? formatNodeLocExternalLevel(levelCode)
    : $t('settings.nodeLocLevelPending');
});
const nodeLocSyncStatusLabel = computed(() => {
  const status = String(nodeLocBinding.value?.status || 'pending');
  const labels = {
    synchronized: 'settings.nodeLocStatusSynchronized',
    reauthorization_required: 'settings.nodeLocStatusReauth',
    sync_error: 'settings.nodeLocStatusError',
    pending: 'settings.nodeLocStatusPending',
  };
  return $t(labels[status] || labels.pending);
});
const nodeLocLastSyncedLabel = computed(() => {
  const value = nodeLocBinding.value?.last_synced_at;
  return value ? formatDate(value) : $t('settings.nodeLocNeverSynced');
});
const displayUsername = computed(() => String(user.value?.username || "-"));
const displayEmail = computed(() =>
  accountRecoveryEmail.value || $t('settings.emailNotBound'),
);
const storagePercent = computed(() => {
  const totalBytes =
    Math.max(Number(quota.value.storage_mb || 0), 0) * 1024 * 1024;
  if (!totalBytes) return 0;
  return Math.min(
    Math.round((Number(quota.value.used_bytes || 0) / totalBytes) * 100),
    100,
  );
});
const storageLevelTip = computed(() =>
  [
    $t('settings.bySystemQuotaLevel'),
    $t('settings.currentQuotaLevel', { level: formatSystemQuotaLevel(normalizedLevel.value) }),
    $t('settings.effectiveStorage', { mb: Number(quota.value.storage_mb || 0).toFixed(1) }),
  ].join("\n"),
);
const storageLevelTipLines = computed(() =>
  storageLevelTip.value.split("\n").filter(Boolean),
);
const mailboxLevelTip = computed(() =>
  [
    $t('settings.bySystemQuotaLevel'),
    $t('settings.currentQuotaLevel', { level: formatSystemQuotaLevel(normalizedLevel.value) }),
    $t('settings.effectiveWeekly', { n: quota.value.mailbox_week_limit }),
  ].join("\n"),
);
const mailboxLevelTipLines = computed(() =>
  mailboxLevelTip.value.split("\n").filter(Boolean),
);
const browserNotificationHint = computed(() => {
  if (typeof window === "undefined" || !("Notification" in window))
    return $t('onboarding.noNotificationSupport');
  if (notificationState.value.webpushEnabled)
    return $t('settings.browserGranted');
  if (Notification.permission === "denied")
    return $t('settings.browserDenied');
  return $t('settings.browserPrompt');
});
const browserNotificationButtonText = computed(() => {
  if (typeof window === "undefined" || !("Notification" in window))
    return $t('settings.unavailable');
  return notificationState.value.webpushEnabled ? $t('settings.recheck') : $t('settings.turnOn');
});
const telegramStatusHint = computed(() => {
  if (!notificationState.value.telegramConfigured) {
    return $t('settings.tgNotConfigured');
  }
  if (notificationState.value.telegramEnabled) {
    return notificationState.value.telegramAccount
      ? $t('settings.tgBoundAs', { account: notificationState.value.telegramAccount })
      : $t('settings.tgBound');
  }
  return $t('settings.tgNotBound');
});
const latestLogin = ref(null);
const currentLogin = computed(() => latestLogin.value || null);
const currentLoginIp = computed(
  () => currentLogin.value?.ip_addr || $t('settings.shownNextLogin'),
);
const currentLoginTime = computed(() =>
  currentLogin.value?.created_at
    ? formatRelativeTime(currentLogin.value.created_at)
    : $t('settings.noRecordsYet'),
);

function formatNodeLocExternalLevel(levelCode) {
  const normalized = String(levelCode || "").trim().toLowerCase();
  if (/^tl[0-8]$/.test(normalized)) return $t('settings.levelTL' + normalized.slice(2));
  return String(levelCode || "").trim().toUpperCase();
}

function formatSystemQuotaLevel(level) {
  const normalized = Number(level ?? 0);
  return $t('settings.systemQuotaCode', {
    level: Number.isFinite(normalized) ? normalized : 0,
  });
}

function formatBytes(bytes) {
  const num = Number(bytes || 0);
  if (num < 1024) return `${num} B`;
  if (num < 1024 * 1024) return `${(num / 1024).toFixed(1)} KB`;
  if (num < 1024 * 1024 * 1024) return `${(num / (1024 * 1024)).toFixed(1)} MB`;
  return `${(num / (1024 * 1024 * 1024)).toFixed(1)} GB`;
}

function formatDate(value) {
  if (!value) return $t('developer.neverUsed');
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return String(value);
  return date.toLocaleString(dateLocale());
}

function formatRelativeTime(value) {
  if (!value) return "-";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return String(value);
  const diffMs = Date.now() - date.getTime();
  if (diffMs >= 0) {
    const minute = 60 * 1000;
    const hour = 60 * minute;
    const day = 24 * hour;
    if (diffMs < minute) return $t('notifications.justNow');
    if (diffMs < hour) return $t('notifications.minutesAgo', { n: Math.floor(diffMs / minute) });
    if (diffMs < day) return $t('notifications.hoursAgo', { n: Math.floor(diffMs / hour) });
  }
  const pad = (num) => String(num).padStart(2, "0");
  return `${date.getFullYear()}/${pad(date.getMonth() + 1)}/${pad(
    date.getDate(),
  )} ${pad(date.getHours())}:${pad(date.getMinutes())}`;
}

function parseUserAgent(userAgent) {
  const ua = String(userAgent || "");
  let browser = $t('settings.unknownBrowser');
  if (/Edg\//i.test(ua)) browser = "Edge";
  else if (/Chrome\//i.test(ua)) browser = "Chrome";
  else if (/Firefox\//i.test(ua)) browser = "Firefox";
  else if (/Safari\//i.test(ua)) browser = "Safari";

  let os = $t('settings.unknownOs');
  if (/Windows/i.test(ua)) os = "Windows";
  else if (/Mac OS X|Macintosh/i.test(ua)) os = "macOS";
  else if (/Android/i.test(ua)) os = "Android";
  else if (/iPhone|iPad|iPod/i.test(ua)) os = "iOS";
  else if (/Linux/i.test(ua)) os = "Linux";
  return { browser, os };
}

function loginMethodLabel(item) {
  const metadata = item?.metadata || {};
  const rawMethod =
    typeof metadata === "string" ? metadata : String(metadata.method || "");
  if (rawMethod.includes("oauth")) return $t('settings.ssoLogin');
  if (rawMethod.includes("password")) return $t('settings.passwordLogin');
  return $t('settings.eventSignIn');
}

function sendPermissionStatusLabel(status) {
  const value = String(status || "");
  const map = {
    pending: $t('settings.reqPending'),
    approved: $t('settings.reqApproved'),
    rejected: $t('transfer.statusDeclined'),
    expired: $t('plan.statusExpired'),
  };
  return map[value] || value || $t('common.unknown');
}

function sendPermissionStatusClass(status) {
  const value = String(status || "");
  if (value === "approved")
    return "bg-green-100 text-green-700 dark:bg-green-900/30 dark:text-green-300";
  if (value === "rejected")
    return "bg-red-100 text-red-700 dark:bg-red-900/30 dark:text-red-300";
  if (value === "expired")
    return "bg-muted text-muted-foreground";
  return "bg-amber-100 text-amber-700 dark:bg-amber-900/30 dark:text-amber-300";
}

function formatSendPermissionSummary(item) {
  const parts = [];
  parts.push($t('settings.requestedHours', { n: Number(item?.duration_hours || 0) }));
  if (item?.domain) parts.push($t('settings.domainLabel', { domain: item.domain }));
  if (item?.approved_until && item?.status === "approved") {
    parts.push($t('settings.validUntil', { date: formatDate(item.approved_until) }));
  } else if (item?.requested_until) {
    parts.push($t('settings.requestedUntil', { date: formatDate(item.requested_until) }));
  }
  return parts.join(" · ");
}

function formatAuditAction(item) {
  const action = String(item?.action || "").trim();
  const map = {
    update_notifications: $t('settings.notifUpdated'),
    create_app_password: $t('settings.appPasswordGenerated'),
    delete_app_password: $t('settings.appPasswordDeleted'),
    update_mailbox_protocol: $t('settings.protocolUpdated'),
    start_telegram_bind: $t('settings.tgLinkStarted'),
    bind_telegram: $t('settings.tgLinked'),
    unbind_telegram: $t('settings.tgUnlinked'),
    test_telegram_notification: $t('settings.tgTestSent'),
    create_mailbox: $t('settings.mailboxCreated'),
    send_mail: $t('settings.mailSent'),
  };
  return map[action] || action || $t('settings.systemRecord');
}

function formatAuditMeta(item) {
  const metadata = item?.metadata || {};
  if (typeof metadata === "string") return metadata;
  if (metadata.address) return $t('settings.mailboxLabel', { address: metadata.address });
  if (metadata.name) return $t('settings.nameLabel', { name: metadata.name });
  if (metadata.bot_username) return $t('settings.botLabel', { bot: metadata.bot_username });
  if (metadata.chat_id) return $t('settings.chatIdLabel', { id: metadata.chat_id });
  if (Object.prototype.hasOwnProperty.call(metadata, "protocol_enabled")) {
    return $t('settings.protocolAccessLabel', { state: metadata.protocol_enabled ? $t('settings.on') : $t('settings.off') });
  }
  if (metadata.to || metadata.subject) {
    const parts = [];
    if (metadata.to) parts.push($t('settings.toLabel', { to: metadata.to }));
    if (metadata.subject) parts.push($t('settings.subjectLabel', { subject: metadata.subject }));
    return parts.join(" · ");
  }
  return "";
}

function formatDateTimeLocal(value) {
  if (!value) return "";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "";
  const offsetMs = date.getTimezoneOffset() * 60000;
  return new Date(date.getTime() - offsetMs).toISOString().slice(0, 16);
}

function serializeAutoReply(form) {
  return {
    is_enabled: Boolean(form?.is_enabled),
    reply_scope: form?.reply_scope === "external_only" ? "external_only" : "all",
    subject: String(form?.subject || "").trim(),
    content: String(form?.content || ""),
    start_at: form?.start_at ? new Date(form.start_at).toISOString() : null,
    end_at: form?.end_at ? new Date(form.end_at).toISOString() : null,
    reply_once: form?.reply_once !== false,
  };
}

function normalizeAutoReply(value) {
  const replyScope = value?.reply_scope || value?.replyScope || "all";
  return {
    is_enabled: Boolean(value?.is_enabled),
    reply_scope: replyScope === "external_only" ? "external_only" : "all",
    subject: value?.subject || "",
    content: value?.content || value?.bodyText || "",
    start_at: formatDateTimeLocal(value?.start_at || value?.startAt),
    end_at: formatDateTimeLocal(value?.end_at || value?.endAt),
    reply_once: value?.reply_once !== false,
  };
}

function isSystemLabel(name) {
  return SYSTEM_LABELS.has(String(name || "").trim());
}

function signatureMailboxLabel(sig) {
  if (!sig?.mailbox_id) return $t('settings.globalSignature');
  return (
    mailboxes.value.find(
      (mailbox) => String(mailbox.id) === String(sig.mailbox_id),
    )?.address || $t('settings.specificMailbox')
  );
}

function resetSignatureForm() {
  signatureForm.value = {
    id: "",
    name: "",
    mailbox_id: "",
    content: "",
    is_default: false,
  };
}

function clientHost(mailbox) {
  const address = String(mailbox?.address || "");
  const domain = address.includes("@") ? address.split("@")[1] : "";
  if (domain) return `mail.${domain}`;

  const configuredHost = String(user.value?.mailServerHostname || "").trim();
  if (configuredHost) return configuredHost;

  if (typeof window !== "undefined") {
    const currentHost = String(window.location.hostname || "").trim();
    if (currentHost) {
      return currentHost.startsWith("mail.") ? currentHost : `mail.${currentHost}`;
    }
  }

  return "mail.example.com";
}

async function copyText(text) {
  try {
    await navigator.clipboard.writeText(String(text || ""));
    ui.toast($t('common.copied'), "success");
  } catch {
    ui.toast($t('common.copyFailed'), "error");
  }
}

async function loadMailboxAppPasswords(mailboxId) {
  const { data } = await mailboxAPI.listAppPasswords(mailboxId);
  appPasswordsByMailbox.value = {
    ...appPasswordsByMailbox.value,
    [mailboxId]: Array.isArray(data) ? data : [],
  };
}

async function loadAllMailboxAppPasswords() {
  const next = {};
  for (const mailbox of mailboxes.value) {
    try {
      const { data } = await mailboxAPI.listAppPasswords(mailbox.id);
      next[mailbox.id] = Array.isArray(data) ? data : [];
    } catch {
      next[mailbox.id] = [];
    }
  }
  appPasswordsByMailbox.value = next;
}

async function refreshNotificationLogs() {
  try {
    const { data } = await settingsAPI.getAuditLogs();
    notificationLogs.value = normalizeNotificationLogs(data);
  } catch {}
}

async function createMailboxAppPassword(mailbox) {
  const name = window.prompt(
    $t('settings.appPasswordNamePrompt', { address: mailbox.address }),
    $t('settings.defaultClient'),
  );
  if (!name) return;
  appPasswordBusyByMailbox.value = {
    ...appPasswordBusyByMailbox.value,
    [mailbox.id]: true,
  };
  try {
    const { data } = await mailboxAPI.createAppPassword(
      mailbox.id,
      name.trim(),
    );
    revealedPassword.value = {
      mailboxId: mailbox.id,
      name: data?.name || name.trim(),
      password: data?.password || "",
    };
    await loadMailboxAppPasswords(mailbox.id);
    await refreshNotificationLogs();
    ui.toast($t('settings.appPasswordGeneratedToast'), "success");
  } catch (error) {
    ui.toast(error?.response?.data?.error || $t('settings.appPasswordGenerateFailed'), "error");
  } finally {
    appPasswordBusyByMailbox.value = {
      ...appPasswordBusyByMailbox.value,
      [mailbox.id]: false,
    };
  }
}

async function deleteMailboxAppPassword(mailboxId, passwordId) {
  if (!window.confirm($t('settings.appPasswordDeleteConfirm'))) return;
  try {
    await mailboxAPI.deleteAppPassword(mailboxId, passwordId);
    await loadMailboxAppPasswords(mailboxId);
    await refreshNotificationLogs();
    ui.toast($t('settings.appPasswordDeletedToast'), "success");
  } catch (error) {
    ui.toast(error?.response?.data?.error || $t('settings.appPasswordDeleteFailed'), "error");
  }
}

async function toggleMailboxProtocol(mailbox, event) {
  const next = Boolean(event?.target?.checked);
  try {
    await mailboxAPI.update(mailbox.id, {
      display_name: mailbox.display_name || mailbox.displayName || "",
      forward_to: mailbox.forward_to || mailbox.forwardTo || "",
      protocolEnabled: next,
      receiveEnabled: mailbox.receiveEnabled !== false,
    });
    mailbox.protocolEnabled = next;
    await refreshNotificationLogs();
    ui.toast(next ? $t('settings.protocolOn') : $t('settings.protocolOff'), "success");
  } catch (error) {
    if (event?.target) event.target.checked = mailbox.protocolEnabled !== false;
    ui.toast(error?.response?.data?.error || $t('settings.protocolUpdateFailed'), "error");
  }
}

async function enableBrowserPush() {
  if (!("Notification" in window)) {
    ui.error($t('onboarding.noNotificationSupport'));
    return;
  }
  if (Notification.permission === "granted") {
    try {
      notificationState.value.webpushEnabled = true;
      await settingsAPI.updateNotifications(buildNotificationPayload());
      ui.toast($t('settings.browserGrantedToast'), "success");
    } catch {
      ui.error($t('settings.browserSaveFailed'));
    }
    return;
  }
  try {
    const result = await Notification.requestPermission();
    if (result === "granted") {
      notificationState.value.webpushEnabled = true;
      await settingsAPI.updateNotifications(buildNotificationPayload());
      ui.toast($t('settings.browserGrantedToast'), "success");
      return;
    }
    ui.error($t('onboarding.notificationPermission'));
  } catch {
    ui.error($t('settings.browserEnableFailed'));
  }
}

async function handleTelegramBound() {
  await refreshNotificationsOnly();
  await refreshNotificationLogs();
  ui.success($t('settings.tgLinkedToast'));
}

function handleTelegramBindError(error) {
  ui.error(error?.response?.data?.error || error?.message || $t('auth.tgLinkFailed'));
}

async function unbindTelegram() {
  if (!window.confirm($t('settings.tgUnlinkConfirm'))) return;
  telegramBusy.value = true;
  try {
    await settingsAPI.unbindTelegram();
    await refreshNotificationsOnly();
    await refreshNotificationLogs();
    ui.success($t('settings.tgUnlinkedToast'));
  } catch (error) {
    ui.error(error?.response?.data?.error || $t('settings.tgUnlinkFailed'));
  } finally {
    telegramBusy.value = false;
  }
}

async function sendTelegramTest() {
  telegramBusy.value = true;
  try {
    await settingsAPI.testTelegram();
    await refreshNotificationLogs();
    ui.success($t('settings.tgTestSentToast'));
  } catch (error) {
    ui.error(error?.response?.data?.error || $t('settings.tgTestFailed'));
  } finally {
    telegramBusy.value = false;
  }
}

function sendBrowserNotificationTest() {
  if (!("Notification" in window) || Notification.permission !== "granted") {
    ui.error($t('settings.needPermissionFirst'));
    return;
  }
  const notification = new Notification($t('settings.testNotifTitle'), {
    body: $t('settings.testNotifBody'),
    tag: "caocong-mail-browser-test",
  });
  setTimeout(() => notification.close(), 5000);
}

function buildNotificationPayload() {
  const digestMode = notificationForm.value.digestMode || "instant";
  return {
    ...notificationForm.value,
    webpushEnabled: Boolean(notificationState.value.webpushEnabled),
    aggregationEnabled: digestMode === "digest",
    aggregationMinutes: Number(
      notificationForm.value.aggregationMinutes || 30,
    ),
  };
}

function normalizeNotificationLogs(data) {
  if (!Array.isArray(data)) return [];
  return data.filter((item) => {
    const action = String(item?.action || "");
    return [
      "update_notifications",
      "create_app_password",
      "delete_app_password",
      "update_mailbox_protocol",
      "start_telegram_bind",
      "bind_telegram",
      "unbind_telegram",
      "test_telegram_notification",
      "create_mailbox",
      "send_mail",
    ].includes(action);
  });
}

function applySecurityResponse(data) {
  // Backend returns { items, total, page, per_page } in paginated mode,
  // but tolerate a bare array for safety.
  const items = Array.isArray(data) ? data : data?.items || [];
  securityLogs.value = items.filter(
    (item) => String(item?.action || "") === "login",
  );
  securityTotal.value = Array.isArray(data)
    ? items.length
    : Number(data?.total || 0);
  // Keep $t('settings.lastLogin') anchored to the newest record (page 1), not the
  // first row of whatever page the user has navigated to.
  if (securityPage.value === 1) {
    latestLogin.value = securityLogs.value[0] || null;
  }
}

async function loadSecurityLogs() {
  const { data } = await settingsAPI.getAuditLogs({
    action: "login",
    page: securityPage.value,
    per_page: securityPerPage,
  });
  applySecurityResponse(data);
}

function goToSecurityPage(page) {
  const target = Math.min(Math.max(1, page), securityTotalPages.value);
  if (target === securityPage.value) return;
  securityPage.value = target;
  loadSecurityLogs().catch(() => {});
}

function normalizeSendPermissionRequests(data) {
  if (!Array.isArray(data)) return [];
  return data.slice(0, 20);
}

async function refreshSecurity() {
  securityBusy.value = true;
  securityPage.value = 1;
  try {
    const [auditRes, requestRes] = await Promise.allSettled([
      settingsAPI.getAuditLogs({
        action: "login",
        page: 1,
        per_page: securityPerPage,
      }),
      sendPermissionAPI.listMine(),
    ]);
    if (auditRes.status === "fulfilled") {
      applySecurityResponse(auditRes.value.data);
    }
    if (requestRes.status === "fulfilled") {
      sendPermissionRequests.value = normalizeSendPermissionRequests(
        requestRes.value.data,
      );
    }
  } catch {
    ui.toast($t('settings.securityRefreshFailed'), "error");
  } finally {
    securityBusy.value = false;
  }
}

async function refreshNotificationsOnly() {
  const { data } = await settingsAPI.getNotifications();
  notificationForm.value = {
    remoteContentPolicy: Number(data.remoteContentPolicy || 0),
    sendPreview: Boolean(data.sendPreview),
    dndEnabled: Boolean(data.dndEnabled),
    digestMode: data.digestMode || "instant",
    aiSecurityEnabled: Boolean(data.aiSecurityEnabled),
    aggregationMinutes: Number(data.aggregationMinutes || 30),
  };
  notificationState.value = {
    telegramEnabled: Boolean(data.telegramEnabled),
    telegramAccount: String(data.telegram_chat_id || "").trim(),
    telegramConfigured: Boolean(data.telegramConfigured),
    webpushEnabled:
      Boolean(data.webpushEnabled) ||
      ("Notification" in window && Notification.permission === "granted"),
    aggregationEnabled: Boolean(data.aggregationEnabled),
    aggregationMinutes: Number(data.aggregationMinutes || 30),
  };
}

async function loadSettings() {
  const [
    settingsRes,
    quotaRes,
    notificationsRes,
    signaturesRes,
    labelsRes,
    whitelistRes,
    mailboxesRes,
    auditLogsRes,
    sendPermissionRes,
  ] = await Promise.allSettled([
    settingsAPI.get(),
    settingsAPI.getQuota(),
    settingsAPI.getNotifications(),
    settingsAPI.getSignatures(),
    labelAPI.list(),
    whitelistAPI.list(),
    mailboxAPI.list(),
    settingsAPI.getAuditLogs(),
    sendPermissionAPI.listMine(),
  ]);

  if (settingsRes.status === "fulfilled") {
    const settings = settingsRes.value.data || {};
    user.value = settings;
    timezone.value = settings.timezone || "Asia/Shanghai";
    bindings.value = Array.isArray(settings.oauth_bindings)
      ? settings.oauth_bindings
      : [];
    imageHostApiKey.value = "";
    imageHostApiKeyConfigured.value = Boolean(settings.imageHostApiKeyConfigured);
    autoReplyForm.value = normalizeAutoReply(settings.autoReply);
  }
  if (quotaRes.status === "fulfilled")
    quota.value = { ...quota.value, ...(quotaRes.value.data || {}) };
  if (notificationsRes.status === "fulfilled") {
    const data = notificationsRes.value.data || {};
    notificationForm.value = {
      remoteContentPolicy: Number(data.remoteContentPolicy || 0),
      sendPreview: Boolean(data.sendPreview),
      dndEnabled: Boolean(data.dndEnabled),
      digestMode: data.digestMode || "instant",
      aiSecurityEnabled: Boolean(data.aiSecurityEnabled),
      aggregationMinutes: Number(data.aggregationMinutes || 30),
    };
    notificationState.value = {
      telegramEnabled: Boolean(data.telegramEnabled),
      telegramAccount: String(data.telegram_chat_id || "").trim(),
      telegramConfigured: Boolean(data.telegramConfigured),
      webpushEnabled:
        Boolean(data.webpushEnabled) ||
        ("Notification" in window && Notification.permission === "granted"),
      aggregationEnabled: Boolean(data.aggregationEnabled),
      aggregationMinutes: Number(data.aggregationMinutes || 30),
    };
  }
  if (signaturesRes.status === "fulfilled")
    signatures.value = Array.isArray(signaturesRes.value.data)
      ? signaturesRes.value.data
      : [];
  if (labelsRes.status === "fulfilled")
    labels.value = Array.isArray(labelsRes.value.data)
      ? labelsRes.value.data
      : [];
  if (whitelistRes.status === "fulfilled")
    whitelistItems.value = Array.isArray(whitelistRes.value.data)
      ? whitelistRes.value.data
      : [];
  if (mailboxesRes.status === "fulfilled") {
    mailboxes.value = Array.isArray(mailboxesRes.value.data)
      ? mailboxesRes.value.data
      : [];
    await loadAllMailboxAppPasswords();
  }
  if (auditLogsRes.status === "fulfilled") {
    notificationLogs.value = normalizeNotificationLogs(auditLogsRes.value.data);
  }
  securityPage.value = 1;
  settingsAPI
    .getAuditLogs({ action: "login", page: 1, per_page: securityPerPage })
    .then(({ data }) => {
      applySecurityResponse(data);
    })
    .catch(() => {});
  if (sendPermissionRes.status === "fulfilled") {
    sendPermissionRequests.value = normalizeSendPermissionRequests(
      sendPermissionRes.value.data,
    );
  }
}

async function saveTimezone() {
  try {
    await settingsAPI.update({ timezone: timezone.value });
    user.value = { ...user.value, timezone: timezone.value };
    ui.toast($t('settings.timezoneSaved'), "success");
  } catch (error) {
    ui.toast(error?.response?.data?.error || $t('settings.timezoneSaveFailed'), "error");
  }
}

async function createLabel() {
  labelBusy.value = true;
  try {
    await labelAPI.create({
      name: labelForm.value.name,
      color: labelForm.value.color,
    });
    labelForm.value = { name: "", color: "#10b981" };
    const { data } = await labelAPI.list();
    labels.value = Array.isArray(data) ? data : [];
    ui.toast($t('settings.labelCreated'), "success");
  } catch (error) {
    ui.toast(error?.response?.data?.error || $t('settings.labelCreateFailed'), "error");
  } finally {
    labelBusy.value = false;
  }
}

async function removeLabel(label) {
  try {
    await labelAPI.delete(label.id);
    labels.value = labels.value.filter((item) => item.id !== label.id);
    ui.toast($t('settings.labelDeleted'), "success");
  } catch (error) {
    ui.toast(error?.response?.data?.error || $t('settings.labelDeleteFailed'), "error");
  }
}

async function addWhitelist() {
  whitelistBusy.value = true;
  try {
    await whitelistAPI.add(whitelistForm.value.pattern);
    whitelistForm.value.pattern = "";
    const { data } = await whitelistAPI.list();
    whitelistItems.value = Array.isArray(data) ? data : [];
    ui.toast($t('settings.whitelistAdded'), "success");
  } catch (error) {
    ui.toast(error?.response?.data?.error || $t('settings.whitelistAddFailed'), "error");
  } finally {
    whitelistBusy.value = false;
  }
}

async function deleteWhitelist(id) {
  try {
    await whitelistAPI.delete(id);
    whitelistItems.value = whitelistItems.value.filter(
      (item) => item.id !== id,
    );
    ui.toast($t('settings.whitelistDeleted'), "success");
  } catch (error) {
    ui.toast(error?.response?.data?.error || $t('settings.whitelistDeleteFailed'), "error");
  }
}

function editSignature(sig) {
  signatureForm.value = {
    id: sig.id,
    name: sig.name || "",
    mailbox_id: sig.mailbox_id || "",
    content: sig.content || "",
    is_default: Boolean(sig.is_default),
  };
}

async function makeSignatureDefault(sig) {
  try {
    await settingsAPI.updateSignature(sig.id, {
      mailbox_id: sig.mailbox_id || null,
      name: sig.name,
      content: sig.content,
      is_html: Boolean(sig.is_html),
      is_default: true,
    });
    const { data } = await settingsAPI.getSignatures();
    signatures.value = Array.isArray(data) ? data : [];
    ui.toast($t('settings.defaultSignatureUpdated'), "success");
  } catch (error) {
    ui.toast(error?.response?.data?.error || $t('settings.defaultSignatureFailed'), "error");
  }
}

async function saveSignature() {
  signatureBusy.value = true;
  const payload = {
    mailbox_id: signatureForm.value.mailbox_id || null,
    name: signatureForm.value.name,
    content: signatureForm.value.content,
    is_html: false,
    is_default: Boolean(signatureForm.value.is_default),
  };
  try {
    if (signatureForm.value.id) {
      await settingsAPI.updateSignature(signatureForm.value.id, payload);
    } else {
      await settingsAPI.createSignature(payload);
    }
    resetSignatureForm();
    const { data } = await settingsAPI.getSignatures();
    signatures.value = Array.isArray(data) ? data : [];
    ui.toast($t('settings.signatureSaved'), "success");
  } catch (error) {
    ui.toast(error?.response?.data?.error || $t('settings.signatureSaveFailed'), "error");
  } finally {
    signatureBusy.value = false;
  }
}

async function deleteSignature(id) {
  try {
    await settingsAPI.deleteSignature(id);
    signatures.value = signatures.value.filter((item) => item.id !== id);
    if (signatureForm.value.id === id) resetSignatureForm();
    ui.toast($t('settings.signatureDeleted'), "success");
  } catch (error) {
    ui.toast(error?.response?.data?.error || $t('settings.signatureDeleteFailed'), "error");
  }
}

async function saveImageHostApiKey() {
  imageHostBusy.value = true;
  try {
    const newKey = imageHostApiKey.value.trim();
    await settingsAPI.update({ imageHostApiKey: newKey });
    if (newKey) imageHostApiKeyConfigured.value = true;
    imageHostApiKey.value = "";
    await userStore.fetchMe();
    ui.toast($t('settings.imageHostSaved'), "success");
  } catch (error) {
    ui.toast(error?.response?.data?.error || $t('settings.imageHostSaveFailed'), "error");
  } finally {
    imageHostBusy.value = false;
  }
}

async function clearImageHostApiKey() {
  imageHostBusy.value = true;
  try {
    await settingsAPI.update({ imageHostApiKeyClear: true });
    imageHostApiKey.value = "";
    imageHostApiKeyConfigured.value = false;
    await userStore.fetchMe();
    ui.toast($t('settings.imageHostCleared'), "success");
  } catch (error) {
    ui.toast(error?.response?.data?.error || $t('settings.imageHostSaveFailed'), "error");
  } finally {
    imageHostBusy.value = false;
  }
}

async function saveGlobalAutoReply() {
  autoReplyBusy.value = true;
  try {
    await settingsAPI.update({ autoReply: serializeAutoReply(autoReplyForm.value) });
    ui.toast($t('settings.globalAutoReplySaved'), "success");
  } catch (error) {
    ui.toast(error?.response?.data?.error || $t('settings.globalAutoReplyFailed'), "error");
  } finally {
    autoReplyBusy.value = false;
  }
}

async function loadMailboxAutoReply() {
  if (!selectedAutoReplyMailboxId.value) {
    mailboxAutoReplyForm.value = normalizeAutoReply({});
    return;
  }
  try {
    const { data } = await mailboxAPI.getAutoReply(
      selectedAutoReplyMailboxId.value,
    );
    mailboxAutoReplyForm.value = normalizeAutoReply(data);
  } catch {
    mailboxAutoReplyForm.value = normalizeAutoReply({});
  }
}

async function saveMailboxAutoReply() {
  if (!selectedAutoReplyMailboxId.value) return;
  mailboxAutoReplyBusy.value = true;
  try {
    await mailboxAPI.updateAutoReply(
      selectedAutoReplyMailboxId.value,
      serializeAutoReply(mailboxAutoReplyForm.value),
    );
    ui.toast($t('settings.mailboxAutoReplySaved'), "success");
  } catch (error) {
    ui.toast(error?.response?.data?.error || $t('settings.mailboxAutoReplyFailed'), "error");
  } finally {
    mailboxAutoReplyBusy.value = false;
  }
}

async function resetMailboxAutoReply() {
  if (!selectedAutoReplyMailboxId.value) return;
  mailboxAutoReplyBusy.value = true;
  try {
    await mailboxAPI.deleteAutoReply(selectedAutoReplyMailboxId.value);
    mailboxAutoReplyForm.value = normalizeAutoReply({});
    ui.toast($t('settings.mailboxAutoReplyCleared'), "success");
  } catch (error) {
    ui.toast(error?.response?.data?.error || $t('settings.mailboxAutoReplyClearFailed'), "error");
  } finally {
    mailboxAutoReplyBusy.value = false;
  }
}

async function saveNotifications() {
  notificationBusy.value = true;
  try {
    await settingsAPI.updateNotifications(buildNotificationPayload());
    await refreshNotificationLogs();
    ui.toast($t('settings.notifSaved'), "success");
  } catch (error) {
    ui.toast(error?.response?.data?.error || $t('settings.notifSaveFailed'), "error");
  } finally {
    notificationBusy.value = false;
  }
}

watch(selectedAutoReplyMailboxId, loadMailboxAutoReply);

onMounted(async () => {
  await branding.load(true);
  try {
    await loadSettings();
  } catch (error) {
    ui.toast(error?.response?.data?.error || $t('settings.loadFailed'), "error");
  }
  loadWallet();
  loadPaymentMethods();
  handleWalletPaymentResult();
});
</script>
