<template>
  <div class="h-dvh bg-background text-foreground flex flex-col overflow-y-auto onboarding-page">
    <div v-if="loaded" class="w-full max-w-lg mx-auto px-4 pt-5 pb-2 sm:pt-6">
      <div class="flex items-start justify-between gap-2 sm:gap-3">
        <div
          v-for="(label, index) in stepLabels"
          :key="label"
          class="flex items-start"
          :class="{ 'flex-1': index < stepLabels.length - 1 }"
        >
          <div class="flex flex-col items-center gap-2">
            <div
              class="w-10 h-10 sm:w-11 sm:h-11 rounded-full flex items-center justify-center text-base font-medium transition-colors"
              :class="stepCircleClass(index)"
            >
              <svg
                v-if="index < currentStep"
                class="w-4 h-4"
                fill="none"
                stroke="currentColor"
                viewBox="0 0 24 24"
              >
                <path
                  stroke-linecap="round"
                  stroke-linejoin="round"
                  stroke-width="2.5"
                  d="M5 13l4 4L19 7"
                />
              </svg>
              <span v-else>{{ index + 1 }}</span>
            </div>
            <span class="text-xs text-muted-foreground">{{ label }}</span>
          </div>
          <div
            v-if="index < stepLabels.length - 1"
            class="flex-1 h-0.5 mx-3 sm:mx-5 mt-5 transition-colors"
            :class="index < currentStep ? 'bg-primary' : 'bg-muted'"
          />
        </div>
      </div>
    </div>

    <div class="flex-1 flex items-start justify-center px-4 py-4 sm:py-6">
      <div v-if="!loaded" class="flex items-center justify-center py-20">
        <svg class="w-8 h-8 animate-spin text-primary" fill="none" viewBox="0 0 24 24">
          <circle cx="12" cy="12" r="10" stroke="currentColor" stroke-width="4" class="opacity-25" />
          <path class="opacity-75" fill="currentColor" d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4z" />
        </svg>
      </div>

      <div v-else class="w-full max-w-[440px]">
        <section v-if="currentStep === 0" class="card onboarding-card p-5 sm:p-6">
          <div class="text-center mb-5">
            <div class="mx-auto flex h-16 w-16 items-center justify-center rounded-2xl bg-primary/10 mb-4">
              <svg class="w-8 h-8 text-primary" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                <path stroke-linecap="round" stroke-linejoin="round" stroke-width="1.5" d="M9 12l2 2 4-4m5.618-4.016A11.955 11.955 0 0112 2.944a11.955 11.955 0 01-8.618 3.04A12.02 12.02 0 003 9c0 5.591 3.824 10.29 9 11.622 5.176-1.332 9-6.03 9-11.622 0-1.042-.133-2.052-.382-3.016z" />
              </svg>
            </div>
            <h2 class="text-xl font-bold">{{ $t('onboarding.savePasswordTitle') }}</h2>
            <p class="text-muted-foreground mt-2 text-sm">{{ $t('onboarding.savePasswordHint') }}</p>
          </div>

          <div class="space-y-4">
            <div class="rounded-lg border border-border bg-muted/30 p-4">
              <div class="flex items-start gap-3">
                <svg class="w-5 h-5 text-amber-500 mt-0.5 shrink-0" fill="currentColor" viewBox="0 0 20 20">
                  <path fill-rule="evenodd" d="M8.257 3.099c.765-1.36 2.722-1.36 3.486 0l5.58 9.92c.75 1.334-.213 2.98-1.742 2.98H4.42c-1.53 0-2.493-1.646-1.743-2.98l5.58-9.92zM11 13a1 1 0 11-2 0 1 1 0 012 0zm-1-8a1 1 0 00-1 1v3a1 1 0 002 0V6a1 1 0 00-1-1z" clip-rule="evenodd" />
                </svg>
                <div>
                  <p class="font-medium">{{ $t('onboarding.shownOnce') }}</p>
                  <p class="text-sm text-muted-foreground mt-1">{{ $t('onboarding.shownOnceHint') }}</p>
                </div>
              </div>
            </div>

            <div class="flex items-center gap-3">
              <code class="flex-1 px-4 py-3 bg-muted rounded-lg font-mono text-sm tracking-wider select-all overflow-x-auto">{{ initialPassword || '******' }}</code>
              <button type="button" @click="copyPassword" class="btn btn-outline btn-md shrink-0" :title="passwordCopied ? $t('common.copied') : $t('onboarding.copyPassword')">
                <svg v-if="!passwordCopied" class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2">
                  <path stroke-linecap="round" stroke-linejoin="round" d="M8 16H6a2 2 0 01-2-2V6a2 2 0 012-2h8a2 2 0 012 2v2m-6 12h8a2 2 0 002-2v-8a2 2 0 00-2-2h-8a2 2 0 00-2 2v8a2 2 0 002 2z" />
                </svg>
                <svg v-else class="w-4 h-4 text-green-600" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2">
                  <path stroke-linecap="round" stroke-linejoin="round" d="M5 13l4 4L19 7" />
                </svg>
              </button>
            </div>

            <button type="button" @click="continueAfterPassword" :disabled="!initialPassword" class="btn btn-primary btn-md w-full">
              {{ $t('onboarding.savedContinue') }}
            </button>
          </div>
        </section>

        <section v-else-if="currentStep === 1" class="card onboarding-card p-5 sm:p-6">
          <div class="text-center mb-5">
            <div class="mx-auto flex h-16 w-16 items-center justify-center rounded-2xl bg-primary/10 mb-4">
              <svg class="w-8 h-8 text-primary" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                <path stroke-linecap="round" stroke-linejoin="round" stroke-width="1.5" d="M3 8l7.89 5.26a2 2 0 002.22 0L21 8M5 19h14a2 2 0 002-2V7a2 2 0 00-2-2H5a2 2 0 00-2 2v10a2 2 0 002 2z" />
              </svg>
            </div>
            <h2 class="text-xl font-bold">{{ $t('onboarding.bindEmailTitle') }}</h2>
            <p class="text-muted-foreground mt-2 text-sm">{{ $t(bindEmailHintKey) }}</p>
          </div>

          <div v-if="boundEmail" class="space-y-4">
            <div class="rounded-lg border border-green-200 bg-green-50 p-4 text-green-700 dark:border-green-800 dark:bg-green-900/20 dark:text-green-400">
              <div class="flex items-center gap-2">
                <svg class="w-5 h-5" fill="currentColor" viewBox="0 0 20 20">
                  <path fill-rule="evenodd" d="M10 18a8 8 0 100-16 8 8 0 000 16zm3.707-9.293a1 1 0 00-1.414-1.414L9 10.586 7.707 9.293a1 1 0 00-1.414 1.414l2 2a1 1 0 001.414 0l4-4z" clip-rule="evenodd" />
                </svg>
                <span class="text-sm font-medium">{{ $t('onboarding.boundTo', { email: boundEmail }) }}</span>
              </div>
            </div>
            <button type="button" @click="currentStep = 2" class="btn btn-primary btn-md w-full">
              {{ $t('common.continue') }}
            </button>
          </div>

          <div v-else-if="bindEmailStep === 'code'" class="space-y-4">
            <p class="text-sm text-muted-foreground">
              {{ $t('auth.codeSentPrefix') }}<span class="font-medium text-foreground">{{ bindEmailValue }}</span>{{ $t('onboarding.codeSentSuffix') }}
            </p>
            <div>
              <label class="block text-sm font-medium mb-2">{{ $t('common.verifyCode') }}</label>
              <input
                v-model="bindEmailCode"
                type="text"
                inputmode="numeric"
                maxlength="6"
                :placeholder="$t('auth.codeHint')"
                class="input text-center text-lg tracking-[0.5em]"
              />
            </div>
            <div v-if="bindEmailError" class="text-sm text-red-500">{{ bindEmailError }}</div>
            <button type="button" @click="verifyBindEmail" :disabled="bindEmailLoading || !bindEmailCode" class="btn btn-primary btn-md w-full">
              {{ bindEmailLoading ? $t('auth.verifying') : $t('onboarding.verifyAndBind') }}
            </button>
            <button type="button" @click="skipBindEmail" class="btn btn-outline btn-md w-full">
              {{ $t('onboarding.later') }}
            </button>
          </div>

          <div v-else class="space-y-4">
            <div
              v-if="pendingRecoveryEmail"
              class="rounded-lg border border-amber-200 bg-amber-50 p-3 text-sm text-amber-800 dark:border-amber-800 dark:bg-amber-900/20 dark:text-amber-300"
            >
              {{ $t('onboarding.emailPendingVerification', { email: pendingRecoveryEmail }) }}
            </div>
            <div>
              <label class="block text-sm font-medium mb-2">{{ $t('auth.recoveryEmail') }}</label>
              <input
                v-model="bindEmailValue"
                type="email"
                :placeholder="$t('onboarding.recoveryEmailPlaceholder')"
                class="input w-full"
              />
            </div>
            <div>
              <label class="block text-sm font-medium mb-2">{{ $t('settings.currentPassword') }}</label>
              <input
                v-model="bindEmailPassword"
                type="password"
                :placeholder="$t('settings.currentPasswordPlaceholder')"
                autocomplete="current-password"
                class="input w-full"
              />
            </div>
            <div v-if="bindEmailError" class="text-sm text-red-500">{{ bindEmailError }}</div>
            <button type="button" @click="startBindEmail" :disabled="bindEmailLoading || !bindEmailValue || !bindEmailPassword" class="btn btn-primary btn-md w-full">
              {{ bindEmailLoading ? $t('auth.sending') : $t('auth.sendCode') }}
            </button>
            <button type="button" @click="skipBindEmail" class="btn btn-outline btn-md w-full">
              {{ $t('common.skip') }}
            </button>
          </div>
        </section>

        <section v-else-if="currentStep === 2" class="card onboarding-card p-5 sm:p-6">
          <div class="text-center mb-5">
            <div class="mx-auto flex h-16 w-16 items-center justify-center rounded-2xl bg-primary/10 mb-4">
              <svg class="w-8 h-8 text-primary" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                <path stroke-linecap="round" stroke-linejoin="round" stroke-width="1.5" d="M3 8l7.89 5.26a2 2 0 002.22 0L21 8M5 19h14a2 2 0 002-2V7a2 2 0 00-2-2H5a2 2 0 00-2 2v10a2 2 0 002 2z" />
              </svg>
            </div>
            <h2 class="text-xl font-bold">{{ $t('onboarding.createMailboxTitle') }}</h2>
            <p class="text-muted-foreground mt-2 text-sm">{{ $t('onboarding.createMailboxHint') }}</p>
          </div>

          <div class="space-y-4">
            <div>
              <label class="block text-sm font-medium mb-2">{{ $t('common.mailboxAddress') }}</label>
              <!-- min-w-0 lets the prefix field shrink past its 20-character intrinsic
                   width, which is what otherwise pushes the domain select outside the card. -->
              <div class="flex flex-col gap-3 sm:flex-row">
                <input
                  v-model="mailboxPrefix"
                  type="text"
                  :placeholder="$t('onboarding.prefixPlaceholder')"
                  class="input min-w-0 flex-1"
                  :class="mailboxStatus === 'available' ? 'border-green-500 focus-visible:ring-green-500/30' : mailboxStatus === 'unavailable' ? 'border-red-500 focus-visible:ring-red-500/30' : ''"
                  @input="checkMailboxAvailable"
                />
                <select
                  v-model="selectedDomainId"
                  class="select sm:w-auto sm:shrink-0 sm:max-w-[210px]"
                  @change="checkMailboxAvailable"
                >
                  <option v-for="domain in availableDomains" :key="domain.id" :value="domain.id">@{{ domain.domain }}</option>
                </select>
              </div>
              <p v-if="availableDomains.length === 0" class="text-xs text-muted-foreground mt-2">
                {{ $t('onboarding.noDomainForTier') }}
              </p>
              <p v-if="mailboxMessage" :class="['text-xs mt-2', mailboxStatus === 'available' ? 'text-green-600 dark:text-green-400' : mailboxStatus === 'unavailable' ? 'text-red-600 dark:text-red-400' : 'text-muted-foreground']">
                {{ mailboxMessage }}
              </p>
            </div>

            <div v-if="mailboxAddressPreview" class="rounded-lg bg-muted p-4">
              <div class="text-xs text-muted-foreground mb-1">{{ $t('onboarding.fullAddress') }}</div>
              <div class="font-mono text-base font-medium break-all">{{ mailboxAddressPreview }}</div>
            </div>

            <button type="button" @click="createMailbox" :disabled="!mailboxPrefix || mailboxStatus !== 'available' || creatingMailbox" class="btn btn-primary btn-md w-full">
              {{ creatingMailbox ? $t('common.creating') : $t('onboarding.createMailboxTitle') }}
            </button>

            <div v-if="createdMailbox" class="rounded-lg border border-green-200 bg-green-50 p-4 text-green-700 dark:border-green-800 dark:bg-green-900/20 dark:text-green-400">
              <div class="flex items-center gap-2">
                <svg class="w-5 h-5" fill="currentColor" viewBox="0 0 20 20">
                  <path fill-rule="evenodd" d="M10 18a8 8 0 100-16 8 8 0 000 16zm3.707-9.293a1 1 0 00-1.414-1.414L9 10.586 7.707 9.293a1 1 0 00-1.414 1.414l2 2a1 1 0 001.414 0l4-4z" clip-rule="evenodd" />
                </svg>
                <span class="text-sm font-medium">{{ $t('onboarding.mailboxCreated', { address: createdMailbox }) }}</span>
              </div>
            </div>
          </div>

          <button v-if="createdMailbox" type="button" @click="currentStep = 3" class="btn btn-primary btn-md w-full mt-5">
            {{ $t('onboarding.continueSetup') }}
          </button>
        </section>

        <section v-else-if="currentStep === 3" class="card onboarding-card p-5 sm:p-6">
          <div class="text-center mb-5">
            <div class="mx-auto flex h-16 w-16 items-center justify-center rounded-2xl bg-primary/10 mb-4">
              <svg class="w-8 h-8 text-primary" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                <path stroke-linecap="round" stroke-linejoin="round" stroke-width="1.5" d="M15 17h5l-1.405-1.405A2.032 2.032 0 0118 14.158V11a6.002 6.002 0 00-4-5.659V5a2 2 0 10-4 0v.341C7.67 6.165 6 8.388 6 11v3.159c0 .538-.214 1.055-.595 1.436L4 17h5m6 0v1a3 3 0 11-6 0v-1m6 0H9" />
              </svg>
            </div>
            <h2 class="text-xl font-bold">{{ $t('onboarding.notifyTitle') }}</h2>
            <p class="text-muted-foreground mt-2 text-sm">{{ $t('onboarding.notifyHint') }}</p>
          </div>

          <div class="space-y-4">
            <div class="rounded-lg border border-border p-4">
              <div class="flex items-center justify-between gap-4">
                <div class="flex items-center gap-4 min-w-0">
                  <div class="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg bg-violet-500/10">
                    <svg class="w-5 h-5 text-violet-500" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                      <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M21 12a9 9 0 01-9 9m9-9a9 9 0 00-9-9m9 9H3m9 9a9 9 0 01-9-9m9 9c1.657 0 3-4.03 3-9s-1.343-9-3-9m0 18c-1.657 0-3-4.03-3-9s1.343-9 3-9m-9 9a9 9 0 019-9" />
                    </svg>
                  </div>
                  <div>
                    <div class="text-sm font-medium">{{ $t('onboarding.webPush') }}</div>
                    <div class="text-xs text-muted-foreground">{{ $t('onboarding.webPushHint') }}</div>
                  </div>
                </div>
                <div v-if="browserNotificationEnabled" class="shrink-0 text-sm text-green-600 dark:text-green-400">{{ $t('common.enabled') }}</div>
                <button v-else type="button" @click="enableBrowserNotification" :disabled="enablingNotification" class="btn btn-outline btn-sm shrink-0">
                  {{ enablingNotification ? $t('onboarding.enabling') : $t('common.enable') }}
                </button>
              </div>
            </div>

            <div class="rounded-lg border border-border p-4">
              <div class="flex items-center justify-between gap-4">
                <div class="flex items-center gap-4 min-w-0">
                  <div class="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg bg-purple-500/10">
                    <svg class="w-5 h-5 text-[#0088cc]" viewBox="0 0 24 24" fill="currentColor">
                      <path d="M12 2C6.48 2 2 6.48 2 12s4.48 10 10 10 10-4.48 10-10S17.52 2 12 2zm4.64 6.8c-.15 1.58-.8 5.42-1.13 7.19-.14.75-.42 1-.68 1.03-.58.05-1.02-.38-1.58-.75-.88-.58-1.38-.94-2.23-1.5-.99-.65-.35-1.01.22-1.59.15-.15 2.71-2.48 2.76-2.69a.2.2 0 00-.05-.18c-.06-.05-.14-.03-.21-.02-.09.02-1.49.95-4.22 2.79-.4.27-.76.41-1.08.4-.36-.01-1.04-.2-1.55-.37-.63-.2-1.12-.31-1.08-.66.02-.18.27-.36.74-.55 2.92-1.27 4.86-2.11 5.83-2.51 2.78-1.16 3.35-1.36 3.73-1.36.08 0 .27.02.39.12.1.08.13.19.14.27-.01.06.01.24 0 .38z" />
                    </svg>
                  </div>
                  <div>
                    <div class="text-sm font-medium">{{ $t('onboarding.telegram') }}</div>
                    <div class="text-xs text-muted-foreground">
                      <span v-if="telegramBound">{{ $t('onboarding.tgBoundTo', { username: telegramUsername }) }}</span>
                      <span v-else-if="telegramConfigured">{{ $t('onboarding.telegramHint') }}</span>
                      <span v-else>{{ $t('onboarding.telegramDisabled') }}</span>
                    </div>
                  </div>
                </div>
                <div v-if="telegramBound" class="shrink-0 text-sm text-green-600 dark:text-green-400">{{ $t('common.linked') }}</div>
                <TelegramLoginButton
                  v-else
                  class="shrink-0"
                  :telegram-configured="telegramConfigured"
                  @bound="handleTelegramBound"
                  @error="handleTelegramBindError"
                />
              </div>
            </div>
          </div>

          <div class="grid grid-cols-1 sm:grid-cols-2 gap-3 mt-5">
            <button type="button" @click="currentStep = 4" class="btn btn-outline btn-md w-full">
              {{ $t('onboarding.setUpLater') }}
            </button>
            <button type="button" @click="currentStep = 4" class="btn btn-primary btn-md w-full">
              {{ $t('common.continue') }}
            </button>
          </div>
        </section>

        <section v-else class="card onboarding-card p-5 sm:p-6">
          <div class="text-center mb-5">
            <div class="mx-auto flex h-16 w-16 items-center justify-center rounded-full bg-green-500/10 mb-4">
              <svg class="w-8 h-8 text-green-500" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M9 12l2 2 4-4m6 2a9 9 0 11-18 0 9 9 0 0118 0z" />
              </svg>
            </div>
            <h2 class="text-xl font-bold">{{ $t('onboarding.doneTitle') }}</h2>
            <p class="text-muted-foreground mt-2 text-sm">{{ $t('onboarding.doneHint') }}</p>
          </div>

          <div v-if="createdMailbox" class="rounded-lg bg-muted p-4 text-center mb-5">
            <div class="text-xs text-muted-foreground mb-1">{{ $t('onboarding.yourAddress') }}</div>
            <div class="font-mono text-lg font-semibold break-all">{{ createdMailbox }}</div>
          </div>

          <div class="grid grid-cols-1 sm:grid-cols-3 gap-3 mb-5">
            <button type="button" @click="$router.push('/manage/mailboxes')" class="flex flex-col items-center gap-2 p-4 border border-border rounded-lg hover:bg-accent transition-colors">
              <svg class="w-6 h-6 text-muted-foreground" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                <path stroke-linecap="round" stroke-linejoin="round" stroke-width="1.5" d="M20 13V6a2 2 0 00-2-2H6a2 2 0 00-2 2v7m16 0v5a2 2 0 01-2 2H6a2 2 0 01-2-2v-5m16 0h-2.586a1 1 0 00-.707.293l-2.414 2.414a1 1 0 01-.707.293h-3.172a1 1 0 01-.707-.293l-2.414-2.414A1 1 0 006.586 13H4" />
              </svg>
              <span class="text-xs font-medium">{{ $t('nav.mailboxes') }}</span>
            </button>
            <button type="button" @click="$router.push('/manage/rules')" class="flex flex-col items-center gap-2 p-4 border border-border rounded-lg hover:bg-accent transition-colors">
              <svg class="w-6 h-6 text-muted-foreground" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                <path stroke-linecap="round" stroke-linejoin="round" stroke-width="1.5" d="M12 6V4m0 2a2 2 0 100 4m-6 8a2 2 0 100-4m0 4a2 2 0 110-4m0 4v2m0-6V4m6 6v10m6-2a2 2 0 100-4m0 4a2 2 0 110-4m0 4v2m0-6V4" />
              </svg>
              <span class="text-xs font-medium">{{ $t('onboarding.mailRules') }}</span>
            </button>
            <button type="button" @click="$router.push('/manage/account')" class="flex flex-col items-center gap-2 p-4 border border-border rounded-lg hover:bg-accent transition-colors">
              <svg class="w-6 h-6 text-muted-foreground" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                <path stroke-linecap="round" stroke-linejoin="round" stroke-width="1.5" d="M10.325 4.317c.426-1.756 2.924-1.756 3.35 0a1.724 1.724 0 002.573 1.066c1.543-.94 3.31.826 2.37 2.37a1.724 1.724 0 001.066 2.573c1.756.426 1.756 2.924 0 3.35a1.724 1.724 0 00-1.066 2.573c.94 1.543-.826 3.31-2.37 2.37a1.724 1.724 0 00-2.573 1.066c-.426 1.756-2.924 1.756-3.35 0a1.724 1.724 0 00-2.573-1.066c-1.543.94-3.31-.826-2.37-2.37a1.724 1.724 0 00-1.066-2.573c-1.756-.426-1.756-2.924 0-3.35a1.724 1.724 0 001.066-2.573c-.94-1.543.826-3.31 2.37-2.37.996.608 2.296.07 2.572-1.065z" />
              </svg>
              <span class="text-xs font-medium">{{ $t('onboarding.personalSettings') }}</span>
            </button>
          </div>

          <button type="button" @click="finishOnboarding" class="btn btn-primary btn-md w-full">
            {{ $t('onboarding.enterMailbox') }}
          </button>
        </section>
      </div>
    </div>
  </div>
