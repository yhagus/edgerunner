<script setup lang="ts">
/** What moved since the previous report. Without one, no change is claimed. */
const props = defineProps<{ changes: ReportContent['changes'] }>()

const movement = computed(() => props.changes?.movement)
const sections = computed(() =>
  movement.value ? movementSections(movement.value).filter(({ items }) => items.length > 0) : [],
)
</script>

<template>
  <section class="space-y-3">
    <h3 class="font-semibold text-highlighted">Changes since the previous report</h3>
    <p v-if="!changes || !movement" class="text-sm text-muted">
      There is no earlier report to compare with, so no change is shown.
    </p>
    <template v-else>
      <p class="text-sm text-muted">
        Since <NuxtTime :datetime="changes.since" date-style="medium" time-style="short" />.
      </p>
      <ul aria-label="Changes since the previous report" class="space-y-1 text-sm">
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
      <div v-for="section in sections" :key="section.title" class="space-y-2">
        <h4 class="text-sm font-medium text-highlighted">{{ section.title }}</h4>
        <ul class="space-y-2 text-sm">
          <li v-for="item in section.items" :key="item.key" class="wrap-anywhere">
            <p>{{ item.text }}</p>
            <p v-if="item.detail" class="whitespace-pre-wrap">{{ item.detail }}</p>
          </li>
        </ul>
      </div>
    </template>
  </section>
</template>
