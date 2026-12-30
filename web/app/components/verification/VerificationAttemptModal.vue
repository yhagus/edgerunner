<script setup lang="ts">
/** Records one check of a criterion, as a proposal until QA confirms it. */
const props = defineProps<{
  reviewId: string
  agreementRevision: number
  requirementId: string
  criterion: CriterionVerification
  /** The attempt that was recorded wrongly, when this one corrects it. */
  corrects?: VerificationAttempt
}>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ changed: [] }>()

const toast = useToast()
const { recordAttempt } = useVerification()

const input = reactive({
  result: undefined as AttemptResult | undefined,
  observer: props.corrects?.observer ?? '',
  observedOn: props.corrects?.observedOn ?? today(),
  observation: '',
  businessImpact: props.corrects?.businessImpact ?? '',
})
const files = ref<File[]>([])
const evidence = ref<CitedEvidence>({ testRunIds: [], artifactIds: [], findingIds: [] })
const fileProblem = computed(() => attachmentProblem(files.value))
const resultItems = Object.entries(attemptResults).map(([value, { label }]) => ({ value, label }))

const { failure, form, saving, submit, dialog } = useSaveForm({
  open,
  errorMessages: verificationErrorMessages,
})

function handleFiles(event: Event) {
  const { files: chosen } = event.target as HTMLInputElement
  files.value = [...(chosen ?? [])]
}

async function handleSubmit() {
  if (fileProblem.value) return
  await submit(async () => {
    try {
      await recordAttempt(props.reviewId, {
        agreementRevision: props.agreementRevision,
        requirementId: props.requirementId,
        criterionId: props.criterion.criterionId,
        correctsAttemptId: props.corrects?.id,
        files: await Promise.all(files.value.map(encodeAttachment)),
        ...input,
        ...evidence.value,
        // Only a failure has one, whatever was typed before the result changed.
        businessImpact: input.result === 'failed' ? input.businessImpact : '',
      })
    } catch (error) {
      // Shows the wording that a Scope Change brought, behind the reason.
      emit('changed')
      throw error
    }
    emit('changed')
    toast.add({ title: 'Recorded the check', color: 'success' })
    open.value = false
  })
}
</script>

<template>
  <UModal
    v-model:open="open"
    v-bind="dialog"
    :title="corrects ? 'Correct a check' : 'Record a check'"
    :description="criterion.text"
  >
    <template #body>
      <UForm
        ref="form"
        :schema="attemptSchema"
        :state="input"
        class="space-y-4"
        @submit="handleSubmit"
      >
        <UAlert v-if="failure" role="alert" color="error" variant="subtle" :title="failure" />
        <UFormField name="result">
          <URadioGroup v-model="input.result" legend="Result" :items="resultItems" />
        </UFormField>
        <UFormField label="Observed by" name="observer">
          <UInput v-model="input.observer" class="w-full" />
        </UFormField>
        <UFormField label="Observed on" name="observedOn">
          <UInput v-model="input.observedOn" type="date" :max="today()" class="w-44" />
        </UFormField>
        <UFormField label="Observation" name="observation">
          <UTextarea
            v-model="input.observation"
            autoresize
            :rows="3"
            :maxrows="10"
            class="w-full"
          />
        </UFormField>
        <UFormField
          v-if="input.result === 'failed'"
          label="Business impact"
          name="businessImpact"
          help="Optional. What the failure costs the business, in plain language."
        >
          <UTextarea
            v-model="input.businessImpact"
            autoresize
            :rows="2"
            :maxrows="6"
            class="w-full"
          />
        </UFormField>
        <VerificationEvidenceFields v-model="evidence" />
        <UFormField
          label="Supporting files"
          name="files"
          help="Up to 5 images, PDFs, DOCX, XLSX or text files, 2 MiB together."
          :error="fileProblem"
        >
          <input type="file" multiple class="block w-full text-sm" @change="handleFiles" />
        </UFormField>
        <UButton type="submit" label="Save check" :loading="saving" />
      </UForm>
    </template>
  </UModal>
</template>
