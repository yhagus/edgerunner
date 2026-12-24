<script setup lang="ts">
/** Says in plain words why a Test Run did not pass, and what to do about it. */
const props = defineProps<{
  run: Pick<TestRun, 'status'>
  failure: NonNullable<TestRun['failure']>
}>()

/** Goes on after the API's own message. */
const advice: Record<string, string> = {
  TESTS_FAILED: 'Look at the failed tests below, then at their traces under Artifacts.',
  NO_TESTS_FOUND: `Check the tags and the chosen Test Specs. The mode API only runs those in ${apiFolder}.`,
  TEST_SPEC_NOT_FOUND: 'Someone moved or deleted it since. Choose the Test Specs again.',
  BROWSER_AUTH_STATE_DELETED:
    'It does not run signed out instead. Run it again with another Browser Auth State, or with none.',
  PLAYWRIGHT_FAILED: 'The last output says where. Correct the Test Spec, then run it again.',
  TIMED_OUT: 'Run fewer Test Specs at once, or look for a test that waits for something forever.',
  RUNNER_LOST: 'Run fewer Test Specs at once. If it happens again, ask an administrator.',
}

const color = computed(() => {
  if (props.run.status === 'cancelled') return 'neutral'
  return props.run.status === 'failed' ? 'error' : 'warning'
})
const description = computed(() => advice[props.failure.code])
const detail = computed(() => plainText(props.failure.detail).trim())
</script>

<template>
  <UAlert
    role="region"
    aria-label="Why the Test Run did not pass"
    :color="color"
    variant="subtle"
    :title="failure.message"
    :ui="{ title: 'text-highlighted', description: 'text-default' }"
  >
    <template v-if="description || detail" #description>
      <p v-if="description">{{ description }}</p>
      <pre
        v-if="detail"
        tabindex="0"
        aria-label="Last output"
        class="mt-2 max-h-64 overflow-auto rounded-md bg-default p-3 font-mono text-xs whitespace-pre-wrap text-default"
        >{{ detail }}</pre>
    </template>
  </UAlert>
</template>
