<script setup lang="ts">
/** A calendar date of a report, which no time zone may move to another day. */
defineProps<{ date: string; locale: string }>()
</script>

<template>
  <NuxtTime :datetime="date" :locale="locale" date-style="medium" time-zone="UTC" />
</template>
