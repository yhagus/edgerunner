<script setup lang="ts">
/** The section of User Acceptance. Its pages are in `user-acceptance/`. */
definePageMeta({
  permission: 'user_acceptance:read',
  navigation: {
    section: 'project',
    label: 'User Acceptance',
    icon: 'i-lucide-clipboard-check',
    order: 50,
  },
  // The requirement library is all there is so far.
  redirect: (to) => `${to.path.replace(/\/$/, '')}/requirements`,
})
</script>

<template>
  <NuxtPage />
</template>
