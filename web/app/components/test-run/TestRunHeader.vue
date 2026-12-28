<script setup lang="ts">
import { describeError } from '~/api/api-error'

/** Names a Test Run, and lets the user cancel it, launch or save the same again or report a defect. */
const props = defineProps<{ run: TestRun; cancel: () => Promise<void> }>()

const toast = useToast()
const { can } = useProjectPermissions()
const { profile } = useSession()

const controlNote = computed(() => testRunControlNote(props.run, profile.value?.id))
const mayCancel = computed(
  () => props.run.canControl && isActiveTestRun(props.run) && can('test_runs:cancel'),
)

const cancelling = ref(false)
const isStopping = computed(() => cancelling.value || Boolean(props.run.cancelRequestedAt))

async function handleCancel() {
  cancelling.value = true
  try {
    await props.cancel()
  } catch (error) {
    toast.add({
      title: 'The Test Run was not cancelled',
      description: describeError(error, testRunErrors),
      color: 'error',
    })
  } finally {
    cancelling.value = false
  }
}

/** What the form starts with. An exploration by the agent cannot be launched there. */
const relaunchDraft = computed((): TestRunDraft | undefined => {
  const { mode, environment, authState, files, tags, retries, slowMotionMs, refs } = props.run
  const capture = captureChoicesOf(props.run.capture)
  if (!can('test_runs:create') || !isLaunchMode(mode)) return undefined
  const branchOverrides = Object.fromEntries(
    refs
      .filter(({ source }) => source === 'override')
      .map(({ repositoryId, ref: name }) => [repositoryId, name]),
  )
  const settings = { authState, files, tags, retries, slowMotionMs, capture, branchOverrides }
  return {
    mode,
    targetEnvironmentId: environment.id,
    targetEnvironmentName: environment.name,
    ...settings,
  }
})
</script>

<template>
  <header class="flex flex-wrap items-start justify-between gap-3">
    <div class="min-w-0 space-y-1">
      <div class="flex flex-wrap items-center gap-2">
        <h2 class="text-lg font-semibold wrap-anywhere text-highlighted">
          {{ testRunSelection(run) }}
        </h2>
        <TestRunStatusBadge :run="run" announces-changes />
      </div>
      <p class="text-sm text-muted">
        {{ testRunMode(run.mode).label }} on {{ run.environment.name }} · launched
        <NuxtTime :datetime="run.createdAt" relative numeric="auto" title />
        <TestRunLauncher :run="run" class="ms-1" />
      </p>
      <p v-if="controlNote" class="text-sm text-muted">{{ controlNote }}</p>
    </div>
    <div class="flex flex-wrap gap-2">
      <UButton
        v-if="!isActiveTestRun(run) && can('qa_findings:create')"
        label="New QA Finding"
        icon="i-lucide-bug"
        color="neutral"
        variant="outline"
        :to="newQaFindingLink(run.projectId, { testRunId: run.id })"
      />
      <UButton
        v-if="
          !isActiveTestRun(run) && !run.runPresetName && relaunchDraft && can('run_presets:create')
        "
        label="Save as Run Preset"
        icon="i-lucide-bookmark-plus"
        color="neutral"
        variant="outline"
        :to="newRunPresetLink(run.projectId, relaunchDraft)"
      />
      <UButton
        v-if="mayCancel"
        :label="isStopping ? 'Stopping…' : 'Cancel Test Run'"
        icon="i-lucide-ban"
        color="error"
        variant="outline"
        :disabled="isStopping"
        @click="handleCancel"
      />
      <UButton
        v-else-if="!isActiveTestRun(run) && relaunchDraft"
        label="Run again"
        icon="i-lucide-rotate-cw"
        color="neutral"
        variant="outline"
        :to="newTestRunLink(run.projectId, relaunchDraft)"
      />
    </div>
  </header>
</template>
