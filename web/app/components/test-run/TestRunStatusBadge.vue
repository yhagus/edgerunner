<script setup lang="ts">
/** Shows where a Test Run stands. */
const props = defineProps<{
  run: Pick<TestRun, 'status'> & Partial<Pick<TestRun, 'cancelRequestedAt'>>
  /** Tells screen readers about changes. In a list of Test Runs, that would be too much. */
  announcesChanges?: boolean
}>()

const badge = computed(() => {
  const { status, cancelRequestedAt } = props.run
  const known = isTestRunStatus(status) ? testRunStatuses[status] : testRunStatuses.error
  return status === 'running' && cancelRequestedAt ? { ...known, label: 'Cancelling' } : known
})
</script>

<template>
  <span :role="announcesChanges ? 'status' : undefined">
    <UBadge
      v-bind="badge"
      variant="subtle"
      :ui="{ leadingIcon: run.status === 'running' ? 'motion-safe:animate-spin' : '' }"
    />
  </span>
</template>
