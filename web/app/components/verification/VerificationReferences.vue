<script setup lang="ts">
/** The Test Runs, Test Artifacts and QA Findings that a check cites. */
defineProps<{ references: EvidenceReference[] }>()

const { can } = useProjectPermissions()
const projectId = useProject().value.id

/** Absent for evidence that is gone or that the user may not open. */
function linkTo({ kind, id, testRunId, available }: EvidenceReference): string | undefined {
  if (!available) return undefined
  if (kind === 'qa_finding') {
    return can('qa_findings:read') ? qaFindingLink(projectId, id) : undefined
  }
  if (!can('test_runs:read')) return undefined
  return kind === 'test_artifact'
    ? testArtifactLink(projectId, testRunId, id)
    : testRunLink(projectId, testRunId)
}

/** A run is named by its mode. The other names are what their authors wrote. */
function nameOf({ kind, name, status }: EvidenceReference): string {
  if (kind !== 'test_run') return name
  const label = isTestRunStatus(status) ? testRunStatuses[status].label : status
  return `${testRunMode(name).label}, ${label.toLowerCase()}`
}
</script>

<template>
  <ul aria-label="Cited evidence" class="space-y-1">
    <li v-for="reference in references" :key="reference.id" class="wrap-anywhere">
      {{ evidenceKindLabel(reference.kind) }}:
      <ULink v-if="linkTo(reference)" :to="linkTo(reference)" class="underline">
        {{ nameOf(reference) }}
      </ULink>
      <span v-else>{{ nameOf(reference) }}</span>
      <span v-if="!reference.available" class="text-muted"> (unavailable: expired or deleted)</span>
    </li>
  </ul>
</template>
