<script setup lang="ts">
/**
 * The live browser of a Test Run, of which its owner can take control, in one tab at a time.
 * Control ends soon after this is gone, because it needs the connection.
 */
const props = defineProps<{
  run: TestRun
  takeover: ReturnType<typeof useTakeover>
  title?: string
}>()
defineSlots<{ actions?(): unknown }>()

// Before that, there is no browser to control.
watch(
  () => props.run.preview === 'live',
  () => void props.takeover.refresh(),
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
