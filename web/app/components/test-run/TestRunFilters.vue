<script setup lang="ts">
/** Narrows down the history of Test Runs. The query of the page holds the choices. */
const props = defineProps<{ filter: TestRunFilter }>()

const route = useRoute()
const router = useRouter()
const { environments } = useTargetEnvironments()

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

function choose(name: 'status' | 'mode' | 'environment', value: string) {
  const { page: _firstPageAgain, ...query } = route.query
  void router.replace({ query: { ...query, [name]: value === anyValue ? undefined : value } })
}

const { projectId } = useTestRuns()
const threadId = computed(() => props.filter.chatThreadId)
</script>

<template>
  <div role="search" aria-label="Test Runs" class="flex min-w-0 flex-wrap items-center gap-2">
    <USelect
      :model-value="filter.status ?? anyValue"
      :items="statusItems"
      aria-label="Status"
      class="w-36"
      @update:model-value="(value) => choose('status', value)"
    />
    <USelect
      :model-value="filter.mode ?? anyValue"
      :items="modeItems"
      aria-label="Mode"
      class="w-44"
      @update:model-value="(value) => choose('mode', value)"
    />
    <USelect
      :model-value="filter.targetEnvironmentId ?? anyValue"
      :items="environmentItems"
      aria-label="Target Environment"
      class="w-48"
      @update:model-value="(value) => choose('environment', value)"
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
