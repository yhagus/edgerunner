<script setup lang="ts">
/** What one Verification Attempt observed, and who stands behind it. */
defineProps<{ reviewId: string; attempt: VerificationAttempt }>()
defineSlots<{ default?(): unknown }>()
</script>

<template>
  <div class="space-y-1 text-sm">
    <p class="flex flex-wrap items-center gap-2">
      <VerificationBadge :labels="attemptResults" :value="attempt.result" />
      <span>{{ attempt.confirmation ? 'Confirmed' : 'Not confirmed' }}</span>
      <slot />
    </p>
    <p class="wrap-anywhere whitespace-pre-wrap">{{ attempt.observation }}</p>
    <p v-if="attempt.businessImpact" class="wrap-anywhere whitespace-pre-wrap">
      Business impact: {{ attempt.businessImpact }}
    </p>
    <p class="wrap-anywhere text-muted">
      Checked by {{ attempt.observer }} on {{ attempt.observedOn }}, recorded by
      {{ attempt.recordedBy.name }}, while {{ deliveryStatusLabel(attempt.deliveryStatus) }}
      <template v-if="attempt.confirmation">
        , confirmed by {{ attempt.confirmation.confirmedBy.name }}
      </template>
    </p>
    <p v-if="attempt.correctsAttemptId" class="text-muted">Corrects an earlier check</p>
    <p v-if="attempt.sourceAttemptId" class="text-muted">Reconfirms earlier evidence</p>
    <VerificationFiles
      v-if="attempt.files.length > 0"
      :review-id="reviewId"
      :attempt-id="attempt.id"
      :files="attempt.files"
    />
  </div>
</template>
