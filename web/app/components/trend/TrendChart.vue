<script setup lang="ts">
/** One measure from 0 to 100% over time, as a stepped line with its checkpoints. */
const props = defineProps<{
  measure: MeasureKey
  label: string
  points: TrendPoint[]
  checkpoints: CheckpointResult[]
}>()

const size = { width: 560, height: 100 }
const margin = { left: 40, top: 10, right: 12, bottom: 22 }
const viewBox = `0 0 ${margin.left + size.width + margin.right} ${margin.top + size.height + margin.bottom}`
const gridlines = [0, 50, 100]

const chart = computed(() =>
  trendChart({ key: props.measure, size, points: props.points, checkpoints: props.checkpoints }),
)
const firstAndLast = computed(() => {
  const times = [
    ...props.points.map(({ at }) => at),
    ...props.checkpoints.map(({ planned }) => lastInstantOf(planned.date)),
  ].toSorted((a, b) => Date.parse(a) - Date.parse(b))
  return { first: dayText(times[0]), last: dayText(times.at(-1)) }
})

function dayText(instant: string | undefined): string {
  return instant
    ? new Date(instant).toLocaleDateString(undefined, { dateStyle: 'medium', timeZone: 'UTC' })
    : ''
}

function momentText(instant: string): string {
  return new Date(instant).toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short' })
}
</script>

<template>
  <figure :aria-label="label" class="space-y-1">
    <figcaption class="text-sm font-medium text-highlighted">{{ label }}</figcaption>
    <svg :viewBox="viewBox" class="w-full text-xs">
      <g :transform="`translate(${margin.left} ${margin.top})`">
        <g v-for="percent in gridlines" :key="percent">
          <line
            x1="0"
            :x2="size.width"
            :y1="size.height - percent"
            :y2="size.height - percent"
            stroke="var(--ui-border)"
          />
          <text x="-8" :y="size.height - percent + 4" text-anchor="end" fill="var(--ui-text-muted)">
            {{ percent }}%
          </text>
        </g>
        <path :d="chart.path" fill="none" class="stroke-primary" stroke-width="2" />
        <g v-for="(point, index) in chart.actual" :key="index">
          <circle :cx="point.x" :cy="point.y" r="4" class="fill-primary" stroke="var(--ui-bg)" />
          <circle :cx="point.x" :cy="point.y" r="10" fill="transparent">
            <title>
              {{ momentText(point.at) }}: {{ point.count }} of {{ point.total }} ({{
                point.percent
              }}%)
            </title>
          </circle>
        </g>
        <circle
          v-for="planned in chart.planned"
          :key="planned.date"
          :cx="planned.x"
          :cy="planned.y"
          r="6"
          fill="transparent"
          stroke="var(--ui-text-highlighted)"
          stroke-width="2"
        >
          <title>Planned for {{ planned.date }}: {{ planned.percent }}%</title>
        </circle>
        <text x="0" :y="size.height + 18" fill="var(--ui-text-muted)">
          {{ firstAndLast.first }}
        </text>
        <text :x="size.width" :y="size.height + 18" text-anchor="end" fill="var(--ui-text-muted)">
          {{ firstAndLast.last }}
        </text>
      </g>
    </svg>
  </figure>
</template>
