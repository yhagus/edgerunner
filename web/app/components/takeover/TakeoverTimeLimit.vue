<script setup lang="ts">
import { useNow } from '@vueuse/core'

/** Says when a Test Run is stopped, although somebody has control of its browser. */
const props = defineProps<{ timeLimitAt: string }>()

const now = useNow({ interval: 1000 })
const remaining = computed(() =>
  Math.max(0, Math.floor((Date.parse(props.timeLimitAt) - now.value.getTime()) / 1000) * 1000),
)

const shortMilliseconds = 5 * 60_000
</script>

<template>
  <p
    class="flex items-start gap-1.5 text-xs"
    :class="remaining < shortMilliseconds ? 'text-highlighted' : 'text-muted'"
  >
    <UIcon
      name="i-lucide-timer"
      class="mt-px size-3.5 shrink-0"
      :class="{ 'text-warning': remaining < shortMilliseconds }"
    />
    <span class="tabular-nums">
      The time limit keeps running: this Test Run is stopped in {{ durationText(remaining) }}, at
      <NuxtTime :datetime="timeLimitAt" time-style="short" />.
    </span>
  </p>
</template>
