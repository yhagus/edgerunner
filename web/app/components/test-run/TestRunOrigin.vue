<script setup lang="ts">
/** Names the Run Preset and the Scheduled Run that launched a Test Run, also deleted ones. */
defineProps<{ run: Pick<TestRun, 'runPresetName' | 'scheduledRunName'> }>()
</script>

<template>
  <p v-if="run.runPresetName || run.scheduledRunName" class="flex flex-wrap gap-x-3">
    <span v-if="run.runPresetName" class="wrap-anywhere">
      <UIcon name="i-lucide-bookmark" class="align-text-bottom" aria-hidden="true" />
      <span class="sr-only">Run Preset</span>
      {{ run.runPresetName }}
    </span>
    <span v-if="run.scheduledRunName" class="wrap-anywhere">
      <UIcon name="i-lucide-calendar-clock" class="align-text-bottom" aria-hidden="true" />
      <span class="sr-only">Scheduled Run</span>
      {{ run.scheduledRunName }}
    </span>
  </p>
</template>
