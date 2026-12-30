<script setup lang="ts">
/** Acceptance Conditions of completed reviews, as the API orders them. */
defineProps<{ commitments: AcceptanceCommitment[] }>()

const { projectId } = useAcceptanceCompletion()
</script>

<template>
  <p v-if="commitments.length === 0" class="text-sm text-muted">No commitments are outstanding.</p>
  <ul v-else aria-label="Commitments" class="space-y-2">
    <li
      v-for="commitment in commitments"
      :key="commitment.conditionId"
      class="space-y-1 rounded-md border border-default p-3 text-sm"
    >
      <p class="flex flex-wrap items-center gap-2">
        <span class="font-medium wrap-anywhere text-highlighted">{{ commitment.commitment }}</span>
        <UBadge v-if="commitment.overdue" label="Overdue" color="error" variant="subtle" />
        <UBadge
          v-if="commitment.supersededByDecisionId"
          label="Decision superseded"
          color="warning"
          variant="subtle"
        />
      </p>
      <p class="wrap-anywhere">Owner {{ commitment.owner }}, due {{ commitment.dueOn }}</p>
      <p class="wrap-anywhere text-muted">
        {{ commitment.decisionMaker }}, {{ responsibilityLabel(commitment.responsibility) }},
        {{ areaLabel(commitment) }}, in
        <ULink :to="summaryLink(projectId, commitment.reviewId)" class="underline">
          {{ commitment.reviewName }}
        </ULink>
      </p>
    </li>
  </ul>
</template>
