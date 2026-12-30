<script setup lang="ts">
/** Proposes a Scope Change, on its own or in place of a pending one. */
definePageMeta({ permission: 'user_acceptance:create' })

const route = useRoute()
const reviewId = String(route.params.reviewId)
const supersedesId = String(route.query.supersedes ?? '')
const { projectId, readReview } = useAcceptanceReviews()
const { listScopeChanges } = useScopeChanges()

const { data, error, refresh } = useAsyncData(
  `scope-change-new-${projectId}-${reviewId}-${supersedesId}`,
  async () => {
    const [review, changes] = await Promise.all([
      readReview(reviewId),
      supersedesId ? listScopeChanges(reviewId) : undefined,
    ])
    const superseded = changes?.find(
      ({ id, status }) => id === supersedesId && status === 'pending',
    )
    return { review, superseded }
  },
)
</script>

<template>
  <div class="max-w-3xl space-y-4">
    <header>
      <UButton
        :to="{ path: reviewLink(projectId, reviewId), query: { tab: 'changes' } }"
        label="Back to the review"
        icon="i-lucide-arrow-left"
        color="neutral"
        variant="link"
        class="-ml-2.5"
      />
      <h2 class="mt-3 text-lg font-semibold text-highlighted">Propose a Scope Change</h2>
      <p class="text-sm text-muted">
        The Agreed Scope stays as it is until the business representative approves.
      </p>
    </header>

    <RequestError
      v-if="error"
      title="The Acceptance Review could not load"
      :error="error"
      @retry="refresh()"
    />
    <div v-else-if="!data" role="status" aria-label="Loading the form">
      <USkeleton class="h-64 w-full" />
    </div>
    <p v-else-if="data.review.completedAt">
      {{ completionErrorMessages.ACCEPTANCE_REVIEW_COMPLETED }}
    </p>
    <p v-else-if="data.review.status !== 'confirmed'">
      {{ scopeChangeErrorMessages.ACCEPTANCE_REVIEW_NOT_CONFIRMED }}
    </p>
    <p v-else-if="supersedesId && !data.superseded">
      {{ scopeChangeErrorMessages.SCOPE_CHANGE_DECIDED }}
    </p>
    <ScopeChangeForm v-else :review="data.review" :superseded="data.superseded" />
  </div>
</template>
