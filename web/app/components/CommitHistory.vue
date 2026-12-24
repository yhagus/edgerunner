<script setup lang="ts">
/** Frames a list of commits, which are the `<li>` elements in its slot. */
defineProps<{
  isEmpty: boolean
  /** A page can be empty and still not be the last. */
  hasOlder: boolean
  /** What to do when no commit changed the path. */
  emptyAdvice: string
  loadOlder: () => Promise<void>
}>()
</script>

<template>
  <div class="space-y-3">
    <UEmpty
      v-if="isEmpty"
      variant="outline"
      icon="i-lucide-history"
      :title="hasOlder ? 'No commit found yet' : 'No commit changed this path'"
      :description="
        hasOlder
          ? 'The newest commits did not change this path. Search the older ones.'
          : emptyAdvice
      "
    />
    <ul
      v-else
      role="list"
      aria-label="Commits"
      class="divide-y divide-default rounded-md border border-default"
    >
      <slot />
    </ul>
    <UButton
      v-if="hasOlder"
      :label="isEmpty ? 'Search older commits' : 'Load older commits'"
      color="neutral"
      variant="outline"
      loading-auto
      @click="loadOlder"
    />
  </div>
</template>
