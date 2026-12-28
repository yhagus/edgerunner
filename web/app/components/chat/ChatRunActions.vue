<script setup lang="ts">
const props = defineProps<{ run: TestRun }>()
const { can } = useProjectPermissions()
const draft = computed(() => (can('test_runs:create') ? draftForRerun(props.run) : undefined))
const { data, error, refresh } = useTestRunArtifacts(() => props.run)
const video = computed(() => data.value?.find((file) => viewerOf(file) === 'video'))
const trace = computed(() => data.value?.find((file) => viewerOf(file) === 'trace'))
const transcript = computed(() => data.value?.find(isPrivateArtifact))
const watching = ref(false)
</script>

<template>
  <div class="space-y-2 pb-3 ps-1 text-sm">
    <template v-if="!isActiveTestRun(run)">
      <RequestError
        v-if="error"
        title="Could not load recordings"
        :error="error"
        @retry="refresh()"
      />
      <p v-else-if="data && !video && !trace" class="text-muted">
        No video or trace is available for this run.
      </p>
    </template>
    <div class="flex flex-wrap items-center gap-2">
      <TestRunModal :run="run" :video="video" :watching="watching" />
      <UButton
        v-if="video"
        :label="watching ? 'Hide video' : 'Replay video'"
        icon="i-lucide-video"
        size="sm"
        @click="watching = !watching"
      />
      <UButton
        v-if="trace"
        label="View trace"
        icon="i-lucide-route"
        size="sm"
        color="neutral"
        variant="outline"
        :to="testArtifactLink(run.projectId, run.id, trace.id)"
      />
      <UButton
        v-if="transcript"
        label="Agent transcript"
        icon="i-lucide-scroll-text"
        size="sm"
        color="neutral"
        variant="outline"
        :to="testArtifactLink(run.projectId, run.id, transcript.id)"
      />
      <UButton
        v-if="!isActiveTestRun(run) && draft"
        label="Run again"
        icon="i-lucide-rotate-cw"
        size="sm"
        color="neutral"
        variant="outline"
        :to="newTestRunLink(run.projectId, draft)"
      />
      <UButton
        label="Open run"
        trailing-icon="i-lucide-arrow-up-right"
        size="sm"
        color="neutral"
        variant="ghost"
        :to="testRunLink(run.projectId, run.id)"
      />
    </div>
  </div>
</template>
