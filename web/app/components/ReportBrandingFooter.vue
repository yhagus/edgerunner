<script setup lang="ts">
defineProps<{ branding?: import('~/api/api-client').Schemas['ReportBranding'] }>()
</script>

<template>
  <footer
    v-if="branding?.footer || branding?.confidentialityNotice"
    class="space-y-2 border-t pt-3 text-sm"
  >
    <p v-if="branding.confidentialityNotice" class="whitespace-pre-wrap">
      {{ branding.confidentialityNotice }}
    </p>
    <p v-if="branding.footer" class="whitespace-pre-wrap">{{ branding.footer }}</p>
  </footer>
</template>
