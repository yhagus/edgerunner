<script setup lang="ts">
const props = defineProps<{ measures: ProgressMeasures; language?: string }>()

const words = computed(() => reportWords(props.language ?? 'en'))
</script>

<template>
  <dl class="grid gap-3 sm:grid-cols-3">
    <div
      v-for="{ key } in progressMeasures"
      :key="key"
      class="space-y-2 rounded-md border border-default p-4"
    >
      <dt class="text-sm text-muted">{{ words.measures[key] }}</dt>
      <dd class="font-semibold text-highlighted">
        {{ words.measureText(measures[key], measures.total) }}
      </dd>
      <UProgress
        :model-value="measures[key].percent ?? 0"
        :aria-label="words.measures[key]"
        color="neutral"
        size="sm"
      />
    </div>
  </dl>
</template>
