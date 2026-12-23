<script setup lang="ts">
const productName = 'QA Web Agent'

useHead({
  titleTemplate: (title) => (title ? `${title} · ${productName}` : productName),
})
</script>

<template>
  <!-- At the top, toasts stay clear of the buttons at the bottom of slideovers. -->
  <UApp :toaster="{ position: 'top-center' }">
    <NuxtLoadingIndicator />
    <NuxtLayout>
      <NuxtPage />
    </NuxtLayout>
  </UApp>
</template>
