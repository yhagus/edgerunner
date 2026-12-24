<script setup lang="ts">
/**
 * Lists the QA Findings of a Project. The form and one finding are pages in
 * `qa-findings/`, which take the place of the list.
 */
definePageMeta({
  permission: 'qa_findings:read',
  navigation: { section: 'project', label: 'QA Findings', icon: 'i-lucide-bug', order: 40 },
})

const route = useRoute()
const isListOpen = computed(() => route.name === 'projects-projectId-qa-findings')
</script>

<template>
  <QaFindingList v-if="isListOpen" />
  <NuxtPage v-else />
</template>
