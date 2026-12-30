<script setup lang="ts">
/**
 * The Progress Overview across the deliveries of a Project. The address holds
 * the selected reviews and the date, so that a comparison can be shared and
 * returned to.
 */
const route = useRoute()
const { projectId, readOverview } = useProgress()
const { latest, change } = useQueryChanges()

const selectedIds = computed(() => queryTexts(route.query.reviewId))
const asOf = computed(() => calendarDate(queryText(route.query.at)) ?? '')
const {
  data: overview,
  error,
  status,
  refresh,
} = useAsyncData(
  `acceptance-overview-${projectId}`,
  () => readOverview(selectedIds.value, dayEndInstant(asOf.value)),
  { watch: [selectedIds, asOf] },
)

function handleDate(date: string) {
  change({ at: date || undefined })
}

function handleSelect(reviewId: string, isSelected: boolean) {
  const others = queryTexts(latest().reviewId).filter((id) => id !== reviewId)
  change({ reviewId: isSelected ? [...others, reviewId] : others })
}

function handleClear() {
  change({ reviewId: undefined })
}
</script>

<template>
  <div class="space-y-8">
    <div class="flex flex-wrap items-end justify-between gap-3">
      <UFormField label="As of" help="The position at the end of that day (UTC). Empty is now.">
        <UInput
          :model-value="asOf"
          type="date"
          class="w-44"
          @update:model-value="(date) => handleDate(String(date))"
        />
      </UFormField>
      <UButton
        v-if="selectedIds.length > 0"
        label="Show the latest deliveries"
        color="neutral"
        variant="outline"
        @click="handleClear"
      />
    </div>
    <RequestError
      v-if="error"
      title="The Progress Overview could not load"
      :error="error"
      @retry="refresh()"
    />
    <p v-else-if="!overview" role="status">Loading the Progress Overview…</p>
    <UEmpty
      v-else-if="overview.reviews.length === 0"
      variant="naked"
      icon="i-lucide-chart-column"
      :title="asOf ? 'No Acceptance Review existed then' : 'No Acceptance Reviews yet'"
      description="The overview measures the deliveries that reviews assess."
    />
    <template v-else>
      <p v-if="status === 'pending'" role="status" class="text-sm text-muted">
        Updating the figures…
      </p>
      <OverviewReviewTable
        :reviews="overview.reviews"
        :selected-ids="selectedIds"
        @select="handleSelect"
      />
      <OverviewFigures
        title="Combined figures"
        :figures="overview.combined"
        :reviews="overview.reviews"
      />
      <!-- One line alone has the combined figures. -->
      <template v-if="overview.lines.length > 1">
        <OverviewFigures
          v-for="line in overview.lines"
          :key="line.deliverySequence"
          :title="`${line.deliverySequence || 'Main'} delivery line, through Delivery Order ${line.throughOrder}`"
          :figures="line.figures"
          :reviews="overview.reviews"
        />
      </template>
      <OverviewRequirementTable
        v-if="overview.combined.requirements.length > 0"
        :requirements="overview.combined.requirements"
        :reviews="overview.reviews"
      />
    </template>
  </div>
</template>
