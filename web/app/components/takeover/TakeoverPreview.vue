<script setup lang="ts">
/**
 * The live browser of a Test Run, of which one user at a time can take control.
 * `latestTakeover` is what the events of the run told last. Control ends when
 * this is no longer shown.
 */
const props = defineProps<{
  run: TestRun
  latestTakeover: Takeover | undefined
  title?: string
}>()
defineSlots<{ actions?(): unknown }>()

const takeover = useTakeover(props.run.id, () => props.latestTakeover)
// Before that, there is no browser to control.
watch(
  () => props.run.preview === 'live',
  () => void takeover.refresh(),
)
</script>

<template>
  <LiveBrowserPreview
    :run="run"
    :title="title"
    :interactive="takeover.isHolder.value"
    @viewer="takeover.handleViewer"
  >
    <template #actions><slot name="actions" /></template>
    <template #controls="{ isLive, focusScreen, pressKeys, focusControls }">
      <TakeoverControls
        :run="run"
        :takeover="takeover"
        :is-live="isLive"
        @focus-screen="focusScreen"
        @press-keys="pressKeys"
        @changed="focusControls"
      />
    </template>
  </LiveBrowserPreview>
</template>
