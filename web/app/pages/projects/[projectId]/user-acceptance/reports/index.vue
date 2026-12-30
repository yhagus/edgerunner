<script setup lang="ts">
/** The report drafts of the Project, private to it. */
definePageMeta({ permission: 'user_acceptance:read' })
</script>

<template>
  <AcceptanceReportList />
</template>
