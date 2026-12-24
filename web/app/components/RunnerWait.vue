<script setup lang="ts">
/** Says that a queued turn or Test Run waits, because as many runners as allowed are busy. */
defineProps<{ since: string }>()
</script>

<template>
  <p>Waiting for a runner since <RunnerWaitStart :since="since" /></p>
  <p class="text-muted">All runners are busy. It starts by itself when it is next in line.</p>
</template>
