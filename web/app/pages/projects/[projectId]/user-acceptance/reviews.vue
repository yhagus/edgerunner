<script setup lang="ts">
/**
 * The Acceptance Reviews of a Project. The form and one review are pages in
 * `reviews/`, which take the place of the list.
 */
const route = useRoute()
const isListOpen = computed(() => route.name === 'projects-projectId-user-acceptance-reviews')
</script>

<template>
  <AcceptanceReviewList v-if="isListOpen" />
  <NuxtPage v-else />
</template>
