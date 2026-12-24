<script setup lang="ts">
/** Switches between the files, the Scenarios and Test Specs in them, and their history. */
const props = defineProps<{
  current: 'files' | 'scenarios' | 'test-specs' | 'history'
  /** The open file or folder, to come back to. */
  path?: string
}>()

const { linkTo, projectId } = useQaAssets()

const tabs = computed(() => [
  { name: 'files', label: 'Files', icon: 'i-lucide-files', to: linkTo({ path: props.path }) },
  {
    name: 'scenarios',
    label: 'Scenarios',
    icon: 'i-lucide-list-checks',
    to: scenariosLink(projectId),
  },
  {
    name: 'test-specs',
    label: 'Test Specs',
    icon: 'i-lucide-tags',
    to: testSpecsLink(projectId),
  },
  {
    name: 'history',
    label: 'History',
    icon: 'i-lucide-history',
    to: linkTo({ view: 'commits' }),
  },
])
</script>

<template>
  <nav aria-label="Views of the QA Assets" class="flex flex-wrap gap-1">
    <UButton
      v-for="{ name, label, icon, to } in tabs"
      :key="name"
      :label="label"
      :icon="icon"
      :to="to"
      :active="name === current"
      :aria-current="name === current ? 'page' : undefined"
      color="neutral"
      variant="ghost"
      active-variant="soft"
    />
  </nav>
</template>
