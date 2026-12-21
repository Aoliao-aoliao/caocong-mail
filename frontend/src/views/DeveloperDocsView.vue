<template>
  <div class="full-page flex items-center justify-center text-sm text-muted-foreground">
    {{ $t('developer.openingDocs') }}
  </div>
</template>

<script setup>
import { onMounted } from 'vue'
import { publicAsset } from '@/utils/appUrl'

onMounted(() => {
  window.location.replace(publicAsset('developer-docs.html'))
})
</script>

<style scoped>
.full-page {
  position: fixed;
  inset: 0;
  z-index: 9999;
  background: #000212;
}
</style>
