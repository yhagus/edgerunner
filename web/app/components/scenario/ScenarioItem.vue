<script setup lang="ts">
/** One Scenario: its cases by classification and the Test Specs that implement it. */
const props = defineProps<{
  scenario: Scenario
  /** What the index knows about the Test Specs, by path. */
  testSpecs: ReadonlyMap<string, IndexedTestSpec>
  /** The tags that the list is narrowed down to. A Test Run runs only tests with one of them. */
  tags?: string[]
}>()

const { can } = usePermissions()
const { linkTo, projectId } = useQaAssets()
const headingId = useId()

const caseGroups = computed(() => groupCases(props.scenario.cases))
const problems = computed(() => scenarioProblemTexts(props.scenario.problems))

const linkedSpecs = computed(() =>
  props.scenario.testSpecs.map(({ path, exists }) => {
    const spec = props.testSpecs.get(path)
    return {
      path,
      exists,
      tags: spec?.tags ?? [],
      problems: testSpecProblemTexts(spec?.problems ?? []),
    }
  }),
)

/** Starts the launch form with the Test Specs that are there. */
const testRunLinkOfSpecs = computed(() => {
  const files = linkedSpecs.value.filter(({ exists }) => exists).map(({ path }) => path)
  if (files.length === 0 || !can('test_runs:create')) return undefined
  const mode = files.every(isApiTestSpec) ? 'api_only' : 'ui_headless'
  return newTestRunLink(projectId, { mode, files, tags: props.tags })
})
</script>

<template>
  <li :aria-labelledby="headingId" class="space-y-3 p-4 text-sm">
    <div class="flex items-start justify-between gap-4">
      <div class="min-w-0">
        <h2 :id="headingId" class="text-base">
          <ULink
            :to="linkTo({ path: scenario.path })"
            class="font-medium wrap-anywhere text-highlighted hover:underline"
          >
            {{ scenario.title }}
          </ULink>
        </h2>
        <p class="font-mono text-xs break-all text-muted">{{ scenario.path }}</p>
      </div>
      <UButton
        v-if="testRunLinkOfSpecs"
        label="Run"
        :aria-label="`Run the Test Specs of ${scenario.title}`"
        icon="i-lucide-play"
        color="neutral"
        variant="outline"
        class="shrink-0"
        :to="testRunLinkOfSpecs"
      />
    </div>

    <div class="grid gap-x-8 gap-y-3 lg:grid-cols-2">
      <section aria-label="Cases" class="min-w-0 space-y-2">
        <p v-if="caseGroups.length === 0" class="text-muted">It has no cases.</p>
        <div
          v-for="{ classification, cases } in caseGroups"
          :key="classification ?? 'none'"
          class="grid gap-x-3 gap-y-1 sm:grid-cols-[6.5rem_minmax(0,1fr)]"
        >
          <div>
            <UBadge
              :label="classification ? caseClassifications[classification].label : 'Unclassified'"
              :color="classification ? caseClassifications[classification].color : 'neutral'"
              variant="subtle"
            />
          </div>
          <ul role="list" class="space-y-0.5">
            <li v-for="{ title, line } in cases" :key="line">
              <ULink
                :to="linkTo({ path: scenario.path, lines: { start: line, end: line } })"
                class="wrap-anywhere text-default hover:underline"
                >{{ title }}</ULink
              >
            </li>
          </ul>
        </div>
      </section>

      <section aria-label="Test Specs" class="min-w-0">
        <p v-if="linkedSpecs.length === 0" class="text-muted">
          No Test Spec implements it yet. Name its path in the Scenario, or the path of the Scenario
          in a comment of the Test Spec.
        </p>
        <ul v-else role="list" class="space-y-2">
          <li v-for="spec in linkedSpecs" :key="spec.path">
            <ULink
              v-if="spec.exists"
              :to="linkTo({ path: spec.path })"
              class="font-mono text-xs break-all text-highlighted underline hover:no-underline"
              >{{ spec.path }}</ULink
            >
            <template v-else>
              <span class="font-mono text-xs break-all">{{ spec.path }}</span>
              <span class="text-muted"> does not exist yet</span>
            </template>
            <span v-if="spec.tags.length > 0" class="ms-2 inline-flex flex-wrap gap-1">
              <UBadge
                v-for="tag in spec.tags"
                :key="tag"
                :label="tag"
                color="neutral"
                variant="outline"
                size="sm"
              />
            </span>
            <p v-for="problem in spec.problems" :key="problem" class="text-muted">{{ problem }}</p>
          </li>
        </ul>
      </section>
    </div>

    <p v-for="problem in problems" :key="problem" class="flex items-start gap-1.5">
      <UIcon name="i-lucide-triangle-alert" class="mt-0.5 shrink-0 text-warning" />
      <span>{{ problem }}</span>
    </p>
  </li>
</template>
