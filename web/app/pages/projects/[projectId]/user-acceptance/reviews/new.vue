<script setup lang="ts">
/** The form of a new Acceptance Review. */
definePageMeta({ permission: 'user_acceptance:create' })

const { projectId, listReviews } = useAcceptanceReviews()
const {
  data: previous,
  error,
  refresh,
} = useAsyncData(`acceptance-review-sources-${projectId}`, () =>
  listReviews({ page: 1, limit: 100 }),
)
</script>

<template>
  <div class="max-w-3xl space-y-4">
    <header>
      <UButton
        :to="reviewsLink(projectId)"
        label="All reviews"
        icon="i-lucide-arrow-left"
        color="neutral"
        variant="link"
        class="-ml-2.5"
      />
      <h2 class="mt-3 text-lg font-semibold text-highlighted">New Acceptance Review</h2>
      <p class="text-sm text-muted">
        Name the delivery. You choose and adjust what to check before confirming it.
      </p>
    </header>

    <RequestError
      v-if="error"
      title="The earlier reviews could not load"
      :error="error"
      @retry="refresh()"
    />
    <div v-else-if="!previous" role="status" aria-label="Loading the form">
      <USkeleton class="h-64 w-full" />
    </div>
    <AcceptanceReviewNewForm v-else :previous="previous.items" />
  </div>
</template>
