<script setup lang="ts">
defineProps<{ branding?: import('~/api/api-client').Schemas['ReportBranding'] }>()
</script>

<template>
  <header
    v-if="branding?.organizationName || branding?.logoDataUrl"
    class="border-b-2 pb-3"
    :style="{ borderColor: branding.accentColor || undefined }"
  >
    <img
      v-if="branding.logoDataUrl"
      :src="branding.logoDataUrl"
      alt="Organization logo"
      class="max-h-20 max-w-full object-contain"
    />
    <p v-if="branding.organizationName" class="font-semibold">{{ branding.organizationName }}</p>
  </header>
</template>
