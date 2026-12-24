<script setup lang="ts">
/** Names who launched a Test Run: a user, or the agent for one. */
const props = defineProps<{ run: Pick<TestRun, 'launchedBy' | 'chatThreadId'> }>()

const text = computed(() => {
  const name = props.run.launchedBy?.name ?? 'a deleted user'
  return props.run.chatThreadId ? `by the agent for ${name}` : `by ${name}`
})
</script>

<template>
  <span>{{ text }}</span>
</template>
