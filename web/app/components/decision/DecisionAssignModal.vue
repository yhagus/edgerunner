<script setup lang="ts">
/** Gives a person a responsibility for the whole review or one Business Area in scope. */
const props = defineProps<{ review: AcceptanceReview }>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ changed: [] }>()

/** A select cannot offer the empty Business Area ID that means the whole review. */
const WHOLE_REVIEW = 'whole-review'

const toast = useToast()
const { assignResponsibility } = useDecisions()

const input = reactive({
  participant: '',
  responsibility: undefined as Responsibility | undefined,
  area: WHOLE_REVIEW,
})
const responsibilityItems = Object.entries(responsibilities).map(([value, label]) => ({
  value,
  label,
}))
const areaItems = computed(() => {
  const names = new Map(
    props.review.scope.requirements.map((requirement) => [
      requirement.businessAreaId,
      requirement.businessAreaName,
    ]),
  )
  return [
    { value: WHOLE_REVIEW, label: 'Whole review' },
    ...[...names].map(([value, label]) => ({ value, label })),
  ]
})

const { failure, form, saving, submit, dialog } = useSaveForm({
  open,
  errorMessages: decisionErrorMessages,
})

async function handleSubmit() {
  const { participant, responsibility, area } = input
  await submit(async () => {
    await assignResponsibility(props.review.id, {
      participant,
      responsibility,
      businessAreaId: area === WHOLE_REVIEW ? '' : area,
    })
    emit('changed')
    toast.add({ title: 'Assigned the responsibility', color: 'success' })
    open.value = false
  })
}
</script>

<template>
  <UModal
    v-model:open="open"
    v-bind="dialog"
    title="Assign responsibility"
    description="The person needs no account and gets no access."
  >
    <template #body>
      <UForm
        ref="form"
        :schema="assignmentSchema"
        :state="input"
        class="space-y-4"
        @submit="handleSubmit"
      >
        <UAlert v-if="failure" role="alert" color="error" variant="subtle" :title="failure" />
        <UFormField label="Person" name="participant">
          <UInput v-model="input.participant" class="w-full" />
        </UFormField>
        <UFormField name="responsibility">
          <URadioGroup
            v-model="input.responsibility"
            legend="Responsibility"
            :items="responsibilityItems"
          />
        </UFormField>
        <UFormField label="Covers" name="businessAreaId">
          <USelect v-model="input.area" :items="areaItems" class="w-full" />
        </UFormField>
        <UButton type="submit" label="Save responsibility" :loading="saving" />
      </UForm>
    </template>
  </UModal>
</template>
