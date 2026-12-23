<script setup lang="ts">
/** Takes the place of the code until a Tracked Repository has synced once. */
const props = defineProps<{ repository: TrackedRepository }>()

const state = computed(() => {
  const { syncError, syncStatus } = props.repository
  if (isSyncing(props.repository)) {
    return {
      icon: 'i-lucide-refresh-cw',
      title: 'The first sync is running',
      description: 'The code appears here as soon as it is done.',
    }
  }
  if (syncStatus === 'failed' && syncError) {
    const { title, advice } = describeSyncError(syncError)
    return { icon: 'i-lucide-circle-alert', title, description: advice }
  }
  return {
    icon: 'i-lucide-refresh-cw-off',
    title: 'This repository has not been synced yet',
    description: 'Its code appears here after the first successful sync.',
  }
})
</script>

<template>
  <UEmpty
    role="status"
    variant="outline"
    v-bind="state"
    :actions="[
      {
        label: 'Open Tracked Repositories',
        color: 'neutral',
        variant: 'outline',
        to: `/projects/${repository.projectId}/tracked-repositories`,
      },
    ]"
  />
</template>