</template>

<script setup>
import { translate as $t } from '@/i18n'
import { computed, ref, onMounted, onBeforeUnmount } from 'vue'
import { useRouter } from 'vue-router'
import { authAPI, domainAPI, mailboxAPI, settingsAPI } from '@/api'
import { useUserStore } from '@/stores/user'
import TelegramLoginButton from '@/components/TelegramLoginButton.vue'
import { resolveOnboardingStartStep, resolveStepAfterPassword } from '@/utils/onboarding'

const router = useRouter()
const userStore = useUserStore()
const isAdmin = computed(() => !!userStore.user?.isAdmin || !!userStore.user?.is_admin)
const userLevel = computed(() => Number(userStore.user?.level ?? 0))
const accountProvider = computed(() => String(userStore.user?.provider || 'local').trim().toLowerCase())
const canUsePasswordRecovery = computed(() => {
  if (userStore.user?.can_use_password_recovery !== undefined) {
    return userStore.user.can_use_password_recovery === true
  }
  return accountProvider.value === 'local'
})
const loaded = ref(false)
const currentStep = ref(0)
const stepLabels = [$t('onboarding.savePasswordStep'), $t('onboarding.bindEmailTitle'), $t('onboarding.createMailboxTitle'), $t('onboarding.notifyStep'), $t('common.done')]

