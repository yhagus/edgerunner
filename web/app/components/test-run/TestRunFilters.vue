<script setup lang="ts">
/** Narrows down the history of Test Runs. The query of the page holds the choices. */
const props = defineProps<{ filter: TestRunFilter }>()

const route = useRoute()
const router = useRouter()
const { environments } = useTargetEnvironments()
const { projectId } = useTestRuns()

/** USelect takes no empty value. */
const anyValue = 'any'

const statusItems = [
  { label: 'Any status', value: anyValue },
  ...Object.entries(testRunStatuses).map(([value, { label, icon }]) => ({ label, icon, value })),
]
const modeItems = [
  { label: 'Any mode', value: anyValue },
  ...[...Object.keys(launchModes), 'exploratory'].map((value) => ({
    ...testRunMode(value),
    value,
  })),
]
const environmentItems = computed(() => [
  { label: 'Any Target Environment', value: anyValue },
  ...(environments.value ?? []).map(({ id, name }) => ({ label: name, value: id })),
])

const { can } = usePermissions()
const { listPresets } = useRunPresets()
const { listSchedules } = useScheduledRuns()
const { data: presets } = useAsyncData(`preset-choices-${projectId}`, async () =>
  can('run_presets:read') ? listPresets() : [],
)
const { data: schedules } = useAsyncData(`schedule-choices-${projectId}`, async () =>
  can('scheduled_runs:read') ? listSchedules() : [],
)
const presetItems = computed(() =>
  originItems('Run Preset', presets.value ?? [], props.filter.runPresetId),
)
const scheduleItems = computed(() =>
  originItems('Scheduled Run', schedules.value ?? [], props.filter.scheduledRunId),
)

/** The choices of a filter that a Project without such records does not need. */
function originItems(kind: string, records: { id: string; name: string }[], chosenId?: string) {
  const items = records.map(({ id, name }) => ({ label: name, value: id }))
  if (chosenId && !records.some(({ id }) => id === chosenId)) {
    items.push({ label: `Deleted ${kind}`, value: chosenId })
  }
  return items.length > 0 ? [{ label: `Any ${kind}`, value: anyValue }, ...items] : []
}

type FilterName = 'status' | 'mode' | 'environment' | 'preset' | 'schedule'

function choose(name: FilterName, value: string) {
  const { page: _firstPageAgain, ...query } = route.query
  void router.replace({ query: { ...query, [name]: value === anyValue ? undefined : value } })
}

const threadId = computed(() => props.filter.chatThreadId)
</script>

<template>
  <div role="search" aria-label="Test Runs" class="flex min-w-0 flex-wrap items-center gap-2">
    <USelect
      :model-value="filter.status ?? anyValue"
      :items="statusItems"
      aria-label="Status"
      class="w-32"
      @update:model-value="(value) => choose('status', value)"
    />
    <USelect
      :model-value="filter.mode ?? anyValue"
      :items="modeItems"
      aria-label="Mode"
      class="w-40"
      @update:model-value="(value) => choose('mode', value)"
    />
    <USelect
      :model-value="filter.targetEnvironmentId ?? anyValue"
      :items="environmentItems"
      aria-label="Target Environment"
      class="w-48"
      @update:model-value="(value) => choose('environment', value)"
    />
    <USelect
      v-if="presetItems.length > 0"
      :model-value="filter.runPresetId ?? anyValue"
      :items="presetItems"
      aria-label="Run Preset"
      class="w-36"
      @update:model-value="(value) => choose('preset', value)"
    />
    <USelect
      v-if="scheduleItems.length > 0"
      :model-value="filter.scheduledRunId ?? anyValue"
      :items="scheduleItems"
      aria-label="Scheduled Run"
      class="w-40"
      @update:model-value="(value) => choose('schedule', value)"
    />
    <p v-if="threadId" class="flex items-center gap-1 text-sm text-muted">
      <QaAssetChatThread :thread-id="threadId" />
      <UButton
        icon="i-lucide-x"
        color="neutral"
        variant="ghost"
        aria-label="Show the Test Runs of all Chat Threads"
        :to="testRunsLink(projectId)"
      />
    </p>
  </div>
</template>
