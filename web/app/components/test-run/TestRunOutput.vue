<script setup lang="ts">
/** What Playwright and the tests printed: live while the run goes on, then the stored log. */
const props = defineProps<{ run: TestRun; progress: TestRunProgress }>()

const { data: artifacts, error, refresh } = useTestRunArtifacts(() => props.run)
const runLog = computed(() => artifacts.value?.find(({ name }) => name === runLogName))
</script>

<template>
  <TestRunLiveLog v-if="isActiveTestRun(run)" :lines="progress.log" />
  <RequestError
    v-else-if="error"
    title="The output could not load"
    :error="error"
    @retry="refresh()"
  />
  <div v-else-if="!artifacts" role="status" aria-label="Loading the output">
    <USkeleton class="h-48 w-full" />
  </div>
  <div
    v-else-if="runLog"
    class="flex h-[32rem] flex-col overflow-hidden rounded-md border border-default"
  >
    <TestArtifactText :artifact="runLog" />
  </div>
  <UEmpty
    v-else
    variant="outline"
    icon="i-lucide-square-terminal"
    title="No output is stored"
    description="Nothing was printed, or the log has expired."
  />
</template>