const initialPassword = ref('')
const passwordCopied = ref(false)

const accountEmail = computed(() => String(userStore.user?.email || '').trim())
const boundEmail = computed(() => userStore.user?.email_verified === true ? accountEmail.value : '')
const pendingRecoveryEmail = computed(() => (
  accountEmail.value && userStore.user?.email_verified !== true ? accountEmail.value : ''
))
const bindEmailHintKey = computed(() => {
  if (boundEmail.value) return 'onboarding.verifiedEmailHint'
  if (pendingRecoveryEmail.value) return 'onboarding.pendingEmailHint'
  return 'onboarding.bindEmailHint'
})
const bindEmailStep = ref('input')
const bindEmailValue = ref(pendingRecoveryEmail.value)
const bindEmailCode = ref('')
const bindEmailPassword = ref('')
const bindEmailLoading = ref(false)
const bindEmailError = ref('')

const domains = ref([])
const selectedDomainId = ref('')
const mailboxPrefix = ref('')
const mailboxStatus = ref('idle')
const mailboxMessage = ref('')
const creatingMailbox = ref(false)
const createdMailbox = ref('')
let mailboxCheckTimeout = null
const reservedMailboxPrefixes = new Set([
  'abuse', 'admin', 'administrator', 'billing', 'contact', 'dmarc',
  'dmarc-report', 'dmarc-reports', 'help', 'hostmaster', 'mail',
  'mailer-daemon', 'no-reply', 'noreply', 'official', 'postmaster',
  'root', 'security', 'service', 'support', 'sysadmin', 'system',
  'webmaster', 'www'
])

