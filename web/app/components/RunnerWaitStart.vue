<script setup lang="ts">
/** The time when a wait for a runner began, with the date unless that is today. */
const props = defineProps<{ since: string }>()

const isToday = computed(() => new Date(props.since).toDateString() === new Date().toDateString())
</script>

<template>
  <NuxtTime :datetime="since" :date-style="isToday ? undefined : 'medium'" time-style="short" />
</template>
