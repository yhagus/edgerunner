<script setup lang="ts">
/** One small chart per measure, so that equal values do not hide each other. */
defineProps<{ trend: Trend }>()

const headingId = useId()
</script>

<template>
  <section :aria-labelledby="headingId" class="space-y-3">
    <h3 :id="headingId" class="font-semibold text-highlighted">Actual and planned over time</h3>
    <p class="text-sm text-muted">
      The line is what was reached, as a share of the requirements agreed at the time. A ring is a
      Planned Checkpoint.
    </p>
    <TrendChart
      v-for="{ key, label } in progressMeasures"
      :key="key"
      :measure="key"
      :label="label"
      :points="trend.points"
      :checkpoints="trend.checkpoints"
    />
  </section>
</template>
