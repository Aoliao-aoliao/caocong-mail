<template>
  <div v-if="open" class="fixed inset-0 z-[100] flex items-end md:items-center justify-center bg-black/30 md:p-6 text-foreground" @mousedown.self="closeAndSaveDraft()">
    <div class="bg-card border border-border rounded-t-xl md:rounded-xl shadow-2xl w-full max-w-3xl h-[95vh] md:h-[90vh] flex flex-col overflow-hidden" @mousedown.stop>
      <div class="h-full md:border-l border-border bg-card flex flex-col overflow-hidden">
        <!-- Header -->
        <div class="border-b border-border p-3 flex items-center justify-between">
          <div class="flex items-center gap-2">
            <h3 class="font-semibold text-sm">{{ title }}</h3>
          </div>
          <button @click="closeAndSaveDraft()" class="p-2 hover:bg-accent rounded-md transition-colors" :title="$t('common.close')">
            <svg class="w-5 h-5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
              <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M6 18L18 6M6 6l12 12"></path>
            </svg>
          </button>
        </div>

        <!-- Body -->
        <div class="flex-1 min-h-0 overflow-y-auto p-3 md:p-4 space-y-2 md:space-y-3">
          <!-- From -->
          <div class="flex items-center gap-2 md:gap-3">
            <label class="text-xs md:text-sm text-muted-foreground w-12 md:w-16 flex-shrink-0">{{ $t('common.sender') }}</label>
            <div class="relative flex-1">
              <select v-model="form.mailbox_id" class="select flex-1 w-full text-sm">
                <option v-for="mb in mailboxes" :key="mb.id" :value="mb.id">{{ mb.address }}</option>
              </select>
            </div>
          </div>
          <div v-if="selectedMailboxSendBlocked" class="flex items-center gap-2 flex-wrap text-xs md:text-sm">
            <span class="w-12 md:w-16 flex-shrink-0"></span>
            <span class="inline-flex items-center gap-1.5 text-destructive">
              <svg class="w-3.5 h-3.5 flex-shrink-0" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2"><path stroke-linecap="round" stroke-linejoin="round" d="M12 9v2m0 4h.01M10.29 3.86L1.82 18a2 2 0 001.71 3h16.94a2 2 0 001.71-3L13.71 3.86a2 2 0 00-3.42 0z"></path></svg>
              {{ $t('compose.domainSendBlocked') }}
            </span>
            <button @click="openSendPermissionModal" type="button" class="text-xs px-2 py-1 bg-primary text-primary-foreground rounded hover:bg-primary/90 transition-colors">{{ $t('compose.requestTempSend') }}</button>
            <button @click="reloadMailboxesForSendPermission" type="button" class="text-xs px-2 py-1 border border-border rounded hover:bg-accent transition-colors">{{ $t('compose.refreshStatus') }}</button>
          </div>
          <div v-else-if="selectedMailboxSendAllowedUntil" class="flex items-center gap-2 flex-wrap text-xs md:text-sm text-green-600 dark:text-green-400">
            <span class="w-12 md:w-16 flex-shrink-0"></span>
            {{ $t('compose.tempSendUntil', { time: formatDateTime(selectedMailboxSendAllowedUntil) }) }}
          </div>

          <!-- Cannot-send inline warning (body area, only when attachments present) -->
          <div v-if="attachments.length > 0 && cannotSendReason" class="flex items-center gap-2 rounded-md border border-amber-500/20 bg-amber-500/10 px-3 py-2 text-xs text-amber-700 dark:text-amber-300">
            <svg class="h-3.5 w-3.5 flex-shrink-0" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2"><path stroke-linecap="round" stroke-linejoin="round" d="M13 16h-1v-4h-1m1-4h.01M21 12a9 9 0 11-18 0 9 9 0 0118 0z"></path></svg>
            <span class="break-all">{{ $t('compose.cannotSend', { reason: cannotSendReason }) }}</span>
          </div>

          <!-- To -->
          <div class="flex items-center gap-2 md:gap-3">
            <label class="text-xs md:text-sm text-muted-foreground w-12 md:w-16 flex-shrink-0">{{ $t('common.recipient') }}</label>
            <div class="relative flex-1">
              <input v-model="form.to" type="text" :placeholder="$t('compose.toPlaceholder')" class="input w-full pr-9" />
            </div>
          </div>

          <!-- Cc / Bcc -->
          <!-- Cc / Bcc -->
          <div class="flex items-center gap-2 md:gap-3" v-if="!showCc || !showBcc">
            <span class="w-12 md:w-16 flex-shrink-0"></span>
            <div class="flex gap-2">
              <button v-if="!showCc" @click="showCc = true" class="text-xs text-primary hover:underline"> {{ $t('compose.addCc') }} </button>
              <button v-if="!showBcc" @click="showBcc = true" class="text-xs text-primary hover:underline"> {{ $t('compose.addBcc') }} </button>
            </div>
          </div>

          <div v-if="showCc" class="flex items-center gap-2 md:gap-3">
            <label class="text-xs md:text-sm text-muted-foreground w-12 md:w-16 flex-shrink-0">{{ $t('common.cc') }}</label>
            <div class="relative flex-1">
              <input v-model="form.cc" type="text" :placeholder="$t('compose.ccPlaceholder')" autocomplete="off" class="input w-full pr-9" />
            </div>
          </div>

          <div v-if="showBcc" class="flex items-center gap-2 md:gap-3">
            <label class="text-xs md:text-sm text-muted-foreground w-12 md:w-16 flex-shrink-0">{{ $t('common.bcc') }}</label>
            <div class="relative flex-1">
              <input v-model="form.bcc" type="text" :placeholder="$t('compose.bccPlaceholder')" autocomplete="off" class="input w-full pr-9" />
            </div>
          </div>

          <!-- Subject -->
          <div class="flex items-center gap-2 md:gap-3">
            <label class="text-xs md:text-sm text-muted-foreground w-12 md:w-16 flex-shrink-0">{{ $t('common.subject') }}</label>
            <input v-model="form.subject" type="text" :placeholder="$t('compose.subjectPlaceholder')" class="input flex-1" />
          </div>

        <!-- Signatures & Templates -->
        <div class="flex items-center gap-2 md:gap-3">
          <span class="w-12 md:w-16 flex-shrink-0"></span>
          <button type="button" @click="showSignatures = !showSignatures" class="inline-flex items-center gap-1 text-xs text-muted-foreground hover:text-foreground transition-colors">
            <svg class="w-3.5 h-3.5 transition-transform" :class="{'rotate-90': showSignatures}" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M9 5l7 7-7 7"></path></svg>
            {{ $t('compose.signaturesAndTemplates') }}
            <span v-if="selectedSignatureItem" class="text-primary">· {{ selectedSignatureItem.name }}</span>
          </button>
        </div>

        <div v-show="showSignatures" class="space-y-4 pt-1 mb-2">
          <!-- Signatures -->
          <div class="flex items-start gap-2 md:gap-3">
            <label class="text-xs md:text-sm text-muted-foreground w-12 md:w-16 flex-shrink-0 pt-2">{{ $t('compose.signature') }}</label>
            <div class="flex-1 space-y-1.5">
              <div class="flex flex-wrap gap-2">
                <select v-model="selectedSignature" @change="onSignatureChange" class="select flex-1 min-w-0 text-sm">
                  <option value="">{{ $t('compose.noSignature') }}</option>
                  <option v-for="sig in signatures" :key="sig.id" :value="sig.id">
                    {{ sig.name }} · {{ signatureMailboxLabel(sig) }}
                  </option>
                </select>
                <button type="button" @click="insertSignature" :disabled="!selectedSignature" class="btn btn-outline btn-sm whitespace-nowrap">{{ $t('compose.insert') }}</button>
                <button type="button" @click="removeSignature" :disabled="!hasSignatureInContent" class="btn btn-outline btn-sm whitespace-nowrap">{{ $t('compose.remove') }}</button>
              </div>
              <div v-if="selectedSignatureItem" class="text-xs text-muted-foreground pl-0.5">
                {{ selectedSignatureItem.name }} · {{ signatureMailboxLabel(selectedSignatureItem) }}
              </div>
            </div>
          </div>

          <!-- Templates -->
          <div class="flex items-start gap-2 md:gap-3">
            <label class="text-xs md:text-sm text-muted-foreground w-12 md:w-16 flex-shrink-0 pt-2">{{ $t('compose.template') }}</label>
            <div class="flex-1 space-y-2">
              <div class="flex flex-wrap gap-2">
                <select v-model="selectedTemplate" class="select flex-1 min-w-0 text-sm">
                  <option value="">{{ $t('compose.selectTemplate') }}</option>
                  <option v-for="tpl in templates" :key="tpl.id" :value="tpl.id">{{ tpl.name }}</option>
                </select>
                <button type="button" @click="applyTemplate" :disabled="!selectedTemplate" class="btn btn-outline btn-sm whitespace-nowrap"> {{ $t('compose.load') }} </button>
                <button type="button" @click="deleteTemplate" :disabled="!selectedTemplate" class="btn btn-outline btn-sm whitespace-nowrap text-red-500 hover:text-red-600 hover:border-red-600"> {{ $t('common.delete') }} </button>
                <button type="button" @click="showSaveTemplateModal = true" class="btn btn-outline btn-sm whitespace-nowrap"> {{ $t('compose.saveAsTemplate') }} </button>
              </div>
            </div>
          </div>
        </div>

        <input type="file" ref="fileInput" @change="onFileSelected" class="hidden" accept="image/*" />

        <div class="border-t border-border my-2"></div>

        <!-- Editor Wrapper -->
        <div class="compose-editor-wrapper">
          <div class="rich-editor border border-input rounded-md bg-background overflow-hidden relative">
            
            <!-- Rich Text Editor Mode -->
            <div v-show="!isMarkdown">
              <div class="flex items-center flex-wrap gap-0.5 px-2 py-1.5 border-b border-border bg-muted/30">
                <button v-if="editor" @click="editor.chain().focus().toggleBold().run()" :class="{ 'bg-accent text-foreground': editor.isActive('bold') }" type="button" class="p-1.5 rounded transition-colors text-muted-foreground hover:text-foreground hover:bg-accent" :title="$t('compose.mdBoldTitle')"><svg class="w-4 h-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round"><path d="M6 4h8a4 4 0 0 1 4 4 4 4 0 0 1-4 4H6z"></path><path d="M6 12h9a4 4 0 0 1 4 4 4 4 0 0 1-4 4H6z"></path></svg></button>
                <button v-if="editor" @click="editor.chain().focus().toggleItalic().run()" :class="{ 'bg-accent text-foreground': editor.isActive('italic') }" type="button" class="p-1.5 rounded transition-colors text-muted-foreground hover:text-foreground hover:bg-accent" :title="$t('compose.mdItalicTitle')"><svg class="w-4 h-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><line x1="19" y1="4" x2="10" y2="4"></line><line x1="14" y1="20" x2="5" y2="20"></line><line x1="15" y1="4" x2="9" y2="20"></line></svg></button>
                <button v-if="editor" @click="editor.chain().focus().toggleUnderline().run()" :class="{ 'bg-accent text-foreground': editor.isActive('underline') }" type="button" class="p-1.5 rounded transition-colors text-muted-foreground hover:text-foreground hover:bg-accent" :title="$t('compose.mdUnderline')"><svg class="w-4 h-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M6 3v7a6 6 0 0 0 6 6 6 6 0 0 0 6-6V3"></path><line x1="4" y1="21" x2="20" y2="21"></line></svg></button>
                <button v-if="editor" @click="editor.chain().focus().toggleStrike().run()" :class="{ 'bg-accent text-foreground': editor.isActive('strike') }" type="button" class="p-1.5 rounded transition-colors text-muted-foreground hover:text-foreground hover:bg-accent" :title="$t('compose.mdStrikeTitle')"><svg class="w-4 h-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M16 4H9a3 3 0 0 0-3 3v0a3 3 0 0 0 3 3h6a3 3 0 0 1 0 6H8"></path><line x1="4" y1="12" x2="20" y2="12"></line></svg></button>
                <span class="w-px h-5 bg-border mx-1"></span>
                <select @change="onHeadingChange" :value="currentHeadingLevel" class="h-7 px-1.5 text-xs text-foreground border border-input bg-background rounded hover:bg-accent cursor-pointer focus:outline-none">
                  <option value="0">{{ $t('common.bodyText') }}</option>
                  <option value="1">{{ $t('compose.mdH1') }}</option>
                  <option value="2">{{ $t('compose.mdH2') }}</option>
                  <option value="3">{{ $t('compose.mdH3') }}</option>
                </select>
                <span class="w-px h-5 bg-border mx-1"></span>
                <button v-if="editor" @click="editor.chain().focus().toggleBulletList().run()" :class="{ 'bg-accent text-foreground': editor.isActive('bulletList') }" type="button" class="p-1.5 rounded transition-colors text-muted-foreground hover:text-foreground hover:bg-accent" :title="$t('compose.mdBulletList')"><svg class="w-4 h-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><line x1="8" y1="6" x2="21" y2="6"></line><line x1="8" y1="12" x2="21" y2="12"></line><line x1="8" y1="18" x2="21" y2="18"></line><circle cx="3" cy="6" r="1" fill="currentColor"></circle><circle cx="3" cy="12" r="1" fill="currentColor"></circle><circle cx="3" cy="18" r="1" fill="currentColor"></circle></svg></button>
                <button v-if="editor" @click="editor.chain().focus().toggleOrderedList().run()" :class="{ 'bg-accent text-foreground': editor.isActive('orderedList') }" type="button" class="p-1.5 rounded transition-colors text-muted-foreground hover:text-foreground hover:bg-accent" :title="$t('compose.mdOrderedList')"><svg class="w-4 h-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><line x1="10" y1="6" x2="21" y2="6"></line><line x1="10" y1="12" x2="21" y2="12"></line><line x1="10" y1="18" x2="21" y2="18"></line><text x="1" y="8" font-size="8" fill="currentColor" stroke="none">1</text><text x="1" y="14" font-size="8" fill="currentColor" stroke="none">2</text><text x="1" y="20" font-size="8" fill="currentColor" stroke="none">3</text></svg></button>
                <button v-if="editor" @click="editor.chain().focus().toggleBlockquote().run()" :class="{ 'bg-accent text-foreground': editor.isActive('blockquote') }" type="button" class="p-1.5 rounded transition-colors text-muted-foreground hover:text-foreground hover:bg-accent" :title="$t('compose.mdQuoteTitle')"><svg class="w-4 h-4" viewBox="0 0 24 24" fill="currentColor"><path d="M4.583 17.321C3.553 16.227 3 15 3 13.011c0-3.5 2.457-6.637 6.03-8.188l.893 1.378c-3.335 1.804-3.987 4.145-4.247 5.621.537-.278 1.24-.375 1.929-.311C9.591 11.69 11 13.181 11 15c0 1.933-1.567 3.5-3.5 3.5-1.244 0-2.432-.577-2.917-1.179zM14.583 17.321C13.553 16.227 13 15 13 13.011c0-3.5 2.457-6.637 6.03-8.188l.893 1.378c-3.335 1.804-3.987 4.145-4.247 5.621.537-.278 1.24-.375 1.929-.311C19.591 11.69 21 13.181 21 15c0 1.933-1.567 3.5-3.5 3.5-1.244 0-2.432-.577-2.917-1.179z"></path></svg></button>
                <button v-if="editor" @click="editor.chain().focus().toggleCodeBlock().run()" :class="{ 'bg-accent text-foreground': editor.isActive('codeBlock') }" type="button" class="p-1.5 rounded transition-colors text-muted-foreground hover:text-foreground hover:bg-accent" :title="$t('compose.mdCodeBlock')"><svg class="w-4 h-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><polyline points="16 18 22 12 16 6"></polyline><polyline points="8 6 2 12 8 18"></polyline></svg></button>
                <span class="w-px h-5 bg-border mx-1"></span>
                <button v-if="editor" @click="setLink" :class="{ 'bg-accent text-foreground': editor.isActive('link') }" type="button" class="p-1.5 rounded transition-colors text-muted-foreground hover:text-foreground hover:bg-accent" :title="$t('compose.mdLinkTitle')"><svg class="w-4 h-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71"></path><path d="M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71"></path></svg></button>
                <button v-if="editor" @click="triggerImageUpload" :class="{ 'bg-accent text-foreground': editor.isActive('image') }" type="button" class="p-1.5 rounded transition-colors text-muted-foreground hover:text-foreground hover:bg-accent" :title="$t('compose.mdInsertImage')"><svg class="w-4 h-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="3" width="18" height="18" rx="2" ry="2"></rect><circle cx="8.5" cy="8.5" r="1.5"></circle><polyline points="21 15 16 10 5 21"></polyline></svg></button>
                <button v-if="editor" @click="editor.chain().focus().setHorizontalRule().run()" type="button" class="p-1.5 rounded transition-colors text-muted-foreground hover:text-foreground hover:bg-accent" :title="$t('compose.mdDivider')"><svg class="w-4 h-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><line x1="2" y1="12" x2="22" y2="12"></line></svg></button>
                <div class="flex-1"></div>
                <button type="button" @click="isMarkdown = true" class="flex items-center gap-1 px-2 py-1 text-xs rounded transition-colors bg-primary text-primary-foreground shadow-sm hover:!bg-primary/90" :title="$t('compose.toMarkdown')"><svg class="w-3.5 h-3.5" viewBox="0 0 24 24" fill="currentColor"><path d="M3 3h18v18H3V3zm2.5 12.5v-7l3.5 4.5 3.5-4.5v7h2.5V8.5h-2.5l-3.5 4.5-3.5-4.5H3v7h2.5z"></path></svg> {{ $t('compose.markdownMode') }}</button>
              </div>
              <div class="prose prose-sm max-w-none dark:prose-invert editor-area relative">
                <editor-content :editor="editor" class="min-h-[200px] outline-none p-3 cursor-text" spellcheck="false" @click.self="editor && editor.commands.focus('end')" />
              </div>
            </div>

            <!-- Markdown Editor Mode -->
            <div v-show="isMarkdown">
              <div class="flex items-center gap-0.5 px-2 py-1 border-b border-border bg-muted/20">
                <button type="button" @click="insertMarkdownBold" class="p-1.5 rounded hover:bg-accent text-muted-foreground hover:text-foreground transition-colors" :title="$t('compose.mdBoldTitle')"><svg class="w-3.5 h-3.5" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"><path d="M6 4h8a4 4 0 0 1 4 4 4 4 0 0 1-4 4H6z"></path><path d="M6 12h9a4 4 0 0 1 4 4 4 4 0 0 1-4 4H6z"></path></svg></button>
                <button type="button" @click="insertMarkdownItalic" class="p-1.5 rounded hover:bg-accent text-muted-foreground hover:text-foreground transition-colors" :title="$t('compose.mdItalicTitle')"><svg class="w-3.5 h-3.5" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><line x1="19" y1="4" x2="10" y2="4"></line><line x1="14" y1="20" x2="5" y2="20"></line><line x1="15" y1="4" x2="9" y2="20"></line></svg></button>
                <button type="button" @click="insertMarkdownStrike" class="p-1.5 rounded hover:bg-accent text-muted-foreground hover:text-foreground transition-colors" :title="$t('compose.mdStrikeTitle')"><svg class="w-3.5 h-3.5" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M16 4H9a3 3 0 0 0-3 3v0a3 3 0 0 0 3 3h6a3 3 0 0 1 0 6H8"></path><line x1="4" y1="12" x2="20" y2="12"></line></svg></button>
                <span class="w-px h-4 bg-border mx-1"></span>
                <button type="button" @click="insertMarkdownH" class="p-1.5 rounded hover:bg-accent text-muted-foreground hover:text-foreground transition-colors" :title="$t('compose.mdHeadingTitle')"><svg class="w-3.5 h-3.5" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M4 12h16M4 6h8"></path></svg></button>
                <button type="button" @click="insertMarkdownList" class="p-1.5 rounded hover:bg-accent text-muted-foreground hover:text-foreground transition-colors" :title="$t('compose.mdBulletList')"><svg class="w-3.5 h-3.5" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><line x1="8" y1="6" x2="21" y2="6"></line><line x1="8" y1="12" x2="21" y2="12"></line><line x1="8" y1="18" x2="21" y2="18"></line><circle cx="3" cy="6" r="1" fill="currentColor"></circle><circle cx="3" cy="12" r="1" fill="currentColor"></circle><circle cx="3" cy="18" r="1" fill="currentColor"></circle></svg></button>
                <button type="button" @click="insertMarkdownQuote" class="p-1.5 rounded hover:bg-accent text-muted-foreground hover:text-foreground transition-colors" :title="$t('compose.mdQuoteTitle')"><svg class="w-3.5 h-3.5" viewBox="0 0 24 24" fill="currentColor"><path d="M4.583 17.321C3.553 16.227 3 15 3 13.011c0-3.5 2.457-6.637 6.03-8.188l.893 1.378c-3.335 1.804-3.987 4.145-4.247 5.621.537-.278 1.24-.375 1.929-.311C9.591 11.69 11 13.181 11 15c0 1.933-1.567 3.5-3.5 3.5-1.244 0-2.432-.577-2.917-1.179zM14.583 17.321C13.553 16.227 13 15 13 13.011c0-3.5 2.457-6.637 6.03-8.188l.893 1.378c-3.335 1.804-3.987 4.145-4.247 5.621.537-.278 1.24-.375 1.929-.311C19.591 11.69 21 13.181 21 15c0 1.933-1.567 3.5-3.5 3.5-1.244 0-2.432-.577-2.917-1.179z"></path></svg></button>
                <button type="button" @click="insertMarkdownCode" class="p-1.5 rounded hover:bg-accent text-muted-foreground hover:text-foreground transition-colors" :title="$t('compose.mdCodeTitle')"><svg class="w-3.5 h-3.5" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="16 18 22 12 16 6"></polyline><polyline points="8 6 2 12 8 18"></polyline></svg></button>
                <button type="button" @click="insertMarkdownLink" class="p-1.5 rounded hover:bg-accent text-muted-foreground hover:text-foreground transition-colors" :title="$t('compose.mdLinkTitle')"><svg class="w-3.5 h-3.5" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71"></path><path d="M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71"></path></svg></button>
                <button type="button" @click="insertMarkdownImage" class="p-1.5 rounded hover:bg-accent text-muted-foreground hover:text-foreground transition-colors" :title="$t('compose.mdImageTitle')"><svg class="w-3.5 h-3.5" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="3" y="3" width="18" height="18" rx="2" ry="2"></rect><circle cx="8.5" cy="8.5" r="1.5"></circle><polyline points="21 15 16 10 5 21"></polyline></svg></button>
                <button type="button" @click="insertMarkdownHr" class="p-1.5 rounded hover:bg-accent text-muted-foreground hover:text-foreground transition-colors" :title="$t('compose.mdDivider')"><svg class="w-3.5 h-3.5" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><line x1="2" y1="12" x2="22" y2="12"></line></svg></button>
                <div class="flex-1"></div>
                <button type="button" @click="isMarkdown = false" class="flex items-center gap-1 px-2 py-1 text-xs rounded transition-colors bg-primary text-primary-foreground shadow-sm hover:!bg-primary/90 mr-2" :title="$t('compose.toRichText')"><svg class="w-3.5 h-3.5" viewBox="0 0 24 24" fill="currentColor"><path d="M3 3h18v18H3V3zm2.5 12.5v-7l3.5 4.5 3.5-4.5v7h2.5V8.5h-2.5l-3.5 4.5-3.5-4.5H3v7h2.5z"></path></svg> {{ $t('compose.markdownMode') }}</button>
                <div class="flex items-center bg-muted rounded-md p-0.5">
                  <button @click="mdView = 'edit'" :class="mdView === 'edit' ? 'bg-background shadow-sm text-foreground' : 'text-muted-foreground hover:text-foreground'" type="button" class="px-2 py-0.5 text-[11px] rounded transition-colors"> {{ $t('common.edit') }} </button>
                  <button @click="mdView = 'split'" :class="mdView === 'split' ? 'bg-background shadow-sm text-foreground' : 'text-muted-foreground hover:text-foreground'" type="button" class="px-2 py-0.5 text-[11px] rounded transition-colors"> {{ $t('compose.splitView') }} </button>
                  <button @click="mdView = 'preview'" :class="mdView === 'preview' ? 'bg-background shadow-sm text-foreground' : 'text-muted-foreground hover:text-foreground'" type="button" class="px-2 py-0.5 text-[11px] rounded transition-colors"> {{ $t('common.preview') }} </button>
                </div>
              </div>
              <div class="flex min-h-[200px]">
                <textarea v-show="mdView === 'edit' || mdView === 'split'" v-model="form.body_text" class="w-full bg-background text-foreground text-sm font-mono leading-relaxed resize-none focus:outline-none p-3 placeholder:text-muted-foreground" :class="mdView === 'split' ? 'w-1/2 border-r border-border' : ''" :placeholder="$t('compose.markdownPlaceholder')"></textarea>
                <div v-show="mdView === 'preview' || mdView === 'split'" class="prose prose-sm max-w-none dark:prose-invert p-3 overflow-auto" :class="mdView === 'split' ? 'w-1/2 bg-muted/10' : 'w-full'" style="min-height: 200px" v-html="markdownPreviewHTML"></div>
              </div>
            </div>

          </div>
        </div>
      </div>

      <!-- Attachment List -->
      <div v-if="attachments.length > 0" class="border-t border-border px-4 py-3 bg-card" style="box-shadow: inset 0 2px 4px -2px rgba(0,0,0,0.05)">
        <div class="flex flex-wrap items-center gap-2 mb-2">
          <div class="text-xs text-muted-foreground">{{ $t('compose.attachmentsCount', { n: attachments.length }) }}</div>
          <div v-if="attachmentRetentionDays > 0" class="inline-flex items-center gap-1 rounded-md border border-amber-500/25 bg-amber-500/10 px-2 py-1 text-[11px] text-amber-700 dark:text-amber-300">
            <svg class="h-3 w-3 flex-shrink-0" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2"><path stroke-linecap="round" stroke-linejoin="round" d="M12 9v4m0 4h.01M10.29 3.86L1.82 18a2 2 0 001.71 3h16.94a2 2 0 001.71-3L13.71 3.86a2 2 0 00-3.42 0z"></path></svg>
            <span>{{ $t('compose.attachmentRetention', { days: attachmentRetentionDays }) }}</span>
          </div>
        </div>
        <div class="flex flex-wrap gap-2">
          <div v-for="(att, index) in attachments" :key="index"
            @click="openAttachPreview(att)"
            class="flex items-center gap-2 bg-[#1c2128] border border-[#30363d] px-2.5 py-1.5 rounded-md text-xs group relative overflow-hidden"
            :class="[att.progress < 100 && att.progress !== undefined ? 'opacity-80' : '', att.contentType?.startsWith('image/') && att.id ? 'cursor-pointer hover:border-primary/50' : '']">
            <svg v-if="!att.contentType?.startsWith('image/')" class="w-3.5 h-3.5 text-muted-foreground shrink-0" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M15.172 7l-6.586 6.586a2 2 0 102.828 2.828l6.414-6.586a4 4 0 00-5.656-5.656l-6.415 6.585a6 6 0 108.486 8.486L20.5 13"></path></svg>
            <svg v-else class="w-3.5 h-3.5 text-violet-400 shrink-0" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2"><rect x="3" y="3" width="18" height="18" rx="2" ry="2"/><circle cx="8.5" cy="8.5" r="1.5"/><polyline points="21 15 16 10 5 21"/></svg>
            <span class="truncate max-w-[150px] text-zinc-300 font-medium">{{ att.filename }}</span>
            <span class="text-muted-foreground shrink-0">{{ formatSize(att.size) }}</span>
            
            <button v-if="att.progress >= 100 || att.progress === undefined" @click.stop="removeAttachment(index)" type="button" class="ml-1 opacity-0 group-hover:opacity-100 hover:text-destructive transition-opacity" :title="$t('common.delete')">
              <svg class="w-3.5 h-3.5" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2"><path stroke-linecap="round" stroke-linejoin="round" d="M6 18L18 6M6 6l12 12"></path></svg>
            </button>

            <!-- Upload Progress Bar Overlay -->
            <div v-if="att.progress !== undefined && att.progress < 100" class="absolute bottom-0 left-0 h-0.5 bg-primary/50 transition-all duration-300" :style="{ width: att.progress + '%' }"></div>
          </div>
        </div>
      </div>

      <!-- Footer -->
      <div class="border-t border-border p-3 space-y-2 bg-card">
        <div class="flex items-center gap-2">
          <button @click="handleSendClick" :disabled="sending" class="flex-1 h-9 text-sm bg-primary text-primary-foreground rounded-md hover:opacity-90 transition-opacity flex items-center justify-center gap-1.5 disabled:opacity-70 disabled:cursor-wait">
            <svg v-if="sending" class="w-4 h-4 flex-shrink-0 animate-spin" fill="none" viewBox="0 0 24 24"><circle class="opacity-25" cx="12" cy="12" r="10" stroke="currentColor" stroke-width="4"></circle><path class="opacity-75" fill="currentColor" d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4z"></path></svg>
            <svg v-else class="w-4 h-4 flex-shrink-0" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M12 19l9 2-9-18-9 18 9-2zm0 0v-8"></path></svg>
            {{ sending ? $t('compose.sending') : $t('compose.send') }}
          </button>
          <button type="button" class="flex-1 h-9 text-sm border border-border rounded-md hover:bg-accent transition-colors disabled:opacity-50 disabled:cursor-not-allowed">{{ $t('compose.scheduleSend') }}</button>
          <div class="flex items-center gap-1">
            <button @click="triggerAttachment" type="button" class="h-9 w-9 flex items-center justify-center rounded-md hover:bg-accent text-muted-foreground hover:text-foreground transition-colors flex-shrink-0" :title="$t('compose.addAttachment')">
              <svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M21.44 11.05l-9.19 9.19a6 6 0 0 1-8.49-8.49l9.19-9.19a4 4 0 0 1 5.66 5.66l-9.2 9.19a2 2 0 0 1-2.83-2.83l8.49-8.48"></path></svg>
            </button>
            <button @click="handlePreviewClick" type="button" class="h-9 w-9 flex items-center justify-center rounded-md hover:bg-accent text-muted-foreground hover:text-foreground transition-colors flex-shrink-0" :title="$t('common.preview')">
              <svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M1 12s4-8 11-8 11 8 11 8-4 8-11 8-11-8-11-8z"></path><circle cx="12" cy="12" r="3"></circle></svg>
            </button>
            <button @click="handleClearDraft" class="h-9 w-9 flex items-center justify-center rounded-md text-muted-foreground hover:text-destructive hover:bg-accent transition-colors flex-shrink-0" :title="$t('compose.clearDraft')">
              <svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M3 6h18M8 6V4h8v2M19 6l-1 14a2 2 0 01-2 2H8a2 2 0 01-2-2L5 6"/><path d="M10 11v6M14 11v6"/></svg>
            </button>
            <button @click="closeAndSaveDraft()" class="h-9 w-9 flex items-center justify-center rounded-md border border-border text-muted-foreground hover:text-foreground hover:bg-accent transition-colors flex-shrink-0" :title="$t('common.cancel')">
              <svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M6 18L18 6M6 6l12 12"/></svg>
            </button>
          </div>
        </div>
        <!-- 持久警告横幅：收件人为空或格式无效时显示（与原站一致，位于底部按钮行之下） -->
        <div v-if="cannotSendReason" class="flex items-center gap-2 rounded-md border border-amber-500/20 bg-amber-500/10 px-3 py-2 text-xs text-amber-700 dark:text-amber-300">
          <svg class="h-3.5 w-3.5 flex-shrink-0" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2"><path stroke-linecap="round" stroke-linejoin="round" d="M13 16h-1v-4h-1m1-4h.01M21 12a9 9 0 11-18 0 9 9 0 0118 0z"></path></svg>
          <span class="break-all">{{ $t('compose.cannotSend', { reason: cannotSendReason }) }}</span>
        </div>
      </div>
      
    </div>
  </div>

  <!-- Preview Modal -->
  <div v-if="showPreview" class="fixed inset-0 z-[110] flex items-center justify-center bg-black/40 text-foreground" @mousedown.self="showPreview = false">
    <div class="bg-card rounded-lg border border-border shadow-xl w-full max-w-2xl max-h-[85vh] flex flex-col m-4 overflow-hidden" @mousedown.stop>
      <div class="flex items-center justify-between p-4 border-b border-border">
        <h3 class="font-semibold">{{ $t('compose.previewTitle') }}</h3>
        <button @click="showPreview = false" class="p-1 hover:bg-accent rounded transition-colors"><svg class="w-5 h-5" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M6 18L18 6M6 6l12 12"></path></svg></button>
      </div>
      <div class="flex-1 min-h-0 overflow-y-auto p-4 space-y-3">
        <div class="rounded-md border border-primary/20 bg-primary/5 px-3 py-2 text-xs text-muted-foreground"> {{ $t('compose.previewHint') }} </div>
        <div class="text-sm space-y-1">
          <div><span class="text-muted-foreground w-14 inline-block">{{ $t('common.sender') }}</span> {{ currentMailboxAddress }}</div>
          <div><span class="text-muted-foreground w-14 inline-block">{{ $t('common.recipient') }}</span> {{ form.to }}</div>
          <div v-if="form.cc"><span class="text-muted-foreground w-14 inline-block">{{ $t('common.cc') }}</span> {{ form.cc }}</div>
          <div v-if="form.bcc"><span class="text-muted-foreground w-14 inline-block">{{ $t('common.bcc') }}</span> {{ form.bcc }}</div>
          <div><span class="text-muted-foreground w-14 inline-block">{{ $t('common.subject') }}</span> <strong>{{ form.subject }}</strong></div>
        </div>
        <div class="border-t border-border"></div>
        <div class="prose prose-sm max-w-none dark:prose-invert preview-content overflow-x-auto" v-html="previewHTML"></div>
        <!-- Attachments in preview -->
        <div v-if="attachments.length > 0" class="border-t border-border pt-3">
          <div class="flex flex-wrap items-center gap-2 mb-2">
            <div class="text-xs text-muted-foreground">{{ $t('compose.attachmentsCount', { n: attachments.length }) }}</div>
            <div v-if="attachmentRetentionDays > 0" class="inline-flex items-center gap-1 rounded-md border border-amber-500/25 bg-amber-500/10 px-2 py-1 text-[11px] text-amber-700 dark:text-amber-300">
              <svg class="h-3 w-3 flex-shrink-0" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2"><path stroke-linecap="round" stroke-linejoin="round" d="M12 9v4m0 4h.01M10.29 3.86L1.82 18a2 2 0 001.71 3h16.94a2 2 0 001.71-3L13.71 3.86a2 2 0 00-3.42 0z"></path></svg>
              <span>{{ $t('compose.attachmentRetention', { days: attachmentRetentionDays }) }}</span>
            </div>
          </div>
          <div v-for="att in attachments" :key="att.id || att.filename" class="flex items-center gap-2 text-sm py-1">
            <svg class="w-4 h-4 text-muted-foreground" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2"><path d="M21.44 11.05l-9.19 9.19a6 6 0 0 1-8.49-8.49l9.19-9.19a4 4 0 0 1 5.66 5.66l-9.2 9.19a2 2 0 0 1-2.83-2.83l8.49-8.48"></path></svg>
            <span>{{ att.filename }}</span>
            <span class="text-xs text-muted-foreground">({{ formatSize(att.size) }})</span>
          </div>
        </div>
      </div>
      <div class="flex items-center justify-between gap-3 p-4 border-t border-border">
        <div class="ml-auto flex items-center gap-3">
          <button @click="showPreview = false" class="px-4 py-2 text-sm border border-border rounded-md hover:bg-accent transition-colors">{{ $t('compose.backToEditing') }}</button>
          <button @click="confirmSend" :disabled="sending" class="px-5 py-2 text-sm bg-primary text-primary-foreground rounded-md hover:opacity-90 transition-opacity disabled:opacity-50">
            {{ sending ? $t('compose.sendingEllipsis') : $t('compose.confirmSend') }}
          </button>
        </div>
      </div>
    </div>
  </div>

  <!-- Hidden Attachment Input -->
  <input type="file" ref="attachmentInput" multiple class="hidden" @change="handleAttachmentFileChange" />
  
  <!-- Attachment Image Preview Modal -->
  <div v-if="previewAttach" class="fixed inset-0 z-[150] flex items-center justify-center bg-black/80 backdrop-blur-sm" @mousedown.self="closeAttachPreview">
    <div class="relative z-10 flex flex-col max-w-[92vw] max-h-[92vh] w-full sm:max-w-5xl" @mousedown.stop>
      <div class="flex items-center justify-between px-4 py-3 bg-background/90 dark:bg-card/90 backdrop-blur rounded-t-xl border-b border-border">
        <div class="flex items-center gap-3 min-w-0">
          <span class="text-sm font-medium truncate">{{ previewAttach.filename }}</span>
          <span class="text-xs text-muted-foreground flex-shrink-0">{{ formatSize(previewAttach.size) }}</span>
        </div>
        <div class="flex items-center gap-1 flex-shrink-0">
          <button @click="previewAttachScale = Math.max(0.25, previewAttachScale - 0.25)" type="button" class="p-1.5 rounded-md hover:bg-accent text-muted-foreground" :title="$t('compose.zoomOut')">
            <svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2"><path stroke-linecap="round" d="M21 21l-4.35-4.35M11 19a8 8 0 100-16 8 8 0 000 16zM8 11h6"></path></svg>
          </button>
          <span class="text-xs text-muted-foreground w-12 text-center">{{ Math.round(previewAttachScale * 100) }}%</span>
          <button @click="previewAttachScale = Math.min(5, previewAttachScale + 0.25)" type="button" class="p-1.5 rounded-md hover:bg-accent text-muted-foreground" :title="$t('compose.zoomIn')">
            <svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2"><path stroke-linecap="round" d="M21 21l-4.35-4.35M11 19a8 8 0 100-16 8 8 0 000 16zM11 8v6M8 11h6"></path></svg>
          </button>
          <button @click="previewAttachScale = 1" type="button" class="p-1.5 rounded-md hover:bg-accent text-muted-foreground" :title="$t('common.reset')">
            <svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2"><path stroke-linecap="round" stroke-linejoin="round" d="M4 8V4m0 0h4M4 4l5 5m11-1V4m0 0h-4m4 0l-5 5M4 16v4m0 0h4m-4 0l-5-5m11 5v-4m0 4h-4m4 0l-5-5"></path></svg>
          </button>
          <div class="w-px h-4 bg-border mx-1"></div>
          <button @click="closeAttachPreview" type="button" class="p-1.5 rounded-md hover:bg-accent text-muted-foreground" :title="$t('compose.closeEsc')">
            <svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2"><path stroke-linecap="round" stroke-linejoin="round" d="M6 18L18 6M6 6l12 12"></path></svg>
          </button>
        </div>
      </div>
      <div class="flex-1 overflow-auto bg-background/95 dark:bg-card/95 backdrop-blur rounded-b-xl min-h-0">
        <div class="flex items-center justify-center p-4 min-h-[200px] h-[75vh] w-full overflow-hidden">
          <img :src="previewAttach.src" :alt="previewAttach.filename" class="max-w-full max-h-full object-contain select-none" draggable="false" :style="{ transform: `scale(${previewAttachScale})`, transformOrigin: 'center center', transition: 'transform 0.15s' }" />
        </div>
      </div>
    </div>
  </div>

  <!-- Save Template Modal -->
  <div v-if="showSaveTemplateModal" class="fixed inset-0 z-[130] flex items-center justify-center bg-black/40 text-foreground" @mousedown.self="showSaveTemplateModal = false">
    <div class="bg-card rounded-lg shadow-xl w-full max-w-md mx-4 border border-border" @mousedown.stop>
      <div class="flex items-center justify-between px-4 py-3 border-b border-border">
        <h3 class="text-sm font-semibold">{{ $t('compose.saveAsTemplate') }}</h3>
        <button @click="showSaveTemplateModal = false" class="p-1 hover:bg-accent rounded transition-colors text-muted-foreground"><svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2"><path stroke-linecap="round" stroke-linejoin="round" d="M6 18L18 6M6 6l12 12"></path></svg></button>
      </div>
      <div class="p-4 space-y-4">
        <div>
          <label class="block text-sm font-medium mb-1">{{ $t('compose.templateName') }}</label>
          <input v-model="newTemplateName" @keyup.enter="saveTemplate" type="text" class="w-full px-3 py-2 border border-border rounded-md bg-background text-sm focus:outline-none focus:ring-2 focus:ring-primary/50" :placeholder="$t('compose.templateNamePlaceholder')" maxlength="100">
        </div>
        <div class="text-xs text-muted-foreground space-y-1">
          <p>{{ $t('compose.saveTemplateHint') }}</p>
          <p class="truncate">{{ $t('compose.subjectLine', { subject: form.subject || $t('common.noSubjectFw') }) }}</p>
        </div>
      </div>
      <div class="flex justify-end gap-2 px-4 py-3 border-t border-border">
        <button @click="showSaveTemplateModal = false" class="text-sm px-3 py-1.5 rounded-md border border-border hover:bg-accent transition-colors">{{ $t('common.cancel') }}</button>
        <button @click="saveTemplate" :disabled="!newTemplateName.trim()" class="text-sm px-3 py-1.5 rounded-md bg-primary text-primary-foreground hover:bg-primary/90 transition-colors disabled:opacity-50">{{ $t('common.save') }}</button>
      </div>
    </div>
  </div>

  </div>

  <!-- Temporary Send Permission Modal -->
  <div v-if="showSendPermissionModal" class="fixed inset-0 z-[160] flex items-center justify-center bg-black/40 text-foreground" @mousedown.self="showSendPermissionModal = false">
    <div class="bg-card rounded-lg shadow-xl w-full max-w-md mx-4 border border-border" @mousedown.stop>
      <div class="flex items-center justify-between px-4 py-3 border-b border-border">
        <h3 class="text-sm font-semibold">{{ $t('compose.requestTempSend') }}</h3>
        <button @click="showSendPermissionModal = false" class="p-1 hover:bg-accent rounded transition-colors text-muted-foreground"><svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24" stroke-width="2"><path stroke-linecap="round" stroke-linejoin="round" d="M6 18L18 6M6 6l12 12"></path></svg></button>
      </div>
      <div class="p-4 space-y-4">
        <div>
          <label class="block text-sm font-medium mb-1">{{ $t('compose.mailboxField') }}</label>
          <div class="text-sm text-muted-foreground">{{ currentMailboxAddress }}</div>
        </div>
        <div>
          <label class="block text-sm font-medium mb-1">{{ $t('compose.requestReason') }}</label>
          <textarea v-model="sendPermissionForm.reason" rows="3" maxlength="500" class="w-full px-3 py-2 border border-border rounded-md bg-background text-sm resize-none focus:outline-none focus:ring-2 focus:ring-primary/50" :placeholder="$t('compose.reasonPlaceholder')"></textarea>
        </div>
        <div>
          <label class="block text-sm font-medium mb-1">{{ $t('compose.requestDuration') }}</label>
          <div class="flex flex-wrap gap-2">
            <button v-for="option in sendPermissionDurations" :key="option.hours" @click="selectSendPermissionDuration(option.hours)" type="button" class="text-xs px-3 py-1.5 rounded-md border transition-colors" :class="sendPermissionForm.duration_hours === option.hours ? 'bg-primary text-primary-foreground border-primary' : 'bg-background border-border hover:bg-accent'">
              {{ option.label }}
            </button>
            <button @click="sendPermissionCustom = true" type="button" class="text-xs px-3 py-1.5 rounded-md border transition-colors" :class="sendPermissionCustom ? 'bg-primary text-primary-foreground border-primary' : 'bg-background border-border hover:bg-accent'">{{ $t('common.custom') }}</button>
          </div>
          <div v-if="sendPermissionCustom" class="mt-2 flex items-center gap-2">
            <input v-model.number="sendPermissionForm.duration_hours" type="number" min="1" max="168" class="input text-sm flex-1" :placeholder="$t('compose.durationPlaceholder')">
            <span class="text-xs text-muted-foreground">{{ $t('compose.hours') }}</span>
          </div>
          <div class="text-xs text-muted-foreground mt-1.5">{{ $t('compose.ptrHint') }}</div>
        </div>
      </div>
      <div class="flex justify-end gap-2 px-4 py-3 border-t border-border">
        <button @click="showSendPermissionModal = false" type="button" class="text-sm px-3 py-1.5 rounded-md border border-border hover:bg-accent transition-colors">{{ $t('common.cancel') }}</button>
        <button @click="submitSendPermissionRequest" :disabled="sendingPermissionRequest" type="button" class="text-sm px-3 py-1.5 rounded-md bg-primary text-primary-foreground hover:bg-primary/90 transition-colors disabled:opacity-50">
          {{ sendingPermissionRequest ? $t('common.submitting') : $t('compose.submitRequest') }}
        </button>
      </div>
    </div>
  </div>
