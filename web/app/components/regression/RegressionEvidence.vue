<script setup lang="ts">
import type { Schemas } from '~/api/api-client'

/** One dated check behind an occurrence, and the delivery it checked. */
defineProps<{ label: string; record: Schemas['EvidenceRecord'] }>()
</script>

<template>
  <div class="space-y-1">
    <p class="wrap-anywhere text-muted">
      {{ label }} on {{ record.attempt.observedOn }} in {{ record.reviewName }}
    </p>
    <VerificationAttemptDetails :review-id="record.attempt.reviewId" :attempt="record.attempt" />
  </div>
</template>
