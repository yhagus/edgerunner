<script setup lang="ts">
/** Every part of an Acceptance Summary, private to the Project. */
const props = defineProps<{ summary: AcceptanceSummary }>()

const review = computed(() => props.summary.review)
const outsideScope = computed(() => attemptsOutsideScope(props.summary.verification))
const commitmentsHeadingId = useId()

const delivery = computed(() => {
  const { releaseVersion, phase } = review.value
  return [
    `Delivery Order ${deliveryText(review.value)}`,
    releaseVersion && `version ${releaseVersion}`,
    phase && `phase ${phase}`,
  ]
    .filter(Boolean)
    .join(', ')
})

/** A summary offers no action that would confirm a result. */
const confirmNothing = async () => {}
</script>

<template>
  <article class="space-y-10">
    <header class="space-y-2">
      <h2 class="text-lg font-semibold wrap-anywhere text-highlighted">
        Summary of {{ review.name }}
      </h2>
      <AcceptanceReviewStatus :status="review.status" :completed-at="review.completedAt" />
      <p v-if="review.completedAt" class="text-sm text-muted">
        Frozen at completion on
        <NuxtTime :datetime="review.completedAt" date-style="medium" time-style="short" />
        by {{ review.completedBy?.name }}.
      </p>
      <p v-else class="text-sm text-muted">
        As it stands now. It is frozen when the review is completed.
      </p>
      <p class="text-sm wrap-anywhere">{{ delivery }}</p>
    </header>

    <section :aria-labelledby="commitmentsHeadingId" class="space-y-3">
      <h3 :id="commitmentsHeadingId" class="font-semibold text-highlighted">
        Outstanding commitments
      </h3>
      <AcceptanceReviewCommitmentList :commitments="summary.outstandingCommitments" />
    </section>

    <DecisionOverall :record="summary.decisions" />
    <DecisionHistory :record="summary.decisions" />
    <ProgressRecommendations
      :review-id="review.id"
      :agreement-revision="summary.progress.agreementRevision"
      :recommendations="summary.progress.recommendations"
    />
    <ProgressReadiness :readiness="summary.progress.readiness" />
    <ProgressMeasureCards :measures="summary.progress.overall" />
    <ProgressBreakdown
      caption="By Business Area"
      group-label="Business Area"
      :rows="areaRows(summary.progress.areas)"
    />
    <ProgressBreakdown
      caption="By priority"
      group-label="Priority"
      :rows="priorityRows(summary.progress.priorities)"
    />

    <section class="space-y-3">
      <h3 class="font-semibold text-highlighted">Agreed Scope</h3>
      <AcceptanceReviewScope :scope="review.scope" />
    </section>
    <section class="space-y-3">
      <h3 class="font-semibold text-highlighted">Agreement history</h3>
      <ScopeChangeRevisionList :agreements="summary.agreements" />
      <ScopeChangeList :review-id="review.id" :changes="summary.scopeChanges" />
    </section>

    <section class="space-y-4">
      <h3 class="font-semibold text-highlighted">Delivery, outcomes and evidence</h3>
      <VerificationRequirementCard
        v-for="requirement in summary.verification.requirements"
        :key="requirement.requirementId"
        :selected="[]"
        :review-id="review.id"
        :is-confirmed="review.status === 'confirmed'"
        :requirement="requirement"
        :verification="summary.verification"
        :confirm="confirmNothing"
      />
      <ul v-if="outsideScope.length > 0" aria-label="Checks outside the scope" class="space-y-2">
        <li v-for="attempt in outsideScope" :key="attempt.id">
          <p class="wrap-anywhere text-muted">{{ attempt.criterionText }}</p>
          <VerificationAttemptDetails :review-id="review.id" :attempt="attempt" />
        </li>
      </ul>
    </section>
  </article>
</template>