// Filter by the domain's registration rules and the user's level (admins see all).
const availableDomains = computed(() => {
  if (isAdmin.value) return domains.value
  return domains.value.filter(
    (d) => d.allow_registration !== false && Number(d.min_level || 0) <= userLevel.value,
  )
})
const selectedDomain = computed(
  () =>
    availableDomains.value.find(
      (domain) => String(domain.id) === String(selectedDomainId.value),
    ) || null,
)
const selectedDomainName = computed(() =>
  String(selectedDomain.value?.domain || '').replace(/^@/, ''),
)
const mailboxAddressPreview = computed(() => {
  const prefix = String(mailboxPrefix.value || '').trim().toLowerCase()
  return prefix && selectedDomainName.value ? `${prefix}@${selectedDomainName.value}` : ''
})

const browserNotificationEnabled = ref(false)
const enablingNotification = ref(false)
const telegramConfigured = ref(false)
const telegramBound = ref(false)
const telegramUsername = ref('')
const notificationSettings = ref(null)

function applyNotificationSettings(data = {}) {
  notificationSettings.value = data
  browserNotificationEnabled.value = Boolean(data.webpushEnabled)
  telegramBound.value = Boolean(data.telegram_chat_id)
  telegramUsername.value = data.telegramAccount || data.telegram_chat_id || ''
  telegramConfigured.value = Boolean(data.telegramConfigured)
}

