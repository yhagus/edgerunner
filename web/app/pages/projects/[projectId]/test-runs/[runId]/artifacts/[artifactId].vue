<script setup lang="ts">
/** Shows one Test Artifact of a Test Run. */
definePageMeta({ permission: 'test_runs:read' })

const { params } = useRoute()
const { can } = useProjectPermissions()
const { listArtifacts, projectId } = useTestRuns()
const runId = String(params.runId)
const artifactId = String(params.artifactId)

const {
  data: artifacts,
  error,
  refresh,
} = useAsyncData(`test-run-artifacts-${runId}`, () => listArtifacts(runId))
/** An expired Test Artifact is not in the list. */
const artifact = computed(() => artifacts.value?.find(({ id }) => id === artifactId))

const runLink = { path: testRunLink(projectId, runId), query: { tab: 'artifacts' } }
</script>

<template>
  <div class="flex min-h-[36rem] flex-1 flex-col gap-3">
    <UButton
      :to="runLink"
      label="Artifacts of the Test Run"
      icon="i-lucide-arrow-left"
      color="neutral"
      variant="link"
      class="-ml-2.5 self-start"
    />
    <RequestError
      v-if="error"
      title="The Test Artifact could not load"
      :error="error"
      @retry="refresh()"
    />
    <USkeleton
      v-else-if="!artifacts"
      role="status"
      aria-label="Loading the Test Artifact"
      class="flex-1"
    />
    <UEmpty
      v-else-if="!artifact"
      role="alert"
      variant="outline"
      icon="i-lucide-archive-x"
      title="This Test Artifact no longer exists"
      description="The platform deletes Test Artifacts after some time. The results of the Test Run stay."
    />
    <template v-else>
      <header class="flex flex-wrap items-start justify-between gap-2">
        <div class="min-w-0">
          <h2 class="font-semibold break-all text-highlighted">
            {{ testArtifactTitle(artifact) }}
          </h2>
          <p class="text-sm text-muted">
            {{ byteSize(artifact.size)
            }}<template v-if="artifact.expiresAt">
              · kept until <NuxtTime :datetime="artifact.expiresAt" date-style="medium" /></template
            ><template v-if="isPrivateArtifact(artifact)">
              · from your Chat Thread, so only you can see it</template
            >
          </p>
        </div>
        <div class="flex flex-wrap gap-2">
          <UButton
            v-if="can('qa_findings:create') && !isPrivateArtifact(artifact)"
            label="New QA Finding"
            icon="i-lucide-bug"
            color="neutral"
            variant="outline"
            :to="newQaFindingLink(projectId, { testRunId: runId, artifactIds: [artifactId] })"
          />
          <TestArtifactDownload :artifact="artifact" />
        </div>
      </header>
      <TestArtifactSecretsNotice v-if="canShowSecrets(artifact)" />
      <section
        :aria-label="testArtifactTitle(artifact)"
        class="flex min-h-0 flex-1 flex-col overflow-hidden rounded-md border border-default"
      >
        <TestArtifactViewer :artifact="artifact" />
      </section>
    </template>
  </div>
</template>
