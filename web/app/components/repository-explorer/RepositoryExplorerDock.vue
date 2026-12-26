<script setup lang="ts">
import { useLocalStorage } from '@vueuse/core'

const props = defineProps<{ available: number }>()
const emit = defineEmits<{ close: [] }>()

const minimum = 360
// Keep enough space for the prompt and project controls beside Explorer.
const maximum = computed(() => Math.max(minimum, Math.floor(props.available) - 400))
const preferred = useLocalStorage('project-explorer-width', 0)
const defaultWidth = computed(() =>
  Math.round(Math.min(620, Math.max(552, props.available * 0.38))),
)
const drag = ref<{ pointer: number; startX: number; startWidth: number }>()
const preview = ref<number>()

function clamp(value: number) {
  return Math.round(Math.max(minimum, Math.min(maximum.value, value)))
}
const width = computed(() => clamp(preview.value ?? (preferred.value || defaultWidth.value)))

function start(event: PointerEvent) {
  if (event.button !== 0 || drag.value) return
  const handle = event.currentTarget as HTMLElement
  handle.setPointerCapture(event.pointerId)
  drag.value = { pointer: event.pointerId, startX: event.clientX, startWidth: width.value }
}

function move(event: PointerEvent) {
  const origin = drag.value
  if (origin?.pointer !== event.pointerId) return
  preview.value = clamp(origin.startWidth + origin.startX - event.clientX)
}

function finish(event: PointerEvent) {
  if (event.pointerId !== drag.value?.pointer) return
  if (event.type === 'pointerup' && preview.value !== undefined) preferred.value = preview.value
  preview.value = undefined
  drag.value = undefined
}
</script>

<template>
  <aside
    id="project-explorer"
    aria-label="Explorer"
    class="relative flex shrink-0 flex-col border-s border-default bg-muted/30 p-4"
    :style="{ width: width + 'px' }"
  >
    <div
      role="separator"
      tabindex="0"
      aria-label="Resize Explorer"
      aria-orientation="vertical"
      aria-controls="project-explorer"
      :aria-valuemin="minimum"
      :aria-valuemax="maximum"
      :aria-valuenow="width"
      :aria-valuetext="`${width} pixels`"
      title="Drag or use the arrow keys to resize. Double-click to reset."
      class="group absolute inset-y-0 -start-1.5 z-10 flex w-3 touch-none cursor-col-resize items-center justify-center outline-none select-none"
      @pointerdown="start"
      @pointermove="move"
      @pointerup="finish"
      @pointercancel="finish"
      @lostpointercapture="finish"
      @keydown.left.prevent="preferred = clamp(width + 24)"
      @keydown.right.prevent="preferred = clamp(width - 24)"
      @keydown.home.prevent="preferred = minimum"
      @keydown.end.prevent="preferred = maximum"
      @keydown.enter.prevent="preferred = 0"
      @dblclick="preferred = 0"
    >
      <span
        class="h-10 w-1 rounded-full transition-colors group-hover:bg-primary group-focus-visible:bg-primary"
        :class="drag ? 'bg-primary' : 'bg-accented'"
      />
    </div>
    <RepositoryExplorerPanel docked @close="emit('close')" />
  </aside>
</template>