async function loadNotificationSettings() {
  const { data } = await settingsAPI.getNotifications()
  applyNotificationSettings(data || {})
}

function stepCircleClass(index) {
  if (index < currentStep.value) return 'bg-primary text-primary-foreground'
  if (index === currentStep.value) return 'bg-primary text-primary-foreground ring-4 ring-primary/20'
  return 'bg-muted text-muted-foreground'
}

onMounted(async () => {
  try {
    // Refresh the account flags before deciding whether the recovery-email
    // step applies. Old localStorage entries may predate email_verified.
    await userStore.fetchMe()
    if (!userStore.user) {
      await router.replace('/login')
      return
    }

    // The onboarding route can remain in browser history (or as a saved login
    // redirect). Always check the server before showing the creation flow so
    // an account that already owns or can access a mailbox is not asked to
    // create the same address again.
    try {
      const { data } = await mailboxAPI.list()
      const existingMailboxes = Array.isArray(data) ? data : (data?.items || [])
      if (existingMailboxes.length > 0) {
        await router.replace('/')
        return
      }
    } catch (e) {
      console.error('Failed to check existing mailboxes:', e)
      await router.replace('/')
      return
    }

    const storedPassword = sessionStorage.getItem('onboarding_password') || ''
    initialPassword.value = storedPassword
    bindEmailPassword.value = storedPassword
    sessionStorage.removeItem('onboarding_password')
    currentStep.value = resolveOnboardingStartStep({
      hasInitialPassword: Boolean(storedPassword),
      canUsePasswordRecovery: canUsePasswordRecovery.value,
      hasVerifiedRecoveryEmail: Boolean(boundEmail.value),
    })
    if (pendingRecoveryEmail.value) bindEmailValue.value = pendingRecoveryEmail.value

    try {
      const { data } = await domainAPI.list()
      domains.value = Array.isArray(data) ? data : []
      if (availableDomains.value.length > 0) {
        const defaultDomain = availableDomains.value.find((domain) => domain.is_default)
        selectedDomainId.value = (defaultDomain || availableDomains.value[0]).id
      }
    } catch (e) {
      console.error('Failed to load domains:', e)
    }

    try {
      await loadNotificationSettings()
    } catch (e) {
      console.error('Failed to load settings:', e)
    }
  } finally {
    loaded.value = true
  }
})

