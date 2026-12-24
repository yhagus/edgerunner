<script setup lang="ts">
/** The browser that the agent explores with, live. The user can put it away to read. */
const props = defineProps<{ run: TestRun }>()
const isShown = defineModel<boolean>('shown', { required: true })
// Another browser renders this component anew.
const latestTakeover = useTakeoverEvents(props.run.id)
</script>

<template>
  <TakeoverPreview
    v-if="isShown"
    :run="run"
    :latest-takeover="latestTakeover"
    title="Agent's browser"
  >
    <template #actions>
      <UButton
        :to="testRunLink(run.projectId, run.id)"
        icon="i-lucide-external-link"
        color="neutral"
        variant="ghost"
        aria-label="Open its Test Run"
      />
      <UButton
        icon="i-lucide-eye-off"
        color="neutral"
        variant="ghost"
        aria-label="Hide the browser"
        @click="isShown = false"
      />
    </template>
  </TakeoverPreview>
  <section
    v-else
    aria-label="Agent's browser"
    class="flex items-center justify-between gap-2 rounded-md border border-default px-3 py-1 text-sm"
  >
    <p>The agent is using a browser</p>
    <UButton
      label="Show"
      icon="i-lucide-eye"
      color="neutral"
      variant="ghost"
      @click="isShown = true"
    />
  </section>
</template>
