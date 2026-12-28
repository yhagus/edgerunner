<script setup lang="ts">
/** The Test Artifacts that show a QA Finding, also those that have expired. */
defineProps<{ finding: Pick<QaFinding, 'projectId' | 'testRun' | 'artifacts'> }>()

const { can } = useProjectPermissions()
const headingId = useId()
</script>

<template>
  <section :aria-labelledby="headingId" class="space-y-2">
    <h3 :id="headingId" class="text-xs text-muted">Test Artifacts</h3>
    <ul role="list" :aria-labelledby="headingId" class="space-y-2">
      <li v-for="artifact in finding.artifacts" :key="artifact.id">
        <ULink
          v-if="artifact.available && finding.testRun && can('test_runs:read')"
          :to="testArtifactLink(finding.projectId, finding.testRun.id, artifact.id)"
          class="break-all text-highlighted hover:underline"
          >{{ artifact.name }}</ULink
        >
        <span v-else class="break-all">{{ artifact.name }}</span>
        <p v-if="!artifact.available" class="text-muted">Expired, so it is no longer stored</p>
      </li>
    </ul>
  </section>
</template>
