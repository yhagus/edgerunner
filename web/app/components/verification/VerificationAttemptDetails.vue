<script setup lang="ts">
/** What one Verification Attempt observed, and who stands behind it. */
const props = defineProps<{ reviewId: string; attempt: VerificationAttempt }>()
defineSlots<{ default?(): unknown }>()

const provenance = computed(() => {
  const { observer, observedOn, recordedBy, deliveryStatus, confirmation } = props.attempt
  const recorded = `Checked by ${observer} on ${observedOn}, recorded by ${recordedBy.name}, while ${deliveryStatusLabel(deliveryStatus)}`
  return confirmation ? `${recorded}, confirmed by ${confirmation.confirmedBy.name}` : recorded
})
</script>

<template>
  <div class="space-y-1 text-sm">
    <p class="flex flex-wrap items-center gap-2">
      <VerificationBadge :labels="attemptResults" :value="attempt.result" />
      <span>{{ attemptStateLabel(attempt) }}</span>
      <UBadge
        v-if="attempt.origin === 'agent'"
        label="Proposed by the agent"
        icon="i-lucide-bot"
        color="neutral"
        variant="outline"
      />
      <slot />
    </p>
    <p class="wrap-anywhere whitespace-pre-wrap">{{ attempt.observation }}</p>
    <p v-if="attempt.businessImpact" class="wrap-anywhere">
      Business impact: <span class="whitespace-pre-wrap">{{ attempt.businessImpact }}</span>
    </p>
    <p class="wrap-anywhere text-muted">{{ provenance }}</p>
    <p v-if="attempt.rejection" class="wrap-anywhere whitespace-pre-wrap">
      Rejected by {{ attempt.rejection.rejectedBy.name }}: {{ attempt.rejection.reason }}
    </p>
    <p v-if="attempt.state === 'stale'" class="text-muted">
      The criterion changed or needs Reverification since. This result cannot be confirmed.
    </p>
    <p v-if="attempt.correctsAttemptId" class="text-muted">Corrects an earlier check</p>
    <p v-if="attempt.sourceAttemptId" class="text-muted">Reconfirms earlier evidence</p>
    <VerificationReferences v-if="attempt.references.length > 0" :references="attempt.references" />
    <VerificationFiles
      v-if="attempt.files.length > 0"
      :review-id="reviewId"
      :attempt-id="attempt.id"
      :files="attempt.files"
    />
  </div>
</template>
