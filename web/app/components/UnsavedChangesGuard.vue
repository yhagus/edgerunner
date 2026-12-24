<script setup lang="ts">
/** Asks before leaving the page while there are unsaved changes. */
defineProps<{ hasChanges: boolean }>()
</script>

<template>
  <LeavePageGuard
    :is-active="hasChanges"
    title="Discard unsaved changes?"
    description="What you changed on this page since the last save is lost."
    confirm-label="Discard changes"
  />
</template>
