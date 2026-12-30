<script setup lang="ts">
/** What moved since the previous report. Without one, no change is claimed. */
const props = defineProps<{ changes: ReportContent['changes']; language: string }>()

const words = computed(() => reportWords(props.language))

const movement = computed(() => props.changes?.movement)
const sections = computed(() =>
  movement.value
    ? movementSections(movement.value, words.value.movement).filter(({ items }) => items.length > 0)
    : [],
)
</script>

<template>
  <section class="space-y-3">
    <h3 class="font-semibold text-highlighted">{{ words.text.changesTitle }}</h3>
    <p v-if="!changes || !movement" class="text-sm text-muted">
      {{ words.text.noEarlierReport }}
    </p>
    <template v-else>
      <p class="text-sm text-muted">
        {{ words.text.since }}
        <NuxtTime
          :datetime="changes.since"
          :locale="words.locale"
          date-style="medium"
          time-style="short"
        />.
      </p>
      <ul :aria-label="words.text.changesTitle" class="space-y-1 text-sm">
        <li>{{ words.scopeGrowth(movement.start.total, movement.end.total) }}</li>
        <li v-for="{ key } in progressMeasures" :key="key">
          {{
            words.measureMovement(
              words.measures[key],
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
