<script setup lang="ts">
/** Shows where a Test Run stands, and announces changes. */
const props = defineProps<{
  run: Pick<TestRun, 'status'> & Partial<Pick<TestRun, 'cancelRequestedAt'>>
}>()

const badge = computed(() => {
  const { status, cancelRequestedAt } = props.run
  const known = isTestRunStatus(status) ? testRunStatuses[status] : testRunStatuses.error
  return status === 'running' && cancelRequestedAt ? { ...known, label: 'Cancelling' } : known
})
</script>

<template>
  <span role="status">
    <UBadge
      v-bind="badge"
      variant="subtle"
      :ui="{ leadingIcon: run.status === 'running' ? 'motion-safe:animate-spin' : '' }"
    />
  </span>
</template>