function copyPassword() {
  if (!initialPassword.value) return
  navigator.clipboard.writeText(initialPassword.value)
  passwordCopied.value = true
  setTimeout(() => {
    passwordCopied.value = false
  }, 2000)
}

function continueAfterPassword() {
  currentStep.value = resolveStepAfterPassword({
    canUsePasswordRecovery: canUsePasswordRecovery.value,
    hasVerifiedRecoveryEmail: Boolean(boundEmail.value),
  })
}

async function startBindEmail() {
  bindEmailError.value = ''
  bindEmailLoading.value = true
  try {
    await authAPI.bindEmail(bindEmailValue.value.trim(), {
      currentPassword: bindEmailPassword.value,
    })
    bindEmailStep.value = 'code'
  } catch (e) {
    bindEmailError.value = e?.response?.data?.error || e?.message || $t('onboarding.sendFailed')
  } finally {
    bindEmailLoading.value = false
  }
}

async function verifyBindEmail() {
  bindEmailError.value = ''
  bindEmailLoading.value = true
  try {
    await authAPI.verifyEmailBind(bindEmailValue.value.trim(), bindEmailCode.value.trim(), {
      currentPassword: bindEmailPassword.value,
    })
    await userStore.fetchMe()
    currentStep.value = 2
  } catch (e) {
    bindEmailError.value = e?.response?.data?.error || e?.message || $t('onboarding.verifyFailed')
  } finally {
    bindEmailLoading.value = false
  }
}

