<script setup lang="ts">
/** A screenshot that reports each rectangle the user drags over it. */
defineProps<{ src: string; alt: string }>()
const emit = defineEmits<{ redact: [mask: ScreenshotMask, image: HTMLImageElement] }>()

let start: { x: number; y: number } | undefined

function handlePointerDown(event: PointerEvent) {
  if (!(event.currentTarget instanceof HTMLImageElement)) return
  event.currentTarget.setPointerCapture(event.pointerId)
  start = { x: event.clientX, y: event.clientY }
}

function handlePointerUp(event: PointerEvent) {
  const image = event.currentTarget
  if (!start || !(image instanceof HTMLImageElement)) return
  const { left, top, width, height } = image.getBoundingClientRect()
  const { naturalWidth, naturalHeight } = image
  const mask = maskFromDrag(
    start,
    { x: event.clientX, y: event.clientY },
    { left, top, width, height, naturalWidth, naturalHeight },
  )
  start = undefined
  if (mask) emit('redact', mask, image)
}
</script>

<template>
  <img
    class="w-full touch-none cursor-crosshair"
    draggable="false"
    :src="src"
    :alt="alt"
    @pointerdown="handlePointerDown"
    @pointerup="handlePointerUp"
    @pointercancel="start = undefined"
  />
</template>
