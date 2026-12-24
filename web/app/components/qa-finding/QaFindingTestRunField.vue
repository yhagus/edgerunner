<script setup lang="ts">
import { describeError } from '~/api/api-error'

/** Chooses one of the latest Test Runs. An older one that is linked already can stay. */
const props = defineProps<{ testRun?: QaFindingTestRun }>()
const emit = defineEmits<{ change: [run: TestRun | undefined] }>()

const listedRuns = 50
const noRun = 'none'

const { listRuns, projectId } = useTestRuns()
const { data: runs, error } = useAsyncData(`test-run-choices-${projectId}`, () =>
  listRuns({ page: 1, limit: listedRuns }),
)

const items = computed(() => {
  const latest = (runs.value?.items ?? []).map((run) => ({
    value: run.id,
    label: qaFindingTestRunLabel(run),
    description: `${testRunSelection(run)} on ${run.environment.name}`,
    icon: isTestRunStatus(run.status) ? testRunStatuses[run.status].icon : undefined,
  }))
  const { testRun: current } = props
  const isListed = latest.some(({ value }) => value === current?.id)
  return [
    { value: noRun, label: 'None' },
    ...(current && !isListed ? [{ value: current.id, label: qaFindingTestRunLabel(current) }] : []),
    ...latest,
  ]
})

const help = computed(() => {
  if (props.testRun && !props.testRun.available) return 'This Test Run no longer exists.'
  const isIncomplete = (runs.value?.total ?? 0) > listedRuns
  return isIncomplete
    ? `The latest ${listedRuns} are listed. To link an older one, open it and choose "New QA Finding".`
    : undefined
})

function choose(id: string) {
  if (id === (props.testRun?.id ?? noRun)) return
  emit(
    'change',
    runs.value?.items.find((run) => run.id === id),
  )
}
</script>

<template>
  <UFormField label="Test Run" name="testRunId" :help="help">
    <USelectMenu
      :model-value="testRun?.id ?? noRun"
      :items="items"
      value-key="value"
      :filter-fields="['label', 'description']"
      icon="i-lucide-play"
      :search-input="{ placeholder: 'Find a Test Run' }"
      class="w-full sm:w-96"
      @update:model-value="choose"
    />
    <p v-if="error" role="alert" class="mt-1 text-sm text-error">
      The Test Runs could not load. {{ describeError(error) }}
    </p>
  </UFormField>
</template>
