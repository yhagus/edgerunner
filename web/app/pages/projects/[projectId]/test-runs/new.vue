<script setup lang="ts">
/** The launch form. `newTestRunLink` fills it in. */
definePageMeta({ permission: 'test_runs:create' })

const route = useRoute()
const { projectId } = useTestRuns()
const { environments, error } = useTargetEnvironments()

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
        Playwright runs the latest Test Specs against a Target Environment, without the agent.
      </p>
    </header>

    <RequestError
      v-if="error"
      title="The Target Environments could not load"
      :error="error"
      @retry="refreshNuxtData(`environment-choices-${projectId}`)"
    />
    <div v-else-if="!environments" role="status" aria-label="Loading the form">
      <USkeleton class="h-64 w-full" />
    </div>
    <UEmpty
      v-else-if="environments.length === 0"
      variant="outline"
      icon="i-lucide-server"
      title="This Project has no Target Environment yet"
      description="Tests always run against a live deployment. Add where this product is published first."
      :actions="[
        {
          label: 'Environments',
          color: 'neutral',
          variant: 'outline',
          to: `/projects/${projectId}/environments`,
        },
      ]"
    />
    <TestRunForm v-else :environments="environments" :draft="draft" @launched="handleLaunched" />
  </div>
</template>