</template>

<script setup>
import { translate as $t, dateLocale } from '@/i18n'
import { ref, shallowRef, computed, watch, nextTick, onMounted, onBeforeUnmount, inject } from 'vue'
import { api, mailAPI, sendPermissionAPI, settingsAPI } from '@/api'
import { useUIStore } from '@/stores/ui'
import { useRouter } from 'vue-router'
import { Editor, EditorContent } from '@tiptap/vue-3'
import StarterKit from '@tiptap/starter-kit'
import Underline from '@tiptap/extension-underline'
import Link from '@tiptap/extension-link'
import { TextStyle } from '@tiptap/extension-text-style'
import { Color } from '@tiptap/extension-color'
import Image from '@tiptap/extension-image'
import Placeholder from '@tiptap/extension-placeholder'
import DOMPurify from 'dompurify'
import { marked } from 'marked'

const props = defineProps({ modelValue: Boolean })
const emit = defineEmits(['close'])
const ui = useUIStore()
const router = useRouter()
const currentFolder = inject('currentFolder', null)
const activeTagId = inject('activeTagId', null)
const currentMailbox = inject('currentMailbox', null)

const open = ref(true)

// 刷新后从 localStorage 恢复草稿状态（Pinia 内存会被清空）
if (!ui.composeGlobalState && !ui.composeDraft && !ui.composeReply && !ui.composeForward) {
  const saved = localStorage.getItem('compose_draft_state')
  if (saved) {
    try { ui.composeGlobalState = JSON.parse(saved) } catch {}
  }
}

