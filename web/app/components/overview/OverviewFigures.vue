<script setup lang="ts">
/**
 * The measures of the selected deliveries, with what they cover, or the
 * requirements that keep them from being measured.
 */
const props = defineProps<{ title: string; figures: ScopeFigures; reviews: OverviewReview[] }>()

const headingId = useId()
const state = computed(() => figuresState(props.figures.measures))
</script>

<template>
  <section :aria-labelledby="headingId" class="space-y-4">
    <h2 :id="headingId" class="font-semibold text-highlighted">{{ title }}</h2>
    <UAlert
      v-if="state.kind === 'conflicting'"
      color="warning"
      variant="subtle"
      icon="i-lucide-git-fork"
      title="No figures: some requirements have more than one applicable delivery"
    >
      <template #description>
        <p>
          Tick one of the deliveries of each requirement below, along with those of the other lines
          you want to count.
        </p>
        <ul aria-label="Requirements to choose a delivery for" class="mt-2 space-y-1">
          <li v-for="conflict in figures.conflicts" :key="conflict.requirementId">
            <span class="font-mono">{{ conflict.reference }}</span> {{ conflict.title }}:
            {{ reviewNames(conflict.reviewIds, reviews) }}
          </li>
        </ul>
      </template>
    </UAlert>
    <p v-else-if="state.kind === 'empty'" class="text-sm text-muted">
      No scope has been agreed in the selected deliveries, so there is no progress to measure.
    </p>
    <template v-else>
      <p class="text-sm text-muted">
        Counts each of {{ state.measures.total }} agreed
        {{ state.measures.total === 1 ? 'requirement' : 'requirements' }} once, from
        {{ reviewNames(figures.reviewIds, reviews) }}. This is not the completion of the Project.
      </p>
      <ProgressMeasureCards :measures="state.measures" />
      <ProgressBreakdown
        caption="By Business Area"
        group-label="Business Area"
        :rows="areaRows(figures.areas)"
      />
      <ProgressBreakdown
        caption="By priority"
        group-label="Priority"
        :rows="priorityRows(figures.priorities)"
      />
    </template>
  </section>
</template>
