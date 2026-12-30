<script setup lang="ts">
/**
 * How far one review is against its agreement, as of now: the measures, what
 * the evidence supports, QA's advice and why the measures changed.
 */
const props = defineProps<{ reviewId: string }>()

const { projectId, readProgress } = useProgress()

const {
  data: progress,
  error,
  refresh,
} = useAsyncData(`progress-${projectId}-${props.reviewId}`, () => readProgress(props.reviewId))

function priorityLabel(priority: string): string {
  return isBusinessPriority(priority) ? businessPriorities[priority].label : priority
}
</script>

<template>
  <RequestError
    v-if="error && !progress"
    title="The progress could not load"
    :error="error"
    @retry="refresh()"
  />
  <p v-else-if="!progress" role="status">Loading the progress…</p>
  <p v-else-if="progress.overall.total === 0" class="text-sm text-muted">
    No scope has been agreed, so there is no progress to measure.
  </p>
  <div v-else class="space-y-8">
    <p class="text-sm text-muted">
      Progress against this agreement (revision
      {{ progress.agreementRevision }}) as of
      <NuxtTime :datetime="progress.effectiveAt" date-style="medium" time-style="short" />. Work
      outside its scope is not counted.
    </p>
    <ProgressMeasureCards :measures="progress.overall" />
    <ProgressReadiness :readiness="progress.readiness" />
    <RegressionSection :summary="progress.regressions" :failures="progress.failures" />
    <ProgressRecommendations
      :review-id="reviewId"
      :agreement-revision="progress.agreementRevision"
      :recommendations="progress.recommendations"
      @changed="refresh()"
    />
    <ProgressBreakdown
      caption="By Business Area"
      group-label="Business Area"
      :rows="
        progress.areas.map(({ businessAreaId, businessAreaName, measures }) => ({
          key: businessAreaId,
          name: businessAreaName,
          measures,
        }))
      "
    />
    <ProgressBreakdown
      caption="By priority"
      group-label="Priority"
      :rows="
        progress.priorities.map(({ priority, measures }) => ({
          key: priority,
          name: priorityLabel(priority),
          measures,
        }))
      "
    />
    <ProgressHistory :history="progress.history" />
  </div>
</template>
