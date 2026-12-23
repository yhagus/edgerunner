<script setup lang="ts">
import { useEventListener } from '@vueuse/core'

/** Asks before leaving the page while there are unsaved changes. */
const props = defineProps<{ hasChanges: boolean }>()

const open = ref(false)
let decide: ((leave: boolean) => void) | undefined

function mayLeave(): boolean | Promise<boolean> {
  if (!props.hasChanges) return true
  decide?.(false)
  open.value = true
  return new Promise((resolve) => (decide = resolve))
}

onBeforeRouteLeave(mayLeave)
onBeforeRouteUpdate(mayLeave)

// Closing or reloading the tab can only show the browser's own question.
useEventListener('beforeunload', (event) => {
  if (props.hasChanges) event.preventDefault()
})

async function discardChanges() {
  decide?.(true)
}

watch(open, (isOpen) => {
  if (!isOpen) decide?.(false)
})
</script>

<template>
  <ConfirmModal
    v-model:open="open"
    title="Discard unsaved changes?"
    description="What you changed on this page since the last save is lost."
    confirm-label="Discard changes"
    :action="discardChanges"
  />
</template>
