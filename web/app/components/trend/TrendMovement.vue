<script setup lang="ts">
/** Why the figures moved, in plain words. */
const props = defineProps<{ movement: Trend['movement']; failures: FailureHistory[] }>()

const headingId = useId()
const sections = computed(() => movementSections(props.movement))
</script>

<template>
  <section :aria-labelledby="headingId" class="space-y-4">
    <h3 :id="headingId" class="font-semibold text-highlighted">What moved in this period</h3>
    <ul class="space-y-1 text-sm">
      <li>{{ scopeGrowthText(movement.start.total, movement.end.total) }}</li>
      <li v-for="{ key, label } in progressMeasures" :key="key">
        {{
          measureMovementText(
            label,
            movement.start[key],
            movement.start.total,
            movement.end[key],
            movement.end.total,
          )
        }}
      </li>
    </ul>
    <RegressionCounts :summary="movement.summary" :failures="failures" />
    <div v-for="section in sections" :key="section.title" class="space-y-2">
      <h4 class="text-sm font-medium text-highlighted">{{ section.title }}</h4>
      <p v-if="section.items.length === 0" class="text-sm text-muted">{{ section.empty }}</p>
      <ul v-else :aria-label="section.title" class="space-y-2 text-sm">
        <li v-for="item in section.items" :key="item.key" class="wrap-anywhere">
          <p>{{ item.text }}</p>
          <p v-if="item.detail" class="whitespace-pre-wrap">{{ item.detail }}</p>
          <p class="text-muted">
            <NuxtTime :datetime="item.at" date-style="medium" time-style="short" />
          </p>
        </li>
      </ul>
    </div>
    <div v-if="movement.changes.length > 0" class="space-y-2">
      <h4 class="text-sm font-medium text-highlighted">What entered or left each measure</h4>
      <ul class="text-sm wrap-anywhere text-muted">
        <li v-for="change in movement.changes" :key="`${change.requirementId}-${change.measure}`">
          {{ changeText(change) }}
        </li>
      </ul>
    </div>
  </section>
</template>
