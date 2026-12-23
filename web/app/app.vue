<script setup lang="ts">
const productName = 'QA Web Agent'

useHead({
  titleTemplate: (title) => (title ? `${title} · ${productName}` : productName),
})
</script>

<template>
  <UApp>
    <NuxtLoadingIndicator />
    <NuxtLayout>
      <NuxtPage />
    </NuxtLayout>
  </UApp>
</template>