const isRestore = !!((!ui.composeDraft && !ui.composeReply && !ui.composeForward && ui.composeGlobalState))
const _gs = isRestore ? ui.composeGlobalState : null  // safe shorthand, null when not restoring
const isDraftEdit = !!ui.composeDraft
const isForward = !!ui.composeForward
const initialMail = ui.composeReply || ui.composeForward || null
// Parent mail id for threading — only set when this is a reply (not forward).
const replySourceId = ui.composeReply?.id || ''
// A reply/forward goes out from the mailbox that received the mail, not from
// whichever mailbox happens to be first in the user's list.
const sourceMailboxId = initialMail?.mailboxId || initialMail?.mailbox_id || ''
const draftId = ref(ui.composeDraft?.id || (_gs?.draftId || null))
const isSavingDraft = ref(false)

// DEBUG: log mount state — remove after bug is confirmed fixed

function syncEditorState(editorInstance = editor.value) {
  if (isMarkdown.value || !editorInstance) return
  form.value.body_text = editorInstance.getText() || ''
}

async function closeAndSaveDraft() {
  if (closing.value) return
  closing.value = true

  const capturedForm = { ...form.value }
  const capturedMailboxId = form.value.mailbox_id || currentMailbox?.value?.id || (mailboxes.value[0]?.id ?? '')
  const capturedBodyHTML = isMarkdown.value
    ? renderMarkdownHTML(form.value.body_text)
    : sanitizeComposeHTML(editor.value?.getHTML() || '')
  const capturedDraftId = draftId.value
  const savedAttachments = [...attachments.value]
  const capturedBodyText = isMarkdown.value
    ? (capturedForm.body_text || '')
    : (editor.value?.getText() || '')
  capturedForm.body_text = capturedBodyText
  form.value.body_text = capturedBodyText
  const hasContent = !!(
    capturedForm.to ||
    capturedForm.cc ||
    capturedForm.bcc ||
    capturedForm.subject ||
    capturedBodyText.trim() ||
    savedAttachments.length > 0
  )
  const shouldPersistDraft = hasContent || !!capturedDraftId

  ui.composeGlobalState = {
    draftId: capturedDraftId,
    sourceKey: ui.composeGlobalState?.sourceKey || _gs?.sourceKey || null,
    form: capturedForm,
    bodyHtml: capturedBodyHTML,
    attachments: savedAttachments,
    isMarkdown: isMarkdown.value,
    showCc: showCc.value,
    showBcc: showBcc.value,
    showSignatures: showSignatures.value && !!selectedSignature.value,
    selectedSignature: selectedSignature.value,
    lastInsertedSig: lastInsertedSig.value,
    bodyBeforeSignature: bodyBeforeSignature.value,
  }
  localStorage.setItem('compose_draft_state', JSON.stringify(ui.composeGlobalState))

  const buildDraftPreview = () => {
    const plainText = (
      capturedForm.body_text ||
      capturedBodyHTML
        .replace(/<br\s*\/?>/gi, '\n')
        .replace(/<\/p>/gi, '\n')
        .replace(/<[^>]*>/g, '')
    )
      .replace(/\r/g, '')
      .replace(/\n{3,}/g, '\n\n')
      .trim()
      .slice(0, 200)

    if (plainText) return plainText
    if (/<img\b/i.test(capturedBodyHTML)) return $t('compose.imageDraft')
    if (savedAttachments.length > 0) return $t('compose.attachmentDraft')
    return ''
  }

  if (shouldPersistDraft) {
    if (!capturedMailboxId) {
      ui.showToast($t('compose.draftNoMailbox'), 'error')
      closing.value = false
      return
    }

    try {
      const draftPreview = buildDraftPreview()

      const res = await mailAPI.saveDraft({
        draft_id: capturedDraftId || undefined,
        mailbox_id: capturedMailboxId,
        to: capturedForm.to,
        cc: capturedForm.cc,
        bcc: capturedForm.bcc,
        subject: capturedForm.subject,
        body_text: capturedForm.body_text,
        body_html: capturedBodyHTML,
        attachments: savedAttachments.map(a => a.id).filter(Boolean),
      })

      if (res?.data?.id) {
        draftId.value = res.data.id
        ui.composeGlobalState.draftId = res.data.id
        localStorage.setItem('compose_draft_state', JSON.stringify(ui.composeGlobalState))
      }

      ui.showToast($t('compose.draftSaved'))
      window.dispatchEvent(new CustomEvent('draft-saved', {
        detail: {
          id: res?.data?.id || capturedDraftId,
          mailbox_id: capturedMailboxId,
          subject: capturedForm.subject,
          toAddress: capturedForm.to,
          preview: draftPreview,
          hasAttachments: savedAttachments.some(a => !!a.id),
        },
      }))
    } catch (e) {
      const msg = e?.response?.data?.error || e?.message || $t('common.unknownError')
      ui.showToast($t('compose.draftSaveFailed', { msg }), 'error')
      closing.value = false
      return
    }
  }

  ui.composeReply = null
  ui.composeForward = null
  ui.composeDraft = null
  if (shouldPersistDraft) {
    if (activeTagId?.value !== undefined) activeTagId.value = null
    if (currentFolder?.value !== undefined) currentFolder.value = 'drafts'
    ui.pendingNavFolder = 'drafts'
    window.dispatchEvent(new CustomEvent('navigate-folder', { detail: 'drafts' }))
    if (router.currentRoute.value.path !== '/') {
      router.push('/')
    }
  }

  ui.composeOpen = false
  emit('close')
  closing.value = false
}

