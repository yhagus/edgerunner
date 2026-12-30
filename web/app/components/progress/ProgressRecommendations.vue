<script setup lang="ts">
/** QA's advice, latest first. It never stands in for a stakeholder's decision. */
const props = defineProps<{
  reviewId: string
  agreementRevision: number
  recommendations: ReadinessRecommendation[]
}>()
const emit = defineEmits<{ changed: [] }>()

const { canEdit } = useReviewEditing()

const headingId = useId()
const isRecording = ref(false)
const newestFirst = computed(() => props.recommendations.toReversed())
</script>

<template>
  <section :aria-labelledby="headingId" class="space-y-3">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <h3 :id="headingId" class="font-semibold text-highlighted">QA recommendation</h3>
      <UButton
        v-if="canEdit('user_acceptance:update')"
        label="Record recommendation"
        icon="i-lucide-message-square-plus"
        color="neutral"
        variant="outline"
        size="sm"
        @click="isRecording = true"
      />
    </div>
    <p class="text-sm text-muted">
      QA's advice to the Decision Makers. It is not an Acceptance Decision.
    </p>
    <p v-if="newestFirst.length === 0" class="text-sm text-muted">
      QA has not recorded a recommendation.
    </p>
    <ol v-else aria-label="Recommendations" class="space-y-2">
      <li
        v-for="(recommendation, index) in newestFirst"
        :key="recommendation.id"
        class="space-y-2 rounded-md border border-default p-3 text-sm"
      >
        <div class="flex flex-wrap items-center gap-2">
          <VerificationBadge :labels="readinessStatuses" :value="recommendation.status" />
          <UBadge v-if="index === 0" label="Latest" color="info" variant="outline" />
          <UBadge
            v-if="recommendation.outdated"
            label="Outdated"
            color="warning"
            variant="outline"
          />
        </div>
        <p class="wrap-anywhere whitespace-pre-wrap">
          {{ recommendation.summary }}
        </p>
        <ul v-if="recommendation.nextActions.length > 0" class="list-disc pl-5">
          <li v-for="action in recommendation.nextActions" :key="action" class="wrap-anywhere">
            {{ action }}
          </li>
        </ul>
        <p class="text-muted">
          {{ recommendation.recordedBy.name }} on
          <NuxtTime :datetime="recommendation.recordedAt" date-style="medium" time-style="short" />,
          revision {{ recommendation.agreementRevision }}
        </p>
      </li>
    </ol>
    <ProgressRecommendationModal
      v-if="isRecording"
      v-model:open="isRecording"
      :review-id="reviewId"
      :agreement-revision="agreementRevision"
      @changed="emit('changed')"
    />
  </section>
</template>
