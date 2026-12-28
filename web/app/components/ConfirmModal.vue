<script setup lang="ts">
import { describeError } from '~/api/api-error'

/**
 * Asks before an action that is hard to undo, runs it and stays open with the
 * reason when it fails.
 */
const props = withDefaults(
  defineProps<{
    title: string
    description: string
    confirmLabel: string
    /** `primary` for an action that takes nothing away from anybody. */
    confirmColor?: 'error' | 'primary'
    action: () => Promise<void>
    /** Wording for the API codes that this action can receive. */
    errorMessages?: Record<string, string>
  }>(),
  { confirmColor: 'error' },
)
const open = defineModel<boolean>('open', { required: true })

/** Adds to the reason why the action failed. */
defineSlots<{ 'failure-details'?(props: { error: unknown }): unknown }>()

const running = ref(false)
const failure = shallowRef<{ error: unknown }>()

watch(open, () => (failure.value = undefined))

async function handleConfirm() {
  running.value = true
  failure.value = undefined
  try {
    await props.action()
    open.value = false
  } catch (error) {
    failure.value = { error }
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
    :close="{ disabled: running }"
    :ui="{ content: 'max-w-md', footer: 'justify-end' }"
  >
    <template v-if="failure" #body>
      <UAlert
        role="alert"
        color="error"
        variant="subtle"
        :title="describeError(failure.error, errorMessages)"
      />
      <slot name="failure-details" :error="failure.error" />
    </template>
    <template #footer>
      <UButton
        label="Cancel"
        color="neutral"
        variant="outline"
        :disabled="running"
        @click="open = false"
      />
      <UButton
        :label="confirmLabel"
        :color="confirmColor"
        :loading="running"
        @click="handleConfirm"
      />
    </template>
  </UModal>
</template>
