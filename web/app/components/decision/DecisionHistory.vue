<script setup lang="ts">
/** Every response as it was documented, latest first, with its conditions. */
const props = defineProps<{ record: Decisions }>()

const headingId = useId()
const newestFirst = computed(() => props.record.decisions.toReversed())

function priorReviewName(decisionId: string) {
  return props.record.prior.find(({ decisions }) => decisions.some(({ id }) => id === decisionId))
    ?.reviewName
}
</script>

<template>
  <section :aria-labelledby="headingId" class="space-y-3">
    <h3 :id="headingId" class="font-semibold text-highlighted">Documented responses</h3>
    <p v-if="newestFirst.length === 0" class="text-sm text-muted">No response has been recorded.</p>
    <ol v-else aria-label="Documented responses" class="space-y-2">
      <li
        v-for="decision in newestFirst"
        :key="decision.id"
        class="space-y-2 rounded-md border border-default p-3 text-sm"
      >
        <div class="flex flex-wrap items-center gap-2">
          <VerificationBadge :labels="decisionOutcomes" :value="decision.outcome" />
          <VerificationBadge :labels="decisionStates" :value="decisionState(decision, record)" />
        </div>
        <p class="font-medium wrap-anywhere text-highlighted">
          {{ decision.decisionMaker }}, {{ responsibilityLabel(decision.responsibility) }},
          {{ areaLabel(decision) }}
        </p>
        <p class="wrap-anywhere whitespace-pre-wrap">{{ decision.evidence }}</p>
        <ul v-if="decision.conditions.length > 0" aria-label="Conditions" class="list-disc pl-5">
          <li v-for="condition in decision.conditions" :key="condition.id" class="wrap-anywhere">
            {{ condition.commitment }} (owner {{ condition.owner }}, due {{ condition.dueOn }})
          </li>
        </ul>
        <p v-if="decision.supersedesPriorId" class="wrap-anywhere whitespace-pre-wrap">
          Supersedes a decision of
          {{ priorReviewName(decision.supersedesPriorId) ?? 'an earlier review' }}:
          {{ decision.reason }}
        </p>
        <p class="text-muted">
          Decided on {{ decision.decidedOn }}, revision {{ decision.agreementRevision }}. Recorded
          by {{ decision.recordedBy.name }} on
          <NuxtTime :datetime="decision.recordedAt" date-style="medium" time-style="short" />.
        </p>
      </li>
    </ol>
  </section>
</template>
