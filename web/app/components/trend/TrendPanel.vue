<script setup lang="ts">
/**
 * How one review moved over a period, beside what was planned for it. The
 * address holds the period. Nothing here is forecast.
 */
const props = defineProps<{ reviewId: string }>()

const route = useRoute()
const { change } = useQueryChanges()
const { projectId, readTrend, readProgress, readDeliveryPlans } = useProgress()

const from = computed(() => calendarDate(queryText(route.query.from)) ?? '')
const until = computed(() => calendarDate(queryText(route.query.until)) ?? '')
const isReversed = computed(
  () => from.value !== '' && until.value !== '' && from.value > until.value,
)

const { data, error, status, refresh } = useAsyncData(
  `trend-${projectId}-${props.reviewId}`,
  async () => {
    const to = dayEndInstant(until.value)
    const [trend, progress, plans] = await Promise.all([
      readTrend(props.reviewId, { from: dayStartInstant(from.value), to }),
      // Names the requirements that the summary of the movement counts.
      readProgress(props.reviewId, to),
      readDeliveryPlans(props.reviewId),
    ])
    return { trend, failures: progress.failures, plans }
  },
  { watch: [from, until] },
)

const hasScope = computed(
  () => data.value?.trend.points.some(({ measures }) => measures.total > 0) ?? false,
)

function handleDate(name: 'from' | 'until', date: string) {
  change({ [name]: date || undefined })
}
</script>

<template>
  <div class="space-y-8">
    <div class="space-y-2">
      <div class="flex flex-wrap gap-3">
        <UFormField label="From">
          <UInput
            :model-value="from"
            type="date"
            class="w-44"
            @update:model-value="(date) => handleDate('from', String(date))"
          />
        </UFormField>
        <UFormField label="Until">
          <UInput
            :model-value="until"
            type="date"
            class="w-44"
            @update:model-value="(date) => handleDate('until', String(date))"
          />
        </UFormField>
      </div>
      <p class="text-sm text-muted">
        Whole days in UTC. Empty covers everything from the start of the review until now.
      </p>
    </div>

    <p v-if="isReversed" role="alert" class="text-sm text-error">From must not be after Until.</p>
    <RequestError
      v-else-if="error"
      title="The trend could not load"
      :error="error"
      @retry="refresh()"
    />
    <p v-else-if="!data" role="status">Loading the trend…</p>
    <template v-else>
      <p v-if="status === 'pending'" role="status" class="text-sm text-muted">Updating…</p>
      <DeliveryPlanSection :review-id="reviewId" :plans="data.plans" @changed="refresh()" />
      <p v-if="!hasScope" class="text-sm text-muted">
        No scope had been agreed in this period, so there is no progress to measure.
      </p>
      <template v-else>
        <TrendMovement :movement="data.trend.movement" :failures="data.failures" />
        <TrendCharts :trend="data.trend" />
        <TrendPointTable :points="data.trend.points" />
      </template>
      <TrendCheckpointTable :checkpoints="data.trend.checkpoints" :plan="data.trend.plan" />
    </template>
  </div>
</template>
