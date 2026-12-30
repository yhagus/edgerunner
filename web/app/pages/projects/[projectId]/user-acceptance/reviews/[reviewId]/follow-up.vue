<script setup lang="ts">
/** The form of a Follow-up Review of a completed review. */
definePageMeta({ permission: 'user_acceptance:create' })

const reviewId = String(useRoute().params.reviewId)
const { projectId, readReview } = useAcceptanceReviews()
const {
  data: review,
  error,
  refresh,
} = useAsyncData(`follow-up-of-${projectId}-${reviewId}`, () => readReview(reviewId))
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
      <h2 class="mt-3 text-lg font-semibold text-highlighted">New Follow-up Review</h2>
      <p class="text-sm text-muted">
        It starts as a draft linked to the completed review, which stays as it is.
      </p>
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
    <p v-else-if="!review.completedAt">Only a completed review can have a Follow-up Review.</p>
    <AcceptanceReviewFollowUpForm v-else :predecessor="review" />
  </div>
</template>