async function handleClose() {
  return closeAndSaveDraft()
}

async function handleClearDraft() {
  if (draftId.value) {
    try {
      await mailAPI.hardDelete(draftId.value)
      window.dispatchEvent(new CustomEvent('draft-deleted', { detail: draftId.value }))
    } catch (e) { /* ignore */ }
  }
  ui.composeGlobalState = null
  localStorage.removeItem('compose_draft_state')
  draftId.value = null
  form.value.to = ''
  form.value.cc = ''
  form.value.bcc = ''
  form.value.subject = ''
  form.value.body_text = ''
  attachments.value = []
  if (editor.value) editor.value.commands.setContent('')
  selectedSignature.value = ''
  lastInsertedSig.value = null
  bodyBeforeSignature.value = ''
  sigInserted.value = false
  showSignatures.value = false
  ui.showToast($t('compose.draftCleared'))
}


const sending = ref(false)
const closing = ref(false)
const showCc = ref(
  isDraftEdit ? !!(ui.composeDraft?.ccAddrs?.length > 0) :
  (isRestore ? !!(ui.composeGlobalState?.showCc) : false)
)
const showBcc = ref(
  isDraftEdit ? !!(ui.composeDraft?.bccAddrs?.length > 0) :
  (isRestore ? !!(ui.composeGlobalState?.showBcc) : false)
)
const isMarkdown = ref(isRestore ? (_gs?.isMarkdown || false) : false)
const mdView = ref('edit')

