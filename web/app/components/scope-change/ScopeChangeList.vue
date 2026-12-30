<script setup lang="ts">
/** The Scope Changes of a review, newest first. All are kept, whatever became of them. */
const props = defineProps<{ reviewId: string; changes: ScopeChange[] }>()
const emit = defineEmits<{ changed: [] }>()

const newestFirst = computed(() =>
  props.changes.map((change, index) => ({ change, number: index + 1 })).toReversed(),
)
</script>

<template>
  <p v-if="changes.length === 0" class="text-sm text-muted">No changes have been proposed.</p>
  <div v-else class="space-y-4">
    <ScopeChangeCard
      v-for="{ change, number } in newestFirst"
      :key="change.id"
      :review-id="reviewId"
      :change="change"
      :number="number"
      @changed="emit('changed')"
    />
  </div>
</template>
