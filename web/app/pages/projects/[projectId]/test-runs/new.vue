<script setup lang="ts">
/** The launch form. `newTestRunLink` fills it in. */
definePageMeta({ permission: 'test_runs:create' })

const route = useRoute()
const { projectId } = useTestRuns()

const draft = testRunDraftOf(route.query)

async function handleLaunched(run: TestRun) {
  await navigateTo(testRunLink(projectId, run.id))
}
</script>

<template>
  <div class="max-w-2xl space-y-4">
    <header>
      <UButton
        :to="testRunsLink(projectId)"
        label="All Test Runs"
        icon="i-lucide-arrow-left"
        color="neutral"
        variant="link"
        class="-ml-2.5"
      />
      <h2 class="mt-3 text-lg font-semibold text-highlighted">New Test Run</h2>
      <p class="text-sm text-muted">
        Playwright runs the latest Test Specs against a Target Environment, without the agent. It
        will belong to you, so only you can control it.
      </p>
    </header>

    <TargetEnvironmentChoices v-slot="{ environments }">
      <TestRunForm :environments="environments" :draft="draft" @launched="handleLaunched" />
    </TargetEnvironmentChoices>
  </div>
</template>
