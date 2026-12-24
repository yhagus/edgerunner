<script setup lang="ts">
/** Says that a queued turn or Test Run waits, because as many runners as allowed are busy. */
defineProps<{ since: string }>()
</script>

<template>
  <p>Waiting for a runner since <RunnerWaitStart :since="since" /></p>
  <p class="text-muted">
    All runners are busy. This starts by itself when it is next in line, and the wait does not count
    toward its time limit.
  </p>
</template>