const showSignatures = ref(_gs?.showSignatures ?? false)
const signatures = ref([])
const templates = ref(JSON.parse(localStorage.getItem('mail_templates') || '[]'))
const selectedSignature = ref(_gs?.selectedSignature ?? '')
const selectedTemplate = ref('')
const showSaveTemplateModal = ref(false)
const newTemplateName = ref('')
const signatureSelectionTouched = ref(false)

const selectedSignatureItem = computed(() =>
  signatures.value.find(sig => String(sig.id) === String(selectedSignature.value)) || null
)

function signatureMailboxLabel(sig) {
  if (!sig?.mailbox_id) return $t('settings.globalSignature')
  return mailboxes.value.find(mailbox => String(mailbox.id) === String(sig.mailbox_id))?.address ||
    `${$t('settings.boundMailbox')} · ${String(sig.mailbox_id).slice(0, 8)}`
}

function defaultSignatureForMailbox(mailboxId) {
  if (!mailboxId) return null
  const scoped = signatures.value.find(sig =>
    sig.is_default && sig.mailbox_id && String(sig.mailbox_id) === String(mailboxId)
  )
  return scoped || signatures.value.find(sig => sig.is_default && !sig.mailbox_id) || null
}

async function applyDefaultSignatureForMailbox(mailboxId) {
  // Drafts/restored editors already contain their saved body. Replies and
  // forwards retain the existing behaviour of not changing quoted content.
  if (isDraftEdit || isRestore || initialMail || signatureSelectionTouched.value || !mailboxId || !editor.value) return

  const defaultSig = defaultSignatureForMailbox(mailboxId)
  if (!defaultSig) {
    if (sigInserted.value) removeSignature()
    else selectedSignature.value = ''
    return
  }
  if (sigInserted.value && String(lastInsertedSig.value) === String(defaultSig.id)) return

  selectedSignature.value = defaultSig.id
  await nextTick()
  insertSignature()
}

