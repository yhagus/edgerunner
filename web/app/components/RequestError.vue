<script setup lang="ts">
import { describeError } from '~/api/api-error'

/** Takes the place of content that failed to load. */
defineProps<{
  title: string
  error: unknown
  /** Wording for the API codes that loading can receive. */
  errorMessages?: Record<string, string>
}>()
const emit = defineEmits<{ retry: [] }>()
</script>

<template>
  <UEmpty
    role="alert"
    variant="naked"
    icon="i-lucide-circle-alert"
    :title="title"
    :description="describeError(error, errorMessages)"
    :actions="[
      { label: 'Try again', color: 'neutral', variant: 'outline', onClick: () => emit('retry') },
    ]"
  />
</template>
