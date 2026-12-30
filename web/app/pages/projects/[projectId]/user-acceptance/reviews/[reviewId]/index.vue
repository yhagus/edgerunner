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

const { listScopeChanges } = useScopeChanges()
const {
  data: scopeChanges,
  error: scopeChangesError,
  refresh: reloadScopeChanges,
} = useAsyncData(`scope-changes-${projectId}-${reviewId}`, () => listScopeChanges(reviewId))
const pendingCount = computed(
  () => scopeChanges.value?.filter(({ status }) => status === 'pending').length ?? 0,
)
const isConfirmed = computed(() => review.value?.status === 'confirmed')
const isCompleted = computed(() => Boolean(review.value?.completedAt))
provideReviewReadOnly(isCompleted)

const toast = useToast()
const isAdding = ref(false)
const isConfirming = ref(false)
const isCompleting = ref(false)
const { completeReview } = useAcceptanceCompletion()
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
  { value: 'verification', slot: 'verification' as const, label: 'Verification' },
  { value: 'progress', slot: 'progress' as const, label: 'Progress' },
  { value: 'trend', slot: 'trend' as const, label: 'Trend' },
  { value: 'decisions', slot: 'decisions' as const, label: 'Decisions' },
  ...(isConfirmed.value
    ? [
        { value: 'coverage', slot: 'coverage' as const, label: 'Coverage' },
        { value: 'impact', slot: 'impact' as const, label: 'Change impact' },
        { value: 'original', slot: 'original' as const, label: 'Original agreement' },
        { value: 'revisions', slot: 'revisions' as const, label: 'Revisions' },
        { value: 'changes', slot: 'changes' as const, label: 'Scope changes' },
      ]
    : []),
])
const tab = computed({
  get: () => tabs.value.find(({ value }) => value === route.query.tab)?.value ?? 'scope',
  set: (value) => void change({ tab: value === 'scope' ? undefined : value }),
})

/** A decision may have changed the Agreed Scope, so both are read again. */
function handleScopeChanged() {
  void refresh()
  void reloadScopeChanges()
}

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

async function handleComplete() {
  if (!review.value) return
  try {
    await completeReview(reviewId, review.value.agreementRevision)
  } catch (failure) {
    await refresh()
    throw failure
  }
  toast.add({ title: 'Completed the review', color: 'success' })
  await navigateTo(summaryLink(projectId, reviewId))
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
            <AcceptanceReviewStatus :status="review.status" :completed-at="review.completedAt" />
          </div>
          <div class="flex flex-wrap gap-2">
            <UButton
              :to="summaryLink(projectId, review.id)"
              label="Summary"
              icon="i-lucide-file-text"
              color="neutral"
              variant="outline"
            />
            <UButton
              v-if="isConfirmed"
              :to="`${reportsLink(projectId)}?reviewId=${review.id}`"
              label="Reports"
              icon="i-lucide-files"
              color="neutral"
              variant="outline"
            />
            <UButton
              v-if="isConfirmed && !isCompleted && can('user_acceptance:create')"
              :to="`${reviewLink(projectId, review.id)}/changes/new`"
              label="Propose change"
              icon="i-lucide-git-pull-request-arrow"
              color="neutral"
              variant="outline"
            />
            <UButton
              v-if="isConfirmed && !isCompleted && can('user_acceptance:update')"
              label="Complete review"
              icon="i-lucide-lock"
              @click="isCompleting = true"
            />
            <UButton
              v-if="isCompleted && can('user_acceptance:create')"
              :to="`${reviewLink(projectId, review.id)}/follow-up`"
              label="Start Follow-up Review"
              icon="i-lucide-git-branch-plus"
            />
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

      <UAlert
        v-if="review.completedAt"
        color="neutral"
        variant="subtle"
        icon="i-lucide-lock"
        title="This review is completed"
        description="Its records cannot be changed. Investigate a later issue in a Follow-up Review."
      />
      <DecisionPriorAcceptance v-if="review.followUpOfReviewId" :review-id="review.id" />

      <!-- Wrapped, so that every label shows. The sliding indicator follows one row only. -->
      <UTabs
        v-model="tab"
        :items="tabs"
        variant="link"
        color="neutral"
        :ui="{
          content: 'pt-4',
          list: 'flex-wrap',
          indicator: 'hidden',
          trigger: 'border-b-2 border-transparent data-[state=active]:border-inverted',
        }"
      >
        <template #scope>
          <div class="space-y-4">
            <UAlert
              v-if="pendingCount > 0"
              color="warning"
              variant="subtle"
              :title="`Scope Changes pending approval: ${pendingCount}`"
              description="The Agreed Scope below does not include them."
            />
            <AcceptanceReviewScope :scope="review.scope" />
          </div>
        </template>
        <template #verification>
          <VerificationPanel :review-id="review.id" :is-confirmed="isConfirmed" />
        </template>
        <template #progress>
          <ProgressPanel :review-id="review.id" />
        </template>
        <template #trend>
          <TrendPanel :review-id="review.id" />
        </template>
        <template #decisions>
          <DecisionPanel :review="review" />
        </template>
        <template #coverage>
          <CoveragePanel :review-id="review.id" />
        </template>
        <template #impact>
          <ChangeImpactPanel :review="review" />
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
        <template #revisions>
          <ScopeChangeRevisions :review-id="review.id" />
        </template>
        <template #changes>
          <RequestError
            v-if="scopeChangesError"
            title="The Scope Changes could not load"
            :error="scopeChangesError"
            @retry="reloadScopeChanges()"
          />
          <p v-else-if="!scopeChanges" role="status">Loading Scope Changes…</p>
          <ScopeChangeList
            v-else
            :review-id="review.id"
            :changes="scopeChanges"
            @changed="handleScopeChanged"
          />
        </template>
      </UTabs>

      <ConfirmModal
        v-if="isConfirmed && !isCompleted"
        v-model:open="isCompleting"
        title="Complete the review?"
        description="The agreement, checks, figures, decisions and summary are frozen. This cannot be undone."
        confirm-label="Complete review"
        confirm-color="primary"
        :error-messages="completionErrorMessages"
        :action="handleComplete"
      />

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
