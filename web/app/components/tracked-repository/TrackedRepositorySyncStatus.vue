<script setup lang="ts">
/** Shows where the sync of a Tracked Repository stands, and announces changes. */
const props = defineProps<{ syncStatus: string }>()

const badges = {
  pending: { label: 'Not synced yet', color: 'neutral', icon: 'i-lucide-circle-dashed' },
  queued: { label: 'Queued', color: 'info', icon: 'i-lucide-clock' },
  syncing: { label: 'Syncing', color: 'info', icon: 'i-lucide-loader-circle' },
  synced: { label: 'Synced', color: 'success', icon: 'i-lucide-check' },
  failed: { label: 'Failed', color: 'error', icon: 'i-lucide-circle-alert' },
} as const

const badge = computed(() => {
  const isKnown = (status: string): status is keyof typeof badges => status in badges
  return isKnown(props.syncStatus) ? badges[props.syncStatus] : badges.pending
})
</script>

<template>
  <span role="status">
    <UBadge
      v-bind="badge"
      variant="subtle"
      :ui="{ leadingIcon: syncStatus === 'syncing' ? 'motion-safe:animate-spin' : '' }"
    />
  </span>
</template>
