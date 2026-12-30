<script setup lang="ts">
/** How many requirements are outstanding, restored, recurring and Essential, and which. */
const props = defineProps<{ summary: RegressionSummary; failures: FailureHistory[] }>()

const counts = computed(() => regressionCounts(props.summary, props.failures))
</script>

<template>
  <dl class="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
    <div v-for="count in counts" :key="count.label" class="rounded-md bg-elevated/50 p-3">
      <dt class="text-sm text-muted">{{ count.label }}</dt>
      <dd>
        <span class="text-xl font-semibold text-highlighted">{{ count.requirements.length }}</span>
        <span v-for="name in count.requirements" :key="name" class="block text-sm wrap-anywhere">
          {{ name }}
        </span>
      </dd>
    </div>
  </dl>
</template>
