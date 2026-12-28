<script setup lang="ts">
/** One QA Finding with the code and evidence that show it. */
definePageMeta({ permission: 'qa_findings:read' })

const findingId = String(useRoute().params.findingId)
const { projectId, readFinding, updateFinding } = useQaFindings()

const {
  data: finding,
  error,
  refresh,
} = useAsyncData(`qa-finding-${projectId}-${findingId}`, () => readFinding(findingId))

async function changeStatus(status: QaFindingStatus) {
  finding.value = await updateFinding(findingId, { status })
}
</script>

<template>
  <div class="space-y-6">
    <UButton
      :to="qaFindingsLink(projectId)"
      label="All QA Findings"
      icon="i-lucide-arrow-left"
      color="neutral"
      variant="link"
      class="-ml-2.5"
    />

    <RequestError
      v-if="error"
      title="The QA Finding could not load"
      :error="error"
      @retry="refresh()"
    />
    <div v-else-if="!finding" role="status" aria-label="Loading the QA Finding" class="space-y-3">
      <USkeleton class="h-10 w-full max-w-lg" />
      <USkeleton class="h-64 w-full" />
    </div>
    <template v-else>
      <QaFindingHeader :finding="finding" />
      <SharingEligibility
        :project-id="projectId"
        :source-id="findingId"
        source="finding"
        :revision="finding.status"
        :finding="finding"
      />
      <QaFindingReview
        v-if="finding.status === 'draft'"
        :finding="finding"
        :change-status="changeStatus"
      />
      <div class="grid items-start gap-6 xl:grid-cols-[minmax(0,1fr)_20rem]">
        <div class="min-w-0 space-y-6">
          <QaFindingReport :finding="finding" />
          <QaFindingCode
            v-if="finding.codeReferences.length > 0"
            :references="finding.codeReferences"
          />
        </div>
        <QaFindingDetails :finding="finding" />
      </div>
    </template>
  </div>
</template>
