<script setup lang="ts">
/** Shows the severity or the status of a QA Finding. */
const props = defineProps<{ severity?: string; status?: string }>()

const badge = computed(() => {
  if (isQaFindingSeverity(props.severity)) return qaFindingSeverities[props.severity]
  if (isQaFindingStatus(props.status)) return qaFindingStatuses[props.status]
  return undefined
})
</script>

<template>
  <UBadge v-if="badge" v-bind="badge" variant="subtle" />
</template>
