<script setup lang="ts">
/** Records QA's advice on the revision of the agreement that QA saw. */
const props = defineProps<{ reviewId: string; agreementRevision: number }>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ changed: [] }>()

const toast = useToast()
const { recommendReadiness } = useProgress()

const input = reactive({
  status: undefined as keyof typeof readinessStatuses | undefined,
  summary: '',
  nextActions: '',
})
const statusItems = Object.entries(readinessStatuses).map(([value, { label }]) => ({
  value,
  label,
}))

const { failure, form, saving, submit, dialog } = useSaveForm({
  open,
  errorMessages: verificationErrorMessages,
})

async function handleSubmit() {
  const { status, summary, nextActions } = input
  if (!status) return
  await submit(async () => {
    try {
      await recommendReadiness(props.reviewId, {
        agreementRevision: props.agreementRevision,
        status,
        summary,
        nextActions: nextActionLines(nextActions),
      })
    } catch (error) {
      emit('changed')
      throw error
    }
    emit('changed')
    toast.add({ title: 'Recorded the recommendation', color: 'success' })
    open.value = false
  })
}
</script>

<template>
  <UModal
    v-model:open="open"
    v-bind="dialog"
    title="Record QA recommendation"
    description="It cannot be better than the confirmed evidence supports, and it cannot be edited later."
  >
    <template #body>
      <UForm
        ref="form"
        :schema="recommendationSchema"
        :state="input"
        class="space-y-4"
        @submit="handleSubmit"
      >
        <UAlert v-if="failure" role="alert" color="error" variant="subtle" :title="failure" />
        <UFormField name="status">
          <URadioGroup v-model="input.status" legend="Recommendation" :items="statusItems" />
        </UFormField>
        <UFormField label="Reasons and risks" name="summary">
          <UTextarea v-model="input.summary" autoresize :rows="3" :maxrows="10" class="w-full" />
        </UFormField>
        <UFormField label="Next actions" name="nextActions" help="One per line.">
          <UTextarea
            v-model="input.nextActions"
            autoresize
            :rows="2"
            :maxrows="10"
            class="w-full"
          />
        </UFormField>
        <UButton type="submit" label="Save recommendation" :loading="saving" />
      </UForm>
    </template>
  </UModal>
</template>
