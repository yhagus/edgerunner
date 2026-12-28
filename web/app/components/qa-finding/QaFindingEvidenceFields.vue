<script setup lang="ts">
/** The Test Run that shows a defect, and those of its Test Artifacts that do. */
const testRun = defineModel<QaFindingInput['testRun']>('testRun', { required: true })
const environment = defineModel<QaFindingInput['environment']>('environment', { required: true })
const artifacts = defineModel<QaFindingArtifact[]>('artifacts', { required: true })

const { can } = useProjectPermissions()

function handleRunChange(run: TestRun | undefined) {
  artifacts.value = []
  testRun.value = undefined
  if (!run) return
  const linked = linkedTestRun(run)
  testRun.value = linked.testRun
  environment.value = linked.environment
}
</script>

<template>
  <fieldset v-if="can('test_runs:read')" class="space-y-3">
    <legend class="text-sm font-medium">Evidence</legend>
    <QaFindingTestRunField :test-run="testRun" @change="handleRunChange" />
    <QaFindingArtifactField
      v-if="testRun"
      :key="testRun.id"
      v-model="artifacts"
      :test-run="testRun"
    />
  </fieldset>
</template>
