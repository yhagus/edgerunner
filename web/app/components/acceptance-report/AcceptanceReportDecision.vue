<script setup lang="ts">
/**
 * What was decided and committed, kept apart from where the same requirements
 * stand in their latest delivery.
 */
const props = defineProps<{ content: ReportContent }>()

const position = computed(() => props.content.currentPosition)
</script>

<template>
  <div class="space-y-10">
    <section aria-label="Acceptance decision" class="space-y-2">
      <h3 class="font-semibold text-highlighted">Acceptance decision</h3>
      <p v-if="content.completedAt" class="text-sm text-muted">
        Historical: the delivery was completed on
        <NuxtTime :datetime="content.completedAt" date-style="medium" />. This is what was decided
        then, not what works now.
      </p>
      <VerificationBadge
        v-if="content.decision.status"
        :labels="overallStatuses"
        :value="content.decision.status"
      />
      <p v-else class="text-sm text-muted">No Acceptance Decision has been assigned or recorded.</p>
      <ul v-if="content.decision.decisions.length > 0" class="space-y-1 text-sm">
        <li
          v-for="(decision, index) in content.decision.decisions"
          :key="index"
          class="wrap-anywhere"
        >
          {{ decision.decisionMaker }}, {{ responsibilityLabel(decision.responsibility) }},
          {{ decision.businessAreaName || 'Whole review' }}:
          {{ decisionOutcomeLabel(decision.outcome) }} on {{ decision.decidedOn }}
        </li>
      </ul>
    </section>

    <section class="space-y-2">
      <h3 class="font-semibold text-highlighted">Open commitments</h3>
      <p v-if="content.commitments.length === 0" class="text-sm text-muted">
        No commitments are outstanding.
      </p>
      <ul v-else aria-label="Open commitments" class="space-y-1 text-sm">
        <li v-for="item in content.commitments" :key="item.conditionId" class="wrap-anywhere">
          {{ item.commitment }}. Owner {{ item.owner }}, due {{ item.dueOn
          }}<template v-if="item.overdue">, overdue</template>.
        </li>
      </ul>
    </section>

    <section aria-label="Current readiness" class="space-y-3">
      <h3 class="font-semibold text-highlighted">Current readiness of these requirements</h3>
      <p class="text-sm wrap-anywhere text-muted">
        By their latest delivery: {{ position.reviewNames.join(', ') }}.
      </p>
      <VerificationBadge :labels="readinessStatuses" :value="position.readiness.status" />
      <ProgressMeasureCards :measures="position.measures" />
    </section>
  </div>
</template>
