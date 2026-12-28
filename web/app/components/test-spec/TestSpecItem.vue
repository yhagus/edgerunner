<script setup lang="ts">
/** One Test Spec: its kind and tags, and the Scenarios that it implements. */
const props = defineProps<{
  testSpec: IndexedTestSpec
  /** The tags that the list is narrowed down to. A Test Run runs only tests with one of them. */
  tags?: string[]
}>()

const { can } = useProjectPermissions()
const { linkTo, projectId } = useQaAssets()
const headingId = useId()

const kind = computed(() =>
  isTestSpecKind(props.testSpec.kind) ? testSpecKinds[props.testSpec.kind] : undefined,
)
const scenarios = computed(() => props.testSpec.scenarios.filter(({ exists }) => exists))
const problems = computed(() => testSpecProblemTexts(props.testSpec.problems))
const runLink = computed(() => {
  const { path } = props.testSpec
  const mode = isApiTestSpec(path) ? 'api_only' : 'ui_headless'
  return newTestRunLink(projectId, { mode, files: [path], tags: props.tags })
})
</script>

<template>
  <li :aria-labelledby="headingId" class="flex items-start justify-between gap-4 p-4 text-sm">
    <div class="min-w-0 space-y-1.5">
      <h2 :id="headingId">
        <ULink
          :to="linkTo({ path: testSpec.path })"
          class="font-mono text-xs font-medium break-all text-highlighted hover:underline"
          >{{ testSpec.path }}</ULink
        >
      </h2>
      <div class="flex flex-wrap items-center gap-x-3 gap-y-1">
        <span v-if="kind" class="flex items-center gap-1 text-muted">
          <UIcon :name="kind.icon" class="size-4 shrink-0" />
          {{ kind.label }}
        </span>
        <span class="text-muted">{{ testCountText(testSpec.testCount) }}</span>
        <TestTagList :tags="testSpec.tags" />
      </div>
      <div v-if="scenarios.length > 0" class="flex flex-wrap gap-x-2 text-muted">
        Implements
        <ULink
          v-for="{ path } in scenarios"
          :key="path"
          :to="linkTo({ path })"
          class="break-all underline hover:no-underline"
          >{{ path }}</ULink
        >
      </div>
      <p v-for="problem in problems" :key="problem" class="text-muted">{{ problem }}</p>
    </div>
    <UButton
      v-if="can('test_runs:create')"
      label="Run"
      :aria-label="`Run ${testSpec.path}`"
      icon="i-lucide-play"
      color="neutral"
      variant="outline"
      class="shrink-0"
      :to="runLink"
    />
  </li>
</template>
