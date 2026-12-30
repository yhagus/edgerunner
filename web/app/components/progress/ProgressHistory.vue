<script setup lang="ts">
/** Every dated measurement with why it was taken, latest first. */
const props = defineProps<{ history: Measurement[] }>()

const headingId = useId()
const newestFirst = computed(() => props.history.toReversed())
</script>

<template>
  <section :aria-labelledby="headingId" class="space-y-3">
    <h3 :id="headingId" class="font-semibold text-highlighted">Measurement history</h3>
    <ol aria-label="Measurements" class="space-y-2">
      <li
        v-for="measurement in newestFirst"
        :key="measurement.at"
        class="space-y-2 rounded-md border border-default p-3 text-sm"
      >
        <p class="text-muted">
          <NuxtTime :datetime="measurement.at" date-style="medium" time-style="medium" />, revision
          {{ measurement.agreementRevision }}
        </p>
        <ul class="wrap-anywhere text-highlighted">
          <li v-for="(cause, index) in measurement.causes" :key="index">
            {{ causeText(cause) }}
          </li>
        </ul>
        <dl class="flex flex-wrap gap-x-4 gap-y-1">
          <div v-for="{ key, label } in progressMeasures" :key="key" class="flex gap-1">
            <dt class="text-muted">{{ label }}</dt>
            <dd>
              {{ measureText(measurement.measures[key], measurement.measures.total) }}
            </dd>
          </div>
        </dl>
        <ul v-if="measurement.changes.length > 0" class="wrap-anywhere text-muted">
          <li
            v-for="change in measurement.changes"
            :key="`${change.requirementId}-${change.measure}`"
          >
            {{ changeText(change) }}
          </li>
        </ul>
      </li>
    </ol>
  </section>
</template>
