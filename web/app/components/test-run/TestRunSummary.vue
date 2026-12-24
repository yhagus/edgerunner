<script setup lang="ts">
/** The counts of a Test Run in a few words, such as "11 of 12 passed, 1 failed". */
const props = defineProps<{ counts: TestRunCounts }>()

const text = computed(() => {
  const { total, passed, failed, flaky, skipped } = props.counts
  if (total === 0) return 'No tests'
  const others = [
    failed > 0 && `${failed} failed`,
    flaky > 0 && `${flaky} flaky`,
    skipped > 0 && `${skipped} skipped`,
  ]
  return [`${passed} of ${total} passed`, ...others.filter(Boolean)].join(', ')
})
</script>

<template>
  <span class="tabular-nums">{{ text }}</span>
</template>
