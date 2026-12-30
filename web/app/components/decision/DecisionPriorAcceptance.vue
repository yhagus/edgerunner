<script setup lang="ts">
/**
 * What the completed reviews behind a Follow-up Review accepted, apart from the
 * readiness of this delivery.
 */
const props = defineProps<{ reviewId: string }>()

const { projectId, readDecisions } = useDecisions()
const headingId = useId()

const { data, error, refresh } = useAsyncData(
  `prior-acceptance-${projectId}-${props.reviewId}`,
  () => readDecisions(props.reviewId),
)
</script>

<template>
  <section :aria-labelledby="headingId" class="space-y-3 rounded-md border border-default p-4">
    <h3 :id="headingId" class="font-semibold text-highlighted">Earlier acceptance</h3>
    <p class="text-sm text-muted">
      As recorded then. It says nothing about the readiness of this delivery, which is under
      Progress.
    </p>
    <RequestError
      v-if="error && !data"
      title="The earlier acceptance could not load"
      :error="error"
      @retry="refresh()"
    />
    <p v-else-if="!data" role="status">Loading the earlier acceptance…</p>
    <div v-for="prior in data?.prior" :key="prior.reviewId" class="space-y-2 text-sm">
      <p class="flex flex-wrap items-center gap-2">
        <ULink
          :to="summaryLink(projectId, prior.reviewId)"
          class="font-medium wrap-anywhere text-highlighted underline"
        >
          {{ prior.reviewName }}
        </ULink>
        <span class="text-muted">
          completed
          <NuxtTime :datetime="prior.completedAt" date-style="medium" time-style="short" />
        </span>
        <VerificationBadge :labels="overallStatuses" :value="prior.overall.status" />
      </p>
      <ul class="list-disc pl-5">
        <li v-for="decision in prior.decisions" :key="decision.id" class="wrap-anywhere">
          {{ decision.decisionMaker }}, {{ areaLabel(decision) }}, on {{ decision.decidedOn }}:
          {{ decisionOutcomeLabel(decision.outcome) }}
        </li>
      </ul>
    </div>
  </section>
</template>
