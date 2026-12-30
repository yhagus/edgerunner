<script setup lang="ts">
/** What a request for automatic checks started, and why the rest was left out. */
defineProps<{ result: AutomaticCheckResult; choices: RuleChoice[] }>()

const { can } = useProjectPermissions()
const projectId = useProject().value.id
</script>

<template>
  <section
    aria-label="Automatic checks"
    aria-live="polite"
    class="space-y-2 rounded-md border border-default p-3 text-sm"
  >
    <p>
      Test Runs started: {{ result.started.length }}. A run records no result; you propose and
      confirm it.
    </p>
    <ul v-if="result.started.length > 0">
      <li v-for="check in result.started" :key="check.testRunId">
        <ULink
          v-if="can('test_runs:read')"
          :to="testRunLink(projectId, check.testRunId)"
          class="underline"
        >
          Started Test Run
        </ULink>
        <span v-else>Started Test Run</span>
      </li>
    </ul>
    <ul v-if="result.excluded.length > 0" aria-label="Left out">
      <li v-for="left in result.excluded" :key="left.criterionId" class="wrap-anywhere">
        {{
          choices.find(({ criterionId }) => criterionId === left.criterionId)?.text ??
          'A removed criterion'
        }}: {{ exclusionLabel(left.reason) }}
      </li>
    </ul>
  </section>
</template>
