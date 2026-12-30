<script setup lang="ts">
defineProps<{ measures: ProgressMeasures }>()
</script>

<template>
  <dl class="grid gap-3 sm:grid-cols-3">
    <div
      v-for="{ key, label } in progressMeasures"
      :key="key"
      class="space-y-2 rounded-md border border-default p-4"
    >
      <dt class="text-sm text-muted">{{ label }}</dt>
      <dd class="font-semibold text-highlighted">
        {{ measureText(measures[key], measures.total) }}
      </dd>
      <UProgress
        :model-value="measures[key].percent ?? 0"
        :aria-label="label"
        color="neutral"
        size="sm"
      />
    </div>
  </dl>
</template>