const loadSignatures = async () => {
  try {
    const res = await settingsAPI.getSignatures()
    signatures.value = res.data || []
    // Auto-expand signature panel when editing a draft that had signatures
    if (isDraftEdit && signatures.value.length > 0) {
      showSignatures.value = true
    }
  } catch (e) {}
}

const lastInsertedSig = ref(_gs?.lastInsertedSig ?? null)       // id of currently inserted signature
const bodyBeforeSignature = ref(_gs?.bodyBeforeSignature ?? '')  // rich text HTML snapshot before signature was inserted
// 明确跟踪$t('compose.signatureInserted')——解决 hasSignatureInContent 与插入按钮不同步的问题
// 根本原因：find() 在 s.id(number) vs selectedSignature(string) 类型不匹配时静默失败，
// 导致 insertSignature 提前 return 而 lastInsertedSig.value 永不更新
const sigInserted = ref(!!(_gs?.lastInsertedSig))

const insertSignature = () => {
  // 使用 String() 比较，防止后端返回 number ID 而 select/localStorage 给出 string 时的类型不匹配
  const sig = signatures.value.find(s => String(s.id) === String(selectedSignature.value))
  if (!sig) return
  if (sigInserted.value && String(lastInsertedSig.value) === String(sig.id)) return
  if (isMarkdown.value) {
    // Markdown：找最后一个 \n-- \n 分隔符，截取前面为基础正文（替换，不追加）
    const sepIdx = form.value.body_text.lastIndexOf('\n-- \n')
    const baseText = sepIdx !== -1 ? form.value.body_text.slice(0, sepIdx) : form.value.body_text
    form.value.body_text = baseText + `\n\n-- \n${sig.content}`
  } else {
    let bodyWithoutSig
    if (sigInserted.value && bodyBeforeSignature.value !== '') {
      // ★ 关键修复：签名已存在时，直接用快照作为基础，避免重新扫描 HTML
      // 原因：TipTap 的 getHTML() 会标准化 <p>-- </p>（可能去掉尾随空格），
      // 导致 lastIndexOf/search 匹配失败，把含签名的正文当成纯正文再次追加签名
      bodyWithoutSig = bodyBeforeSignature.value
    } else {
      // 首次插入：用正则扫描编辑器 HTML，兼容 TipTap 不同标准化输出
      // /<p[^>]*>--\s*<\/p>/ 可匹配 <p>-- </p>{{ $t('stats.listSeparator') }}<p>--</p>{{ $t('stats.listSeparator') }}<p>-- </p> 等变体
      const html = editor.value?.getHTML() || ''
      const sepRegex = /<p[^>]*>--\s*<\/p>/i
      const sepIdx = html.search(sepRegex)
      bodyWithoutSig = sepIdx !== -1 ? html.slice(0, sepIdx).trim() : html
    }
    // 保存快照：供移除按钮和下次$t('compose.replaceInsert')使用
    bodyBeforeSignature.value = bodyWithoutSig
    editor.value?.commands.setContent(
      bodyWithoutSig + `<p>-- </p><p>${sig.content}</p>`,
      false
    )
    syncEditorState()
  }
  lastInsertedSig.value = sig.id
  sigInserted.value = true   // 明确标记：签名现在在编辑器中
}

const removeSignature = () => {
  if (isMarkdown.value) {
    // 方式1：用已知内容匹配
    if (lastInsertedSig.value) {
      const sig = signatures.value.find(s => String(s.id) === String(lastInsertedSig.value))
      if (sig) {
        const toRemove = `\n\n-- \n${sig.content}`
        if (form.value.body_text.endsWith(toRemove)) {
          form.value.body_text = form.value.body_text.slice(0, -toRemove.length)
          lastInsertedSig.value = null
          sigInserted.value = false
          return
        }
      }
    }
    // 方式2：兜底——找最后一个 \n-- \n 分隔符删除之后所有内容
    const sepIdx = form.value.body_text.lastIndexOf('\n-- \n')
    if (sepIdx !== -1) form.value.body_text = form.value.body_text.slice(0, sepIdx)
  } else {
    // 方式1：用快照精确还原（最可靠）
    if (bodyBeforeSignature.value) {
      editor.value?.commands.setContent(bodyBeforeSignature.value, false)
      bodyBeforeSignature.value = ''
      syncEditorState()
    } else {
      // 方式2：兜底——用正则找分隔符，剪掉其后全部内容（兼容 TipTap 标准化输出）
      const html = editor.value?.getHTML() || ''
      const sepIdx = html.search(/<p[^>]*>--\s*<\/p>/i)
      if (sepIdx !== -1) {
        const trimmed = html.slice(0, sepIdx).trim()
        editor.value?.commands.setContent(trimmed || '<p></p>', false)
        syncEditorState()
      }
    }
  }
  lastInsertedSig.value = null
  sigInserted.value = false
  selectedSignature.value = ''
  showSignatures.value = false
}

// 移除按钮可用性：sigInserted 为主，regex fallback 兼容 TipTap 标准化输出
const hasSignatureInContent = computed(() => {
  if (sigInserted.value) return true
  if (lastInsertedSig.value) return true
  if (isMarkdown.value) return form.value.body_text.includes('\n-- \n')
  // 用正则而非 includes，兼容 TipTap 可能省略尾随空格的情况
  return /<p[^>]*>--\s*<\/p>/i.test(editor.value?.getHTML() || '')
})

// Called by <select @change>; fires exactly once per user interaction
const onSignatureChange = () => {
  signatureSelectionTouched.value = true
  if (selectedSignature.value) {
    insertSignature()
  } else {
    removeSignature()
  }
}

const applyTemplate = () => {
  // String() 防止 id 类型不匹配的静默失败
  const tpl = templates.value.find(t => String(t.id) === String(selectedTemplate.value))
  if (!tpl) {
    ui.warn($t('compose.templateMissing'))
    return
  }
  // 主题
  form.value.subject = tpl.subject || ''
  if (isMarkdown.value) {
    // Markdown 模式：只更新 textarea（body_text 优先，次选 body_html 去标签）
    const md = tpl.body_text || tpl.body_html?.replace(/<[^>]*>/g, '') || ''
    form.value.body_text = md
    // 不操作 TipTap editor（它在 Markdown 模式下隐藏，干扰状态）
  } else {
    // 富文本模式：更新 TipTap 编辑器内容
    const html = tpl.body_html || (tpl.body_text ? `<p>${tpl.body_text.replace(/\n/g, '</p><p>')}</p>` : '<p></p>')
    if (editor.value) {
      editor.value.commands.setContent(html || '<p></p>', false)
      syncEditorState()
    }
  }
  ui.showToast($t('compose.templateLoaded', { name: tpl.name }))
}

const deleteTemplate = () => {
  templates.value = templates.value.filter(t => t.id !== selectedTemplate.value)
  localStorage.setItem('mail_templates', JSON.stringify(templates.value))
  selectedTemplate.value = ''
}

const saveTemplate = () => {
  if (!newTemplateName.value.trim()) return
  const tpl = {
    id: Date.now().toString(),
    name: newTemplateName.value.trim(),
    subject: form.value.subject,
    body_text: isMarkdown.value ? form.value.body_text : (editor.value ? editor.value.getText() : ''),
    body_html: isMarkdown.value
      ? renderMarkdownHTML(form.value.body_text)
      : sanitizeComposeHTML(editor.value ? editor.value.getHTML() : '')
  }
  templates.value.push(tpl)
  localStorage.setItem('mail_templates', JSON.stringify(templates.value))
  showSaveTemplateModal.value = false
  newTemplateName.value = ''
  selectedTemplate.value = tpl.id
  ui.showToast($t('compose.templateSaved'))
}

const showPreview = ref(false)
const previewHTML = ref('')

const currentMailboxAddress = computed(() => {
  const mb = mailboxes.value.find(m => m.id === form.value.mailbox_id)
  return mb ? mb.address : ''
})

