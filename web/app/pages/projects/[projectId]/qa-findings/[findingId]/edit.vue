<script setup lang="ts">
/** Edits a QA Finding. */
definePageMeta({ permission: 'qa_findings:update' })

const toast = useToast()
const findingId = String(useRoute().params.findingId)
const { projectId, readFinding, updateFinding } = useQaFindings()

const {
  data: initial,
  error,
  refresh,
} = useAsyncData(`qa-finding-edit-${projectId}-${findingId}`, async () =>
  inputOfQaFinding(await readFinding(findingId)),
)

async function save(input: QaFindingInput) {
  if (!initial.value) return findingId
  await updateFinding(findingId, qaFindingChanges(initial.value, input))
  toast.add({ title: 'Saved the QA Finding', color: 'success' })
  return findingId
}
</script>

<template>
  <div class="max-w-3xl space-y-4">
    <header>
      <UButton
        :to="qaFindingLink(projectId, findingId)"
        label="Back to the QA Finding"
        icon="i-lucide-arrow-left"
        color="neutral"
        variant="link"
        class="-ml-2.5"
      />
      <h2 class="mt-3 text-lg font-semibold text-highlighted">Edit QA Finding</h2>
    </header>

    <RequestError
      v-if="error"
      title="The QA Finding could not load"
      :error="error"
      @retry="refresh()"
    />
    <div v-else-if="!initial" role="status" aria-label="Loading the QA Finding">
      <USkeleton class="h-64 w-full" />
    </div>
    <QaFindingForm v-else :initial="initial" submit-label="Save changes" :save="save" />
  </div>
</template>