function skipBindEmail() {
  bindEmailError.value = ''
  currentStep.value = 2
}

function checkMailboxAvailable() {
  clearTimeout(mailboxCheckTimeout)
  mailboxStatus.value = 'checking'
  mailboxMessage.value = $t('mailboxes.checking')

  mailboxCheckTimeout = setTimeout(async () => {
    const prefix = mailboxPrefix.value.toLowerCase().trim()
    if (!prefix) {
      mailboxStatus.value = 'idle'
      mailboxMessage.value = ''
      return
    }

    const prefixRegex = /^[a-z0-9]([a-z0-9._-]*[a-z0-9])?$/
    if (!prefixRegex.test(prefix) || prefix.includes('..')) {
      mailboxStatus.value = 'unavailable'
      mailboxMessage.value = $t('onboarding.badPrefix')
      return
    }
    if (reservedMailboxPrefixes.has(prefix)) {
      mailboxStatus.value = 'unavailable'
      mailboxMessage.value = $t('onboarding.reservedPrefix')
      return
    }
    if (!selectedDomainName.value) {
      mailboxStatus.value = 'unavailable'
      mailboxMessage.value = $t('onboarding.noDomain')
      return
    }

    try {
      const { data } = await mailboxAPI.check(`${prefix}@${selectedDomainName.value}`)
      if (data.available) {
        mailboxStatus.value = 'available'
        mailboxMessage.value = $t('mailboxes.available')
      } else {
        mailboxStatus.value = 'unavailable'
        mailboxMessage.value = $t('mailboxes.taken')
      }
    } catch (e) {
      mailboxStatus.value = 'unavailable'
      mailboxMessage.value = e?.response?.data?.error || $t('onboarding.checkFailed')
    }
  }, 500)
}

