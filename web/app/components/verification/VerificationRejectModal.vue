<script setup lang="ts">
/** Refuses proposed results. They stay in the history and never count. */
const props = defineProps<{ reviewId: string; attemptIds: string[] }>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ changed: [] }>()

const toast = useToast()
const { rejectAttempts } = useVerification()

const input = reactive({ reason: '' })

const { failure, form, saving, submit, dialog } = useSaveForm({
  open,
  errorMessages: verificationErrorMessages,
})

async function handleSubmit() {
  await submit(async () => {
    try {
      await rejectAttempts(props.reviewId, { attemptIds: props.attemptIds, ...input })
    } catch (error) {
      // Shows what somebody else decided, behind the reason.
      emit('changed')
      throw error
    }
    emit('changed')
    toast.add({ title: 'Rejected the results', color: 'success' })
    open.value = false
  })
}
</script>

<template>
  <UModal
    v-model:open="open"
    v-bind="dialog"
    :title="
      attemptIds.length === 1 ? 'Reject this result?' : `Reject ${attemptIds.length} results?`
    "
    description="Rejected results stay in the history and never count."
  >
    <template #body>
      <UForm
        ref="form"
        :schema="rejectionSchema"
        :state="input"
        class="space-y-4"
        @submit="handleSubmit"
      >
        <UAlert v-if="failure" role="alert" color="error" variant="subtle" :title="failure" />
        <UFormField label="Reason" name="reason">
          <UTextarea v-model="input.reason" autoresize :rows="3" :maxrows="10" class="w-full" />
        </UFormField>
        <UButton type="submit" label="Reject" color="error" :loading="saving" />
      </UForm>
    </template>
  </UModal>
</template>
