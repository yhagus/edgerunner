<script setup lang="ts">
/** The files that a Test Run left, and those that could not be stored. */
const props = defineProps<{ run: TestRun }>()

const { data: artifacts, error, refresh } = useTestRunArtifacts(() => props.run)
const groups = computed(() => groupTestArtifacts(artifacts.value ?? []))

/** They all expire at about the same time. */
const expiresAt = computed(
  () =>
    (artifacts.value ?? [])
      .map((artifact) => artifact.expiresAt)
      .filter((time) => time !== null)
      .toSorted()[0],
)
</script>

<template>
  <UEmpty
    v-if="isActiveTestRun(run)"
    variant="outline"
    icon="i-lucide-package"
    title="No Test Artifacts yet"
    description="Reports, traces, videos, screenshots and logs appear here once the Test Run is over."
  />
  <RequestError
    v-else-if="error"
    title="The Test Artifacts could not load"
    :error="error"
    @retry="refresh()"
  />
  <div v-else-if="!artifacts" role="status" aria-label="Loading the Test Artifacts">
    <USkeleton class="h-32 w-full" />
  </div>
  <div v-else class="space-y-5">
    <template v-if="groups.length > 0">
      <TestArtifactSecretsNotice v-if="(artifacts ?? []).some(canShowSecrets)" />
      <TestArtifactGroup
        v-for="group in groups"
        :key="group.label"
        :group="group"
        :project-id="run.projectId"
        :run-id="run.id"
      />
      <p v-if="expiresAt" class="text-sm text-muted">
        Kept until <NuxtTime :datetime="expiresAt" date-style="medium" />. The results of the Test
        Run stay.
      </p>
    </template>
    <UEmpty
      v-else
      variant="outline"
      icon="i-lucide-archive-x"
      title="No Test Artifacts are stored"
      description="They have expired, or the Test Run left none. Its results stay."
    />
    <TestRunOmittedArtifacts v-if="run.omittedArtifactCount > 0" :run="run" />
  </div>
</template>