async function createMailbox() {
  if (!mailboxPrefix.value || mailboxStatus.value !== 'available') return
  if (reservedMailboxPrefixes.has(String(mailboxPrefix.value || '').trim().toLowerCase())) {
    mailboxStatus.value = 'unavailable'
    mailboxMessage.value = $t('onboarding.reservedPrefix')
    return
  }

  creatingMailbox.value = true
  try {
    const fullAddress = mailboxAddressPreview.value
    const { data } = await mailboxAPI.create({
      local_part: mailboxPrefix.value.toLowerCase().trim(),
      domain_id: selectedDomainId.value,
    })
    createdMailbox.value = data.address || fullAddress
    currentStep.value = 3
  } catch (e) {
    alert(e?.response?.data?.error || e?.message || $t('onboarding.createFailed'))
  } finally {
    creatingMailbox.value = false
  }
}

async function enableBrowserNotification() {
  if (!('Notification' in window)) {
    alert($t('onboarding.noNotificationSupport'))
    return
  }

  enablingNotification.value = true
  try {
    if (await Notification.requestPermission() !== 'granted') {
      alert($t('onboarding.notificationPermission'))
      return
    }
    browserNotificationEnabled.value = true
    await settingsAPI.updateNotifications({
      ...(notificationSettings.value || {}),
      webpushEnabled: true,
    })
  } catch (e) {
    alert(e?.response?.data?.error || $t('onboarding.pushFailed'))
  } finally {
    enablingNotification.value = false
  }
}

async function handleTelegramBound() {
  await loadNotificationSettings()
}

function handleTelegramBindError(e) {
  alert(e?.response?.data?.error || e?.message || $t('auth.tgLinkFailed'))
}

function finishOnboarding() {
  router.push('/')
}

onBeforeUnmount(() => {
  clearTimeout(mailboxCheckTimeout)
})
</script>
