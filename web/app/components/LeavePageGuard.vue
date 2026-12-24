<script setup lang="ts">
import type { RouteLocationNormalized } from 'vue-router'
import { useEventListener } from '@vueuse/core'

/** Asks before the user leaves the page, as long as it `isActive`. */
const props = defineProps<{
  isActive: boolean
  title: string
  description: string
  confirmLabel: string
  /** Does not ask when only the query changes, because the page then stays. */
  allowsQueryChanges?: boolean
}>()

const open = ref(false)
let decide: ((leave: boolean) => void) | undefined

function mayLeave(): boolean | Promise<boolean> {
  if (!props.isActive) return true
  decide?.(false)
  open.value = true
  return new Promise((resolve) => (decide = resolve))
}

onBeforeRouteLeave(mayLeave)
onBeforeRouteUpdate((to: RouteLocationNormalized, from: RouteLocationNormalized) =>
  props.allowsQueryChanges && to.path === from.path ? true : mayLeave(),
)

// Closing or reloading the tab can only show the browser's own question.
useEventListener('beforeunload', (event) => {
  if (props.isActive) event.preventDefault()
})

async function leave() {
  decide?.(true)
}

watch(open, (isOpen) => {
  if (!isOpen) decide?.(false)
})
</script>

<template>
  <ConfirmModal
    v-model:open="open"
    :title="title"
    :description="description"
    :confirm-label="confirmLabel"
    :action="leave"
  />
</template>
