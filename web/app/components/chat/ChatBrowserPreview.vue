<script setup lang="ts">
/** The browser that the agent explores with, live. The user can put it away to read. */
const props = defineProps<{
  run: TestRun
  /** What the events of the thread told last about control of this browser. */
  latestTakeover: Takeover | undefined
}>()
const isShown = defineModel<boolean>('shown', { required: true })
// Another browser renders this component anew.
const takeover = useTakeover(props.run.id, () => props.latestTakeover)
const { isHolder } = takeover
</script>

<template>
  <div>
    <!-- Control is bound to the connection of the preview, which therefore stays while hidden. -->
    <TakeoverPreview
      v-if="isShown || isHolder"
      v-show="isShown"
      :run="run"
      :takeover="takeover"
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
      v-if="!isShown"
      aria-label="Agent's browser"
      class="flex items-center justify-between gap-2 rounded-md border border-default px-3 py-1 text-sm"
    >
      <p>
        {{
          isHolder
            ? 'You still have control of the browser, and the agent waits'
            : 'The agent is using a browser'
        }}
      </p>
      <UButton
        label="Show"
        icon="i-lucide-eye"
        color="neutral"
        variant="ghost"
        @click="isShown = true"
      />
    </section>
  </div>
</template>
