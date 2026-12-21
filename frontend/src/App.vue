<template>
  <router-view />
  
  <!-- Global Confirm Dialog -->
  <div v-if="ui.confirmDialog.open" class="fixed inset-0 z-[9999] flex items-center justify-center bg-black/50" @click.self="ui.closeConfirmDialog">
    <div class="relative bg-card border border-border rounded-xl shadow-2xl max-w-md w-full mx-4 transform transition-all">
      <div class="flex items-center justify-between px-5 py-4 border-b border-border">
        <h3 class="text-base font-semibold text-foreground">{{ ui.confirmDialog.title }}</h3>
        <button @click="ui.closeConfirmDialog" class="text-muted-foreground hover:text-foreground transition-colors rounded-lg p-1 hover:bg-muted">
          <svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M6 18L18 6M6 6l12 12"></path></svg>
        </button>
      </div>
      <div class="px-5 py-4">
        <div class="flex items-start gap-3">
          <div class="flex-shrink-0 w-9 h-9 rounded-full flex items-center justify-center" :class="ui.confirmDialog.type === 'warning' ? 'bg-yellow-500/10' : ui.confirmDialog.type === 'primary' ? 'bg-primary/10' : 'bg-red-500/10'">
            <svg v-if="ui.confirmDialog.type === 'primary'" class="w-5 h-5 text-primary" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M8.228 9c.549-1.165 2.03-2 3.772-2 2.21 0 4 1.343 4 3 0 1.4-1.278 2.575-3.006 2.907-.542.104-.994.54-.994 1.093m0 3h.01M21 12a9 9 0 11-18 0 9 9 0 0118 0z"></path></svg>
            <svg v-else class="w-5 h-5" :class="ui.confirmDialog.type === 'warning' ? 'text-yellow-500' : 'text-red-500'" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M12 9v2m0 4h.01m-6.938 4h13.856c1.54 0 2.502-1.667 1.732-3L13.732 4c-.77-1.333-2.694-1.333-3.464 0L3.34 16c-.77 1.333.192 3 1.732 3z"></path></svg>
          </div>
          <div class="flex-1 pt-1">
            <p class="text-sm text-foreground whitespace-pre-wrap">{{ ui.confirmDialog.message }}</p>
          </div>
        </div>
      </div>
      <div class="flex justify-end gap-2 px-5 py-4 border-t border-border">
        <button @click="ui.closeConfirmDialog" class="px-4 py-2 text-sm font-medium text-foreground bg-muted hover:bg-muted/80 rounded-lg transition-colors">{{ $t('common.cancel') }}</button>
        <button @click="ui.doConfirm" class="px-4 py-2 text-sm font-medium rounded-lg transition-colors" :class="ui.confirmDialog.type === 'warning' ? 'bg-yellow-500 hover:bg-yellow-600 text-white' : ui.confirmDialog.type === 'primary' ? 'bg-primary hover:bg-primary/90 text-primary-foreground' : 'bg-red-500 hover:bg-red-600 text-white'">{{ ui.confirmDialog.confirmText || $t('common.confirmDelete') }}</button>
      </div>
    </div>
  </div>

  <!-- Global Error Dialog -->
  <div v-if="ui.errorDialog.open" class="fixed inset-0 z-[9999] flex items-center justify-center bg-black/50" @click.self="ui.closeErrorDialog">
    <div class="relative bg-card border border-border rounded-xl shadow-2xl max-w-md w-full mx-4 transform transition-all">
      <div class="flex items-center justify-between px-5 py-4 border-b border-border">
        <h3 class="text-base font-semibold text-foreground">{{ $t('common.error') }}</h3>
        <button @click="ui.closeErrorDialog" class="text-muted-foreground hover:text-foreground transition-colors rounded-lg p-1 hover:bg-muted">
          <svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M6 18L18 6M6 6l12 12"></path></svg>
        </button>
      </div>
      <div class="px-5 py-4">
        <div class="flex items-start gap-3">
          <div class="flex-shrink-0 w-9 h-9 rounded-full bg-red-500/10 flex items-center justify-center">
            <svg class="w-5 h-5 text-red-500" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M12 9v2m0 4h.01m-6.938 4h13.856c1.54 0 2.502-1.667 1.732-3L13.732 4c-.77-1.333-2.694-1.333-3.464 0L3.34 16c-.77 1.333.192 3 1.732 3z"></path></svg>
          </div>
          <div class="flex-1 pt-1">
            <p class="text-sm text-foreground whitespace-pre-wrap">{{ ui.errorDialog.message }}</p>
          </div>
        </div>
      </div>
      <div class="flex justify-end gap-2 px-5 py-4 border-t border-border">
        <button @click="ui.closeErrorDialog" class="bg-red-500 hover:bg-red-600 px-4 py-2 text-sm font-medium text-white rounded-lg transition-colors">{{ $t('common.ok') }}</button>
      </div>
    </div>
  </div>

  <!-- Global Toast -->
  <div class="fixed top-4 right-4 z-[9999] flex flex-col gap-2 pointer-events-none">
    <transition-group name="toast">
      <div v-for="t in ui.toasts" :key="t.id" 
           class="bg-card flex items-center gap-2 px-4 py-3 rounded-lg shadow-lg border backdrop-blur-sm min-w-[200px] max-w-sm pointer-events-auto"
           :class="typeClasses(t.type).border">
        
        <div class="flex-shrink-0">
          <svg v-if="t.type === 'success'" class="w-4 h-4" :class="typeClasses(t.type).icon" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M5 13l4 4L19 7"></path></svg>
          <svg v-else-if="t.type === 'info'" class="w-4 h-4" :class="typeClasses(t.type).icon" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M13 16h-1v-4h-1m1-4h.01M21 12a9 9 0 11-18 0 9 9 0 0118 0z"></path></svg>
          <svg v-else-if="t.type === 'warning'" class="w-4 h-4" :class="typeClasses(t.type).icon" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M12 9v2m0 4h.01m-6.938 4h13.856c1.54 0 2.502-1.667 1.732-3L13.732 4c-.77-1.333-2.694-1.333-3.464 0L3.34 16c-.77 1.333.192 3 1.732 3z"></path></svg>
        </div>
        
        <p class="text-sm font-medium text-foreground flex-1">{{ t.message }}</p>
        
        <button @click="ui.removeToast(t.id)" class="flex-shrink-0 text-muted-foreground hover:text-foreground transition-colors">
          <svg class="w-3.5 h-3.5" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M6 18L18 6M6 6l12 12"></path></svg>
        </button>
      </div>
    </transition-group>
  </div>
</template>

<script setup>
import { onMounted } from 'vue'
import { useUIStore } from '@/stores/ui'
import { useBrandingStore } from '@/stores/branding'
const ui = useUIStore()
const branding = useBrandingStore()

onMounted(() => branding.load())

const typeClasses = (type) => {
  switch(type) {
    case 'success': return { border: 'border-green-500/20', icon: 'text-green-500' }
    case 'error': return { border: 'border-red-500/20', icon: 'text-red-500' }
    case 'info': return { border: 'border-violet-500/20', icon: 'text-violet-500' }
    case 'warning': return { border: 'border-amber-500/20', icon: 'text-amber-500' }
    default: return { border: 'border-border', icon: 'text-muted-foreground' }
  }
}
</script>

<style>
.toast-enter-active, .toast-leave-active { transition: all 0.25s cubic-bezier(0.2, 0.9, 0.3, 1.1); }
.toast-leave-active { position: absolute; right: 0; }
.toast-enter-from { opacity: 0; transform: translateY(-15px) scale(0.95); }
.toast-leave-to   { opacity: 0; transform: scale(0.95); }
</style>