const mailboxes = ref([])
const selectedMailbox = computed(() => mailboxes.value.find(m => m.id === form.value.mailbox_id) || null)

// Last resort for a reply/forward whose own mailbox is gone: pick the mailbox
// the mail was addressed to.
function matchMailboxByRecipients(mail) {
  const recipients = new Set(
    [...(mail?.toAddrs || []), ...(mail?.ccAddrs || []), mail?.toAddress]
      .filter(Boolean)
      .map(addr => {
        const bracketed = String(addr).match(/<([^>]+)>/)
        return (bracketed ? bracketed[1] : String(addr)).trim().toLowerCase()
      })
  )
  return mailboxes.value.find(m => recipients.has(String(m.address || '').toLowerCase())) || null
}
const selectedMailboxSendAllowedUntil = computed(() => selectedMailbox.value?.send_allowed_until || '')
const selectedMailboxSendBlocked = computed(() => {
  const mb = selectedMailbox.value
  if (!mb?.send_disabled) return false
  if (!mb.send_allowed_until) return true
  return new Date(mb.send_allowed_until).getTime() <= Date.now()
})
const sendPermissionDurations = [
  { label: $t('compose.snooze1h'), hours: 1 },
  { label: $t('compose.snooze6h'), hours: 6 },
  { label: $t('compose.snooze12h'), hours: 12 },
  { label: $t('compose.snooze1d'), hours: 24 },
  { label: $t('compose.snooze3d'), hours: 72 },
  { label: $t('compose.snooze7d'), hours: 168 },
]
const showSendPermissionModal = ref(false)
const sendPermissionCustom = ref(false)
const sendingPermissionRequest = ref(false)
const sendPermissionForm = ref({ reason: '', duration_hours: 24 })

function formatMailTime(ts) {
  if (!ts) return new Date().toLocaleString(dateLocale(), { hour12: false })
  return new Date(ts).toLocaleString(dateLocale(), { hour12: false })
}

function formatDateTime(ts) {
  if (!ts) return ''
  return new Date(ts).toLocaleString(dateLocale(), { hour12: false })
}

const form = ref({
  mailbox_id: ui.composeDraft?.mailboxId || sourceMailboxId || (_gs?.form?.mailbox_id || ''),
  to: isDraftEdit ? ((ui.composeDraft?.toAddrs || []).join(',') || ui.composeDraft?.toAddress || '') : (isForward ? '' : (initialMail ? (initialMail.fromAddress || '') : (_gs?.form?.to || ''))),
  cc: isDraftEdit ? ((ui.composeDraft?.ccAddrs || []).join(',') || '') : (_gs?.form?.cc || ''),
  bcc: isDraftEdit ? ((ui.composeDraft?.bccAddrs || []).join(',') || '') : (_gs?.form?.bcc || ''),
  subject: isDraftEdit
    ? (ui.composeDraft?.subject || '')
    : (initialMail
      ? (isForward ? `Fwd: ${initialMail.subject || ''}` : `Re: ${initialMail.subject || ''}`)
      : (_gs?.form?.subject || '')),
  body_text: isDraftEdit ? (ui.composeDraft?.bodyText || '') : (_gs?.form?.body_text || '')
})

watch(
  [() => form.value.mailbox_id, () => signatures.value],
  ([mailboxId]) => { applyDefaultSignatureForMailbox(mailboxId) },
)


const htmlContent = initialMail ? (
  isForward 
  ? $t('compose.forwardHeaderHtml', { from: initialMail.fromAddress || '', date: formatMailTime(initialMail.sentAt || initialMail.receivedAt), to: initialMail.toAddress || '', subject: initialMail.subject || '', body: initialMail.bodyHtml || initialMail.bodyText || '' })
  : $t('compose.replyHeaderHtml', { from: initialMail.fromAddress || '', date: formatMailTime(initialMail.sentAt || initialMail.receivedAt), subject: initialMail.subject || '', body: initialMail.bodyHtml || initialMail.bodyText || '' })
) : ''

if (initialMail) {
  form.value.body_text = isForward
    ? $t('compose.forwardHeaderText', { from: initialMail?.fromAddress || '', date: formatMailTime(initialMail?.sentAt || initialMail?.receivedAt), to: initialMail?.toAddress || '', subject: initialMail?.subject || '', body: initialMail?.bodyText || '' })
    : $t('compose.replyHeaderText', { from: initialMail.fromAddress || '', date: formatMailTime(initialMail.sentAt || initialMail.receivedAt), subject: initialMail.subject || '', body: initialMail.bodyText || '' })
}

function sanitizeComposeHTML(html) {
  return DOMPurify.sanitize(String(html || ''), { USE_PROFILES: { html: true } })
}

function renderMarkdownHTML(markdown) {
  return sanitizeComposeHTML(marked.parse(String(markdown || ''), { breaks: true, gfm: true }))
}

const markdownPreviewHTML = computed(() => renderMarkdownHTML(form.value.body_text))

const title = computed(() => {
  if (ui.composeForward) return $t('compose.forward')
  if (ui.composeReply) return $t('compose.reply')
  return $t('nav.compose')
})

const editor = shallowRef(null)

const currentHeadingLevel = computed(() => {
  if (!editor.value) return '0'
  if (editor.value.isActive('heading', { level: 1 })) return '1'
  if (editor.value.isActive('heading', { level: 2 })) return '2'
  if (editor.value.isActive('heading', { level: 3 })) return '3'
  return '0'
})

const onHeadingChange = (e) => {
  const val = e.target.value
  if (!editor.value) return
  if (val === '0') {
    editor.value.chain().focus().setParagraph().run()
  } else {
    editor.value.chain().focus().toggleHeading({ level: parseInt(val) }).run()
  }
}

// Image Upload States
const fileInput = ref(null)
const isUploadingImage = ref(false)

// Regular Attachment States
const attachmentInput = ref(null)
const attachments = ref(isRestore ? [...(_gs?.attachments || [])] : (isDraftEdit ? [...(ui.composeDraft?.attachments || [])] : []))
const attachmentRetentionDays = ref(
  Math.max(0, ...attachments.value.map((att) => Number(att.retentionDays || 0)).filter((days) => Number.isFinite(days)))
)
const previewAttach = ref(null)
const previewAttachScale = ref(1)

function formatSize(bytes) {
  if (bytes === 0) return '0 B'
  const k = 1024
  const sizes = ['B', 'KB', 'MB', 'GB']
  const i = Math.floor(Math.log(bytes) / Math.log(k))
  return parseFloat((bytes / Math.pow(k, i)).toFixed(1)) + ' ' + sizes[i]
}

function triggerAttachment() {
  attachmentInput.value?.click()
}

async function handleAttachmentFileChange(event) {
  const files = Array.from(event.target.files)
  if (!files.length) return
  event.target.value = '' // reset

  for (const file of files) {
    if (file.size > 50 * 1024 * 1024) {
      // 50MB limit
      ui.showToast($t('compose.fileTooLarge', { name: file.name }), 'error')
      continue
    }

    const attState = {
      filename: file.name,
      size: file.size,
      contentType: file.type,
      progress: 0,
    }
    attachments.value.push(attState)
    const idx = attachments.value.length - 1

    try {
      const formData = new FormData()
      formData.append('file', file)

      const res = await api.post('/upload/attachment', formData, {
        headers: {
          'Content-Type': 'multipart/form-data'
        },
        withCredentials: true,
        onUploadProgress: (progressEvent) => {
          const percentCompleted = Math.round((progressEvent.loaded * 100) / progressEvent.total)
          attachments.value[idx].progress = percentCompleted
        }
      })

      attachments.value[idx].id = res.data.id
      attachments.value[idx].retentionDays = Number(res.data.retentionDays || 0)
      if (attachments.value[idx].retentionDays > 0) {
        attachmentRetentionDays.value = Math.max(attachmentRetentionDays.value, attachments.value[idx].retentionDays)
      }
      attachments.value[idx].progress = 100
      ui.showToast($t('compose.attachmentUploaded', { name: file.name }))
    } catch (e) {
      let errMsg = $t('compose.uploadFailed')
      if (e.response && e.response.data && e.response.data.error) {
        errMsg = e.response.data.error
      }
      ui.showToast($t('compose.attachmentUploadFailed', { name: file.name, msg: errMsg }), 'error')
      attachments.value.splice(idx, 1)
    }
  }
}

async function removeAttachment(index) {
  const att = attachments.value[index]
  attachments.value.splice(index, 1)
  // Delete from backend only if it's a pending upload (has id, not yet linked to a sent mail)
  if (att?.id && !draftId.value) {
    try {
      await api.delete(`/attachments/${att.id}`)
    } catch {
      // Ignore — attachment may already be linked to a mail or gone
    }
  }
}

function closeAttachPreview() {
  previewAttach.value = null
  previewAttachScale.value = 1
}

function openAttachPreview(att) {
  if (!att.contentType?.startsWith('image/') || !att.id) return
  const url = `/api/v1/attachments/${att.id}/download`
  const xhr = new XMLHttpRequest()
  xhr.open('GET', url)
  xhr.withCredentials = true
  xhr.responseType = 'blob'
  xhr.onload = () => {
    if (xhr.status === 200) {
      previewAttach.value = { ...att, src: URL.createObjectURL(xhr.response) }
      previewAttachScale.value = 1
    }
  }
  xhr.send()
}

const _composeKeydown = (e) => { if (e.key === 'Escape' && previewAttach.value) { e.stopPropagation(); closeAttachPreview() } }
const _mailboxesUpdated = () => { reloadMailboxesForSendPermission() }

