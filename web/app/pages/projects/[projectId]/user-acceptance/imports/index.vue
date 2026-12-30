<script setup lang="ts">
/** What the agent suggested to the user, and whether it is still working on it. */
definePageMeta({ permission: 'user_acceptance:create' })
</script>

<template>
  <AcceptanceImportList />
</template>
