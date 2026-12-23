<script setup lang="ts">
import { describeError } from '~/api/api-error'

/**
 * Asks before an action that is hard to undo, runs it and stays open with the
 * reason when it fails.
 */
const props = defineProps<{
  title: string
  description: string
  confirmLabel: string
  action: () => Promise<void>
  /** Wording for the API codes that this action can receive. */
  errorMessages?: Record<string, string>
}>()
const open = defineModel<boolean>('open', { required: true })

const running = ref(false)
const failure = ref<string>()

watch(open, () => (failure.value = undefined))

async function handleConfirm() {
  running.value = true
  failure.value = undefined
  try {
    await props.action()
    open.value = false
  } catch (error) {
    failure.value = describeError(error, props.errorMessages)
  } finally {
    running.value = false
  }
}
</script>

<template>
  <UModal
    v-model:open="open"
    :title="title"
    :description="description"
    :dismissible="!running"
    :ui="{ content: 'max-w-md', footer: 'justify-end' }"
  >
    <template v-if="failure" #body>
      <UAlert role="alert" color="error" variant="subtle" :title="failure" />
    </template>
    <template #footer>
      <UButton
        label="Cancel"
        color="neutral"
        variant="outline"
        :disabled="running"
        @click="open = false"
      />
      <UButton :label="confirmLabel" color="error" :loading="running" @click="handleConfirm" />
    </template>
  </UModal>
</template>
