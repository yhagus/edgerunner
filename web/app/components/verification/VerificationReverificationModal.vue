<script setup lang="ts">
/** Withdraws the evidence of a criterion until a fresh check is confirmed. */
const props = defineProps<{
  reviewId: string
  agreementRevision: number
  requirementId: string
  criterion: Pick<CriterionVerification, 'criterionId' | 'text'>
}>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ changed: [] }>()

const toast = useToast()
const { requireReverification } = useVerification()

const input = reactive({ reason: '' })

const { failure, form, saving, submit, dialog } = useSaveForm({
  open,
  errorMessages: verificationErrorMessages,
})

async function handleSubmit() {
  await submit(async () => {
    try {
      await requireReverification(props.reviewId, {
        agreementRevision: props.agreementRevision,
        requirementId: props.requirementId,
        criterionId: props.criterion.criterionId,
        ...input,
      })
    } catch (error) {
      emit('changed')
      throw error
    }
    emit('changed')
    toast.add({ title: 'Required Reverification', color: 'success' })
    open.value = false
  })
}
</script>

<template>
  <UModal
    v-model:open="open"
    v-bind="dialog"
    title="Require Reverification"
    :description="`The earlier evidence of “${criterion.text}” is kept, but no longer counts.`"
  >
    <template #body>
      <UForm
        ref="form"
        :schema="reverificationSchema"
        :state="input"
        class="space-y-4"
        @submit="handleSubmit"
      >
        <UAlert v-if="failure" role="alert" color="error" variant="subtle" :title="failure" />
        <UFormField label="Why the evidence no longer applies" name="reason">
          <UTextarea v-model="input.reason" autoresize :rows="3" :maxrows="10" class="w-full" />
        </UFormField>
        <UButton type="submit" label="Withdraw evidence" :loading="saving" />
      </UForm>
    </template>
  </UModal>
</template>
