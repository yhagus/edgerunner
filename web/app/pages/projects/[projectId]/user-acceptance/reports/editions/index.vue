<script setup lang="ts">
/** The issued revisions of the Project, or of the review in the address. */
definePageMeta({ permission: 'user_acceptance:read' })
</script>

<template>
  <AcceptanceReportEditionList />
</template>
