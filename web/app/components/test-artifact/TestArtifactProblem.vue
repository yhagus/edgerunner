<script setup lang="ts">
import { apiErrorOf } from '~/api/api-error'

/** Takes the place of a Test Artifact that did not load, for example because it expired. */
const props = defineProps<{ error: unknown }>()
const emit = defineEmits<{ retry: [] }>()

const isGone = computed(() => apiErrorOf(props.error)?.status === 404)
</script>

<template>
  <UEmpty
    v-if="isGone"
    role="alert"
    variant="naked"
    icon="i-lucide-archive-x"
    title="This Test Artifact no longer exists"
    description="The platform deletes Test Artifacts after some time. The results of the Test Run stay."
  />
  <RequestError
    v-else
    title="The Test Artifact could not load"
    :error="error"
    @retry="emit('retry')"
  />
</template>
