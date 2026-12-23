<script setup lang="ts">
definePageMeta({
  permission: 'shared_auth_profiles:read',
  navigation: {
    section: 'administration',
    label: 'Shared Auth Profiles',
    icon: 'i-lucide-key-round',
    order: 30,
  },
})
</script>

<template>
  <AuthProfilePage scope="shared" />
</template>
