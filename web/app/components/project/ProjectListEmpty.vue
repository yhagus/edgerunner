<script setup lang="ts">
import type { EmptyProps } from '@nuxt/ui'

/** Says why a list of Projects is empty. */
const props = defineProps<{ scope: ProjectScope; search?: string }>()
const emit = defineEmits<{ clearSearch: [] }>()

const noProjects = {
  icon: 'i-lucide-folder',
  title: 'No Projects yet',
  description: 'A Project holds the Tracked Repositories and QA Assets of one product under test.',
}
const emptyScopes: Record<ProjectScope, EmptyProps> = {
  accessible: noProjects,
  all: noProjects,
  owned: {
    icon: 'i-lucide-folder',
    title: 'You own no Projects',
    description: 'You own the Projects that you create.',
  },
  shared: {
    icon: 'i-lucide-users',
    title: 'No Projects are shared with you',
    description: 'The owner of a Project can share it with you.',
  },
}

const message = computed((): EmptyProps => {
  if (!props.search) return emptyScopes[props.scope]
  return {
    icon: 'i-lucide-search-x',
    title: `No Project matches “${props.search}”`,
    actions: [
      {
        label: 'Clear search',
        color: 'neutral',
        variant: 'outline',
        onClick: () => emit('clearSearch'),
      },
    ],
  }
})
</script>

<template>
  <UEmpty variant="naked" v-bind="message" />
</template>
