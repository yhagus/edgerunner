<script setup lang="ts">
definePageMeta({
  permission: 'personal_auth_profiles:read',
  navigation: {
    section: 'account',
    label: 'Personal credentials',
    icon: 'i-lucide-key-square',
    order: 20,
  },
})
</script>

<template>
  <AuthProfilePage scope="personal" />
</template>
