<script setup lang="ts">
/**
 * The requirement library of a Project. The form and one requirement are pages
 * in `requirements/`, which take the place of the list.
 */
const route = useRoute()
const isListOpen = computed(() => route.name === 'projects-projectId-user-acceptance-requirements')
</script>

<template>
  <BusinessRequirementList v-if="isListOpen" />
  <NuxtPage v-else />
</template>
