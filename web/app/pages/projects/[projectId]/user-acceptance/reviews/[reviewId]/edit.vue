<script setup lang="ts">
/** Edits the draft of an Acceptance Review. */
definePageMeta({ permission: 'user_acceptance:update' })

const reviewId = String(useRoute().params.reviewId)
const { projectId, readReview } = useAcceptanceReviews()

const {
  data: review,
  error,
  refresh,
} = useAsyncData(`acceptance-review-edit-${projectId}-${reviewId}`, () => readReview(reviewId))
</script>

<template>
  <div class="max-w-3xl space-y-4">
    <header>
      <UButton
        :to="reviewLink(projectId, reviewId)"
        label="Back to the review"
        icon="i-lucide-arrow-left"
        color="neutral"
        variant="link"
        class="-ml-2.5"
      />
      <h2 class="mt-3 text-lg font-semibold text-highlighted">Edit draft</h2>
    </header>

    <RequestError
      v-if="error"
      title="The Acceptance Review could not load"
      :error="error"
      @retry="refresh()"
    />
    <div v-else-if="!review" role="status" aria-label="Loading the form">
      <USkeleton class="h-64 w-full" />
    </div>
    <p v-else-if="review.status !== 'draft'">
      {{ reviewErrorMessages.ACCEPTANCE_REVIEW_CONFIRMED }}
    </p>
    <AcceptanceReviewDraftForm v-else :review="review" />
  </div>
</template>
