<script setup lang="ts">
/** One Acceptance Review: its delivery, and what it agreed to check. */
definePageMeta({ permission: 'user_acceptance:read' })

const route = useRoute()
const { change } = useQueryChanges()
const reviewId = String(route.params.reviewId)
const { can } = useProjectPermissions()
const { projectId, readReview, confirmReview } = useAcceptanceReviews()

const {
  data: review,
  error,
  refresh,
} = useAsyncData(`acceptance-review-${projectId}-${reviewId}`, () => readReview(reviewId))

const toast = useToast()
const isAdding = ref(false)
const isConfirming = ref(false)
const canChangeDraft = computed(
  () => review.value?.status === 'draft' && can('user_acceptance:update'),
)

// Each tab has a slot below. Later parts of a review add theirs to both.
const tabs = computed(() => [
  {
    value: 'scope',
    slot: 'scope' as const,
    label: review.value?.originalAgreement ? 'Agreed Scope' : 'Draft scope',
  },
  ...(review.value?.originalAgreement
    ? [{ value: 'original', slot: 'original' as const, label: 'Original agreement' }]
    : []),
])
const tab = computed({
  get: () => tabs.value.find(({ value }) => value === route.query.tab)?.value ?? 'scope',
  set: (value) => void change({ tab: value === 'scope' ? undefined : value }),
})

async function handleConfirm() {
  if (!review.value) return
  try {
    review.value = await confirmReview(reviewId, review.value.draftVersion)
  } catch (failure) {
    // Shows what somebody else changed or confirmed, behind the reason.
    await refresh()
    throw failure
  }
  toast.add({ title: 'Confirmed the Agreed Scope', color: 'success' })
}
</script>

<template>
  <div class="max-w-3xl space-y-6">
    <UButton
      :to="reviewsLink(projectId)"
      label="All reviews"
      icon="i-lucide-arrow-left"
      color="neutral"
      variant="link"
      class="-ml-2.5"
    />

    <RequestError
      v-if="error"
      title="The Acceptance Review could not load"
      :error="error"
      @retry="refresh()"
    />
    <div
      v-else-if="!review"
      role="status"
      aria-label="Loading the Acceptance Review"
      class="space-y-3"
    >
      <USkeleton class="h-10 w-full max-w-lg" />
      <USkeleton class="h-64 w-full" />
    </div>
    <template v-else>
      <header class="space-y-3">
        <div class="flex flex-wrap items-start justify-between gap-3">
          <div class="min-w-0 space-y-1">
            <h2 class="text-lg font-semibold wrap-anywhere text-highlighted">{{ review.name }}</h2>
            <AcceptanceReviewStatus :status="review.status" />
          </div>
          <div v-if="canChangeDraft" class="flex flex-wrap gap-2">
            <UButton
              label="Add requirements"
              icon="i-lucide-list-plus"
              color="neutral"
              variant="outline"
              @click="isAdding = true"
            />
            <UButton
              :to="`${reviewLink(projectId, review.id)}/edit`"
              label="Edit draft"
              icon="i-lucide-pencil"
              color="neutral"
              variant="outline"
            />
            <UButton
              label="Confirm scope"
              icon="i-lucide-check"
              :disabled="review.scope.requirements.length === 0"
              @click="isConfirming = true"
            />
          </div>
        </div>
        <dl class="flex flex-wrap gap-x-6 gap-y-1 text-sm">
          <div v-if="review.releaseVersion" class="flex gap-1">
            <dt class="text-muted">Version</dt>
            <dd class="wrap-anywhere">{{ review.releaseVersion }}</dd>
          </div>
          <div v-if="review.phase" class="flex gap-1">
            <dt class="text-muted">Phase</dt>
            <dd class="wrap-anywhere">{{ review.phase }}</dd>
          </div>
          <div class="flex gap-1">
            <dt class="text-muted">Delivery Order</dt>
            <dd class="wrap-anywhere">{{ deliveryText(review) }}</dd>
          </div>
        </dl>
      </header>

      <UTabs v-model="tab" :items="tabs" variant="link" color="neutral" :ui="{ content: 'pt-4' }">
        <template #scope>
          <AcceptanceReviewScope :scope="review.scope" />
        </template>
        <template #original>
          <div v-if="review.originalAgreement" class="space-y-4">
            <p class="text-sm text-muted">
              Confirmed by {{ review.originalAgreement.confirmedBy.name }},
              <NuxtTime
                :datetime="review.originalAgreement.confirmedAt"
                date-style="medium"
                time-style="short"
              />. Later edits to the library do not change it.
            </p>
            <AcceptanceReviewScope :scope="review.originalAgreement.scope" />
          </div>
        </template>
      </UTabs>

      <template v-if="canChangeDraft">
        <AcceptanceReviewAddModal
          v-if="isAdding"
          v-model:open="isAdding"
          :review="review"
          @added="(added) => (review = added)"
        />
        <ConfirmModal
          v-model:open="isConfirming"
          title="Confirm the Agreed Scope?"
          description="The draft is frozen as the original agreement and can no longer be edited."
          confirm-label="Confirm scope"
          confirm-color="primary"
          :error-messages="reviewErrorMessages"
          :action="handleConfirm"
        />
      </template>
    </template>
  </div>
</template>
