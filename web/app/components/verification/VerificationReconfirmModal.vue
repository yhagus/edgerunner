<script setup lang="ts">
/** Records that an earlier success still applies to this delivery. */
const props = defineProps<{
  reviewId: string
  agreementRevision: number
  requirementId: string
  criterion: CriterionVerification
  source: PriorEvidence
}>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ changed: [] }>()

const toast = useToast()
const { reconfirmEvidence } = useVerification()

const input = reactive({ observation: '' })

const { failure, form, saving, submit, dialog } = useSaveForm({
  open,
  errorMessages: verificationErrorMessages,
})

async function handleSubmit() {
  await submit(async () => {
    try {
      await reconfirmEvidence(props.reviewId, {
        agreementRevision: props.agreementRevision,
        requirementId: props.requirementId,
        criterionId: props.criterion.criterionId,
        sourceAttemptId: props.source.attempt.id,
        ...input,
      })
    } catch (error) {
      emit('changed')
      throw error
    }
    emit('changed')
    toast.add({ title: 'Reconfirmed the evidence', color: 'success' })
    open.value = false
  })
}
</script>

<template>
  <UModal
    v-model:open="open"
    v-bind="dialog"
    title="Reconfirm earlier evidence"
    :description="`The success observed in ${source.reviewName} counts as met in this review.`"
  >
    <template #body>
      <UForm
        ref="form"
        :schema="reconfirmSchema"
        :state="input"
        class="space-y-4"
        @submit="handleSubmit"
      >
        <UAlert v-if="failure" role="alert" color="error" variant="subtle" :title="failure" />
        <UFormField label="Why it still applies" name="observation">
          <UTextarea
            v-model="input.observation"
            autoresize
            :rows="3"
            :maxrows="10"
            class="w-full"
          />
        </UFormField>
        <UButton type="submit" label="Reconfirm evidence" :loading="saving" />
      </UForm>
    </template>
  </UModal>
</template>
