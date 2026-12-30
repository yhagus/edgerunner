<script setup lang="ts">
/** The form of a new report draft. `newReportLink` fills it in. */
definePageMeta({ permission: 'user_acceptance:create' })

const route = useRoute()
const toast = useToast()
const { projectId } = useAcceptanceReports()

const reviewId = queryText(route.query.reviewId)
const requested = queryText(route.query.type) ?? ''
const type = isReportType(requested) ? requested : 'progress'

async function handlePrepared(report: AcceptanceReport) {
  toast.add({ title: `Prepared the ${reportTypeLabel(report.type)} draft`, color: 'success' })
  await navigateTo(reportLink(projectId, report.id))
}
</script>

<template>
  <div class="max-w-3xl space-y-4">
    <header>
      <UButton
        :to="reportsLink(projectId)"
        label="All reports"
        icon="i-lucide-arrow-left"
        color="neutral"
        variant="link"
        class="-ml-2.5"
      />
      <h2 class="mt-3 text-lg font-semibold text-highlighted">Prepare a report</h2>
      <p class="text-sm text-muted">
        A private draft with the official figures from what was recorded. You add the explanations.
      </p>
    </header>
    <AcceptanceReportPrepareForm :review-id="reviewId" :type="type" @prepared="handlePrepared" />
  </div>
</template>
