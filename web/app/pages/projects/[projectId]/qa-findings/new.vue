<script setup lang="ts">
/** The form of a new QA Finding. `newQaFindingLink` fills it in. */
definePageMeta({ permission: 'qa_findings:create' })

const route = useRoute()
const toast = useToast()
const { createFinding, projectId } = useQaFindings()
const { data: draft, error, refresh } = useDraftedQaFinding(qaFindingDraftOf(route.query))

async function save(input: QaFindingInput) {
  const { id } = await createFinding(newQaFindingBody(input))
  toast.add({ title: 'Created the QA Finding', color: 'success' })
  return id
}
</script>

<template>
  <div class="max-w-3xl space-y-4">
    <header>
      <UButton
        :to="qaFindingsLink(projectId)"
        label="All QA Findings"
        icon="i-lucide-arrow-left"
        color="neutral"
        variant="link"
        class="-ml-2.5"
      />
      <h2 class="mt-3 text-lg font-semibold text-highlighted">New QA Finding</h2>
      <p class="text-sm text-muted">
        Describe a defect so that a developer can reproduce it without asking you.
      </p>
    </header>

    <RequestError
      v-if="error"
      title="What this link refers to could not load"
      :error="error"
      @retry="refresh()"
    />
    <div v-else-if="!draft" role="status" aria-label="Loading the form">
      <USkeleton class="h-64 w-full" />
    </div>
    <QaFindingForm v-else :initial="draft" submit-label="Create QA Finding" :save="save" />
  </div>
</template>
