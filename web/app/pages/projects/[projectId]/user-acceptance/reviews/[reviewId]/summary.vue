<script setup lang="ts">
/** A review told as a whole, to read: frozen once the review is completed. */
definePageMeta({ permission: 'user_acceptance:read' })

const reviewId = String(useRoute().params.reviewId)
const { projectId, readSummary } = useAcceptanceCompletion()
// Also before completion: a summary is for reading only.
provideReviewReadOnly(ref(true))

const {
  data: summary,
  error,
  refresh,
} = useAsyncData(`acceptance-summary-${projectId}-${reviewId}`, () => readSummary(reviewId))
</script>

<template>
  <div class="max-w-3xl space-y-6">
    <UButton
      :to="reviewLink(projectId, reviewId)"
      label="Back to the review"
      icon="i-lucide-arrow-left"
      color="neutral"
      variant="link"
      class="-ml-2.5"
    />
    <RequestError
      v-if="error"
      title="The summary could not load"
      :error="error"
      @retry="refresh()"
    />
    <div v-else-if="!summary" role="status" aria-label="Loading the summary">
      <USkeleton class="h-64 w-full" />
    </div>
    <AcceptanceReviewSummaryDocument v-else :summary="summary" />
  </div>
</template>