onMounted(() => {
  window.addEventListener('keydown', _composeKeydown)
  window.addEventListener('mailboxes-updated', _mailboxesUpdated)
  loadSignatures()
  editor.value = new Editor({
    extensions: [
      StarterKit,
      Underline,
      TextStyle,
      Color,
      Link.configure({ openOnClick: false }),
      Image,
      Placeholder.configure({
        placeholder: $t('compose.bodyPlaceholder'),
      }),
    ],
    content: sanitizeComposeHTML(isDraftEdit ? (ui.composeDraft?.bodyHtml || ui.composeDraft?.bodyText || '') : (_gs?.bodyHtml || htmlContent)),
    onUpdate: ({ editor }) => {
      if (isMarkdown.value) return
      syncEditorState(editor)
      const html = editor.getHTML() || ''
      if (!/<p[^>]*>--\s*<\/p>/i.test(html)) {
        lastInsertedSig.value = null
        bodyBeforeSignature.value = ''
        sigInserted.value = false
      }
    },
  })

  // Fetch real mailboxes for compose
  import('@/api').then(({ mailboxAPI }) => {
    mailboxAPI.list().then(res => {
      const d = res.data
      mailboxes.value = Array.isArray(d) ? d : (d?.items || [])
      if (mailboxes.value.length > 0) {
        if (isDraftEdit && ui.composeDraft?.mailboxId) {
          // Draft edit: match the draft's mailbox
          const matched = mailboxes.value.find(m => m.id === ui.composeDraft.mailboxId)
          form.value.mailbox_id = matched ? matched.id : mailboxes.value[0].id
        } else if (initialMail) {
          // Reply/forward: send from the mailbox that received the mail
          const matched = mailboxes.value.find(m => m.id === sourceMailboxId) || matchMailboxByRecipients(initialMail)
          form.value.mailbox_id = matched ? matched.id : mailboxes.value[0].id
        } else if (isRestore && form.value.mailbox_id) {
          // Restore: keep the saved mailbox, just validate it exists
          const matched = mailboxes.value.find(m => m.id === form.value.mailbox_id)
          if (!matched) form.value.mailbox_id = mailboxes.value[0].id
        } else if (!form.value.mailbox_id) {
          // Fresh compose: default to first mailbox
          form.value.mailbox_id = mailboxes.value[0].id
        }
      }
    }).catch(() => {})
  })
})

const triggerImageUpload = () => {
  fileInput.value?.click()
}

const onFileSelected = async (e) => {
  const file = e.target.files[0]
  if (!file) return
  
  // Clear input for reuse
  e.target.value = ''

  // The backend resolves the user's encrypted key or the site default. If the
  // image host is unavailable, keep composing by embedding the image inline.
  isUploadingImage.value = true
  const formData = new FormData()
  formData.append('file', file)
  try {
    const res = await mailAPI.uploadImage(formData)
    if (res.data && res.data.success && res.data.url) {
      editor.value.chain().focus().setImage({ src: res.data.url }).run()
    } else {
      throw new Error($t('compose.imageHostUploadFailed'))
    }
  } catch (err) {
    const status = err.response?.status
    if (status === 400 || status === 413) {
      ui.error(err.response?.data?.error || err.message || $t('compose.imageHostUploadFailed'))
      return
    }
    ui.error($t('compose.imageHostFallback'))
    fallbackToInlineImage(file)
  } finally {
    isUploadingImage.value = false
  }
}

const fallbackToInlineImage = (file) => {
  const reader = new FileReader()
  reader.onload = (e) => {
    editor.value.chain().focus().setImage({ src: e.target.result }).run()
  }
  reader.readAsDataURL(file)
}

const setLink = () => {
  const previousUrl = editor.value.getAttributes('link').href
  const url = window.prompt('URL', previousUrl)
  if (url === null) {
    return
  }
  if (url === '') {
    editor.value.chain().focus().extendMarkRange('link').unsetLink().run()
    return
  }
  editor.value.chain().focus().extendMarkRange('link').setLink({ href: url }).run()
}

onBeforeUnmount(() => {
  window.removeEventListener('keydown', _composeKeydown)
  window.removeEventListener('mailboxes-updated', _mailboxesUpdated)
  if (editor.value) {
    editor.value.destroy()
  }
})

watch(isMarkdown, (val) => {
  if (val && editor.value) {
    // Markdown switched ON
    // We would convert JSON/HTML to markdown here if fully functional.
  } else if (!val && editor.value) {
    // Markdown switched OFF
    // We would render Markdown to HTML here if fully functional.
  }
})

// 邮件地址基础格式校验（宽松版：含 @ 和至少一个点）
function isValidEmail(addr) {
  return /^[^\s@,]+@[^\s@,]+\.[^\s@,]+$/.test(addr.trim())
}

// 当前无法发送的原因；空字符串表示可以发送
const cannotSendReason = computed(() => {
  if (selectedMailboxSendBlocked.value) return $t('compose.domainBlocked')
  const to = (form.value.to || '').trim()
  if (!to) return $t('compose.noRecipient')
  const addrs = to.split(',').map(s => s.trim()).filter(Boolean)
  if (!addrs.length || !addrs.every(isValidEmail)) return $t('compose.invalidRecipient')
  return ''
})

function openSendPermissionModal() {
  sendPermissionForm.value = { reason: '', duration_hours: 24 }
  sendPermissionCustom.value = false
  showSendPermissionModal.value = true
}

function selectSendPermissionDuration(hours) {
  sendPermissionCustom.value = false
  sendPermissionForm.value.duration_hours = hours
}

async function reloadMailboxesForSendPermission() {
  const { mailboxAPI } = await import('@/api')
  const res = await mailboxAPI.list()
  const d = res.data
  mailboxes.value = Array.isArray(d) ? d : (d?.items || [])
}

async function submitSendPermissionRequest() {
  const reason = sendPermissionForm.value.reason.trim() || $t('compose.noReasonGiven')
  const durationHours = Math.min(Math.max(Number(sendPermissionForm.value.duration_hours) || 1, 1), 168)
  sendPermissionForm.value.duration_hours = durationHours
  sendingPermissionRequest.value = true
  try {
    const { data } = await sendPermissionAPI.create({
      mailbox_id: form.value.mailbox_id,
      reason,
      duration_hours: durationHours,
    })
    showSendPermissionModal.value = false
    ui.success(data?.status === 'approved' ? $t('compose.tempSendApproved') : $t('compose.requestSubmitted'))
    await reloadMailboxesForSendPermission()
  } catch (e) {
    ui.error(e.response?.data?.error || $t('compose.requestFailed'))
  } finally {
    sendingPermissionRequest.value = false
  }
}

function handleSendClick() {
  // 校验失败时 footer 已经显示警告横幅，无需额外 toast
  if (cannotSendReason.value) return
  // 直接发送，不再弹预览（用户可点旁边的预览按钮手动预览）
  confirmSend()
}

function handlePreviewClick() {
  // 预览不论能否发送都允许弹窗预览
  previewHTML.value = isMarkdown.value
    ? renderMarkdownHTML(form.value.body_text)
    : sanitizeComposeHTML(editor.value.getHTML())
  showPreview.value = true
}

const insertMarkdownBold = () => { form.value.body_text += $t('compose.mdBold') }
const insertMarkdownItalic = () => { form.value.body_text += $t('compose.mdItalic') }
const insertMarkdownStrike = () => { form.value.body_text += $t('compose.mdStrike') }
const insertMarkdownH = () => { form.value.body_text += $t('compose.mdHeading') }
const insertMarkdownList = () => { form.value.body_text += $t('compose.mdListItem') }
const insertMarkdownQuote = () => { form.value.body_text += $t('compose.mdQuote') }
const insertMarkdownCode = () => { form.value.body_text += $t('compose.mdCode') }
const insertMarkdownLink = () => { form.value.body_text += $t('compose.mdLink') }
const insertMarkdownImage = () => { form.value.body_text += $t('compose.mdImage') }
const insertMarkdownHr = () => { form.value.body_text += '\n\n---\n\n' }

async function confirmSend() {
  sending.value = true
  try {
    const { data } = await mailAPI.send({
      draft_id: draftId.value || '',
      mailbox_id: form.value.mailbox_id,
      to: form.value.to.split(',').map(s => s.trim()).filter(Boolean).join(','),
      cc: form.value.cc ? form.value.cc.split(',').map(s => s.trim()).filter(Boolean).join(',') : "",
      bcc: form.value.bcc ? form.value.bcc.split(',').map(s => s.trim()).filter(Boolean).join(',') : "",
      subject: form.value.subject,
      body_text: isMarkdown.value ? form.value.body_text : editor.value.getText(),
      body_html: isMarkdown.value
        ? renderMarkdownHTML(form.value.body_text)
        : sanitizeComposeHTML(editor.value.getHTML()),
      attachments: attachments.value.map(a => a.id).filter(id => id),
      in_reply_to: replySourceId
    })
    
    ui.composeGlobalState = null
    localStorage.removeItem('compose_draft_state')
    if (data?.status === 'partially_sent') {
      ui.warn($t('compose.partiallySent', {
        delivered: Number(data.delivered_count || 0),
        failed: Number(data.failed_count || 0),
      }))
    } else {
      ui.success($t('compose.sent'))
    }
    showPreview.value = false
    emit('close')
    ui.composeReply = null
  } catch(e) {
    if (e.response?.status === 402) {
      ui.error((e.response.data?.error || $t('compose.notEnoughEnergy')) + $t('compose.topUpHint'))
    } else {
      ui.error(e.response?.data?.error || $t('compose.sendFailed'))
    }
  }
  finally { sending.value = false }
}
</script>

<style>
/* Official NodeSeek Editor CSS */
.editor-area .ProseMirror { outline: none; min-height: 180px; }
.editor-area .ProseMirror p.is-editor-empty:first-child:before { content: attr(data-placeholder); float: left; color: hsl(var(--muted-foreground)); pointer-events: none; height: 0; }
.editor-area .ProseMirror h1 { font-size: 1.5em; font-weight: 700; margin: .5em 0; }
.editor-area .ProseMirror h2 { font-size: 1.25em; font-weight: 600; margin: .4em 0; }
.editor-area .ProseMirror h3 { font-size: 1.1em; font-weight: 600; margin: .3em 0; }
.editor-area .ProseMirror ul { list-style: disc; padding-left: 1.5em; margin: .4em 0; }
.editor-area .ProseMirror ol { list-style: decimal; padding-left: 1.5em; margin: .4em 0; }
.editor-area .ProseMirror blockquote { border-left: 3px solid hsl(var(--border)); padding-left: 1em; margin: .5em 0; color: hsl(var(--muted-foreground)); }
.editor-area .ProseMirror pre { background: hsl(var(--muted)); border-radius: .375rem; padding: .75em 1em; font-family: ui-monospace, monospace; font-size: .875em; margin: .5em 0; overflow-x: auto; }
.editor-area .ProseMirror code { background: hsl(var(--muted)); border-radius: .25rem; padding: .15em .3em; font-family: ui-monospace, monospace; font-size: .9em; }
.editor-area .ProseMirror pre code { background: none; padding: 0; border-radius: 0; }
.editor-area .ProseMirror a { color: hsl(var(--primary)); text-decoration: underline; }
.editor-area .ProseMirror hr { border: none; border-top: 1px solid hsl(var(--border)); margin: 1em 0; }
.editor-area .ProseMirror img { max-width: 100%; height: auto; border-radius: .375rem; margin: .5em 0; }
.editor-area .ProseMirror img[alt^=upload-placeholder-] { animation: pulse-placeholder 1.5s ease-in-out infinite; opacity: .7; }
@keyframes pulse-placeholder { 0%, to { opacity: .5; } 50% { opacity: .9; } }
</style>
