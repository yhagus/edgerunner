<script setup lang="ts">
/** The Overall Decision, and what it is still waiting for. */
const props = defineProps<{ record: Decisions }>()

const headingId = useId()
const awaiting = computed(() =>
  props.record.assignments.filter(({ id }) =>
    props.record.overall.awaitingAssignmentIds.includes(id),
  ),
)
const hasNoDecisionMaker = computed(
  () =>
    !props.record.assignments.some(
      ({ responsibility, revokedAt, inScope }) =>
        responsibility === 'decision_maker' && !revokedAt && inScope,
    ),
)
</script>

<template>
  <section :aria-labelledby="headingId" class="space-y-2">
    <h3 :id="headingId" class="font-semibold text-highlighted">Overall Decision</h3>
    <VerificationBadge :labels="overallStatuses" :value="record.overall.status" />
    <p class="text-sm text-muted">
      What the mandatory Decision Makers said outside Edgerunner. Advisory responses do not count,
      and QA's recommendation under Progress is not a decision.
    </p>
    <p v-if="hasNoDecisionMaker" class="text-sm">No mandatory Decision Maker is assigned.</p>
    <ul v-if="awaiting.length > 0" aria-label="Awaiting a response" class="list-disc pl-5 text-sm">
      <li v-for="assignment in awaiting" :key="assignment.id" class="wrap-anywhere">
        Awaiting {{ assignment.participant }} ({{ areaLabel(assignment) }})
      </li>
    </ul>
    <p v-if="record.overall.uncoveredAreas.length > 0" class="text-sm wrap-anywhere">
      No mandatory Decision Maker for:
      {{ record.overall.uncoveredAreas.map(({ name }) => name).join(', ') }}
    </p>
  </section>
</template>
