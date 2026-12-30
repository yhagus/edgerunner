<script setup lang="ts">
import { describeError } from '~/api/api-error'

/** Chooses the Test Runs, Test Artifacts and QA Findings that support a check. */
const cited = defineModel<CitedEvidence>({ required: true })

const listed = 100
const { can } = useProjectPermissions()
const { listRuns, listArtifacts, projectId } = useTestRuns()
const { listFindings } = useQaFindings()
const mayCiteRuns = computed(() => can('test_runs:read'))
const mayCiteFindings = computed(() => can('qa_findings:read'))

const { data: runs, error: runsError } = useAsyncData(`evidence-runs-${projectId}`, async () =>
  mayCiteRuns.value ? (await listRuns({ page: 1, limit: listed })).items : [],
)
const { data: artifacts, error: artifactsError } = useAsyncData(
  `evidence-artifacts-${projectId}-${useId()}`,
  async () => {
    const stored = await Promise.all(
      cited.value.testRunIds.map(async (testRunId) =>
        (await listArtifacts(testRunId)).map((artifact) => ({ ...artifact, testRunId })),
      ),
    )
    return stored.flat().filter((artifact) => !isPrivateArtifact(artifact))
  },
  { watch: [() => cited.value.testRunIds] },
)
const { data: findings, error: findingsError } = useAsyncData(
  `evidence-findings-${projectId}`,
  async () => (mayCiteFindings.value ? (await listFindings({ page: 1, limit: listed })).items : []),
)
const error = computed(() => runsError.value ?? artifactsError.value ?? findingsError.value)

const runItems = computed(() =>
  (runs.value ?? [])
    .filter((run) => !isActiveTestRun(run))
    .map((run) => ({
      value: run.id,
      label: qaFindingTestRunLabel(run),
      description: `${testRunSelection(run)} on ${run.environment.name}`,
    })),
)
const artifactItems = computed(() =>
  (artifacts.value ?? []).map((artifact) => ({
    value: artifact.id,
    label: testArtifactTitle(artifact),
  })),
)
const findingItems = computed(() =>
  (findings.value ?? []).map(({ id, title }) => ({ value: id, label: title })),
)

/** An artifact stays cited only while its Test Run is chosen. */
function chooseRuns(testRunIds: string[]) {
  const kept = (artifacts.value ?? [])
    .filter(({ testRunId }) => testRunIds.includes(testRunId))
    .map(({ id }) => id)
  cited.value = {
    ...cited.value,
    testRunIds,
    artifactIds: cited.value.artifactIds.filter((id) => kept.includes(id)),
  }
}
</script>

<template>
  <div class="space-y-4">
    <p v-if="error" role="alert" class="text-sm text-error">
      The evidence could not load. {{ describeError(error) }}
    </p>
    <UFormField
      v-if="mayCiteRuns"
      label="Test Runs"
      name="testRunIds"
      :help="`Ended runs among the latest ${listed}.`"
    >
      <USelectMenu
        :model-value="cited.testRunIds"
        :items="runItems"
        multiple
        value-key="value"
        placeholder="None"
        class="w-full"
        @update:model-value="chooseRuns"
      />
    </UFormField>
    <UFormField
      v-if="cited.testRunIds.length > 0"
      label="Test Artifacts"
      name="artifactIds"
      help="Of the chosen Test Runs."
    >
      <USelectMenu
        :model-value="cited.artifactIds"
        :items="artifactItems"
        multiple
        value-key="value"
        placeholder="None"
        class="w-full"
        @update:model-value="(artifactIds) => (cited = { ...cited, artifactIds })"
      />
    </UFormField>
    <UFormField v-if="mayCiteFindings" label="QA Findings" name="findingIds">
      <USelectMenu
        :model-value="cited.findingIds"
        :items="findingItems"
        multiple
        value-key="value"
        placeholder="None"
        class="w-full"
        @update:model-value="(findingIds) => (cited = { ...cited, findingIds })"
      />
    </UFormField>
  </div>
</template>
