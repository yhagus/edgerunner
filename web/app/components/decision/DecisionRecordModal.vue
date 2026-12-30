<script setup lang="ts">
import type { FormSubmitEvent } from '@nuxt/ui'

/** Documents what a person decided outside Edgerunner on the revision QA saw. */
const props = defineProps<{
  reviewId: string
  agreementRevision: number
  assignment: ResponsibilityAssignment
  /** Decisions of completed reviews that this one may supersede. */
  supersedable: { value: string; label: string }[]
}>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ changed: [] }>()

const toast = useToast()
const { recordDecision } = useDecisions()

const blankCondition = () => ({
  key: crypto.randomUUID(),
  commitment: '',
  owner: '',
  dueOn: '',
})
const input = reactive({
  outcome: undefined as keyof typeof decisionOutcomes | undefined,
  decidedOn: today(),
  evidence: '',
  conditions: [blankCondition()],
  supersedesDecisionId: noSupersession,
  reason: '',
})
const supersedesItems = [
  { value: noSupersession, label: 'No earlier decision' },
  ...props.supersedable,
]
const outcomeItems = Object.entries(decisionOutcomes).map(([value, { label }]) => ({
  value,
  label,
}))

const { failure, form, saving, submit, dialog } = useSaveForm({
  open,
  errorMessages: decisionErrorMessages,
})

async function handleSubmit({ data }: FormSubmitEvent<AcceptanceDecisionOutput>) {
  await submit(async () => {
    try {
      await recordDecision(props.reviewId, {
        ...data,
        ...supersessionBody(data),
        // The API gives each condition its ID.
        conditions:
          data.outcome === 'accepted_with_conditions'
            ? data.conditions.map((condition) => ({ id: '', ...condition }))
            : [],
        assignmentId: props.assignment.id,
        agreementRevision: props.agreementRevision,
      })
    } catch (error) {
      emit('changed')
      throw error
    }
    emit('changed')
    toast.add({ title: 'Recorded the decision', color: 'success' })
    open.value = false
  })
}
</script>

<template>
  <UModal
    v-model:open="open"
    v-bind="dialog"
    :title="`Record decision of ${assignment.participant}`"
    :description="`${responsibilityLabel(assignment.responsibility)}, ${areaLabel(assignment)}. A later decision supersedes this one; neither can be edited.`"
  >
    <template #body>
      <UForm
        ref="form"
        :schema="acceptanceDecisionSchema"
        :state="input"
        class="space-y-4"
        @submit="handleSubmit"
      >
        <UAlert v-if="failure" role="alert" color="error" variant="subtle" :title="failure" />
        <UFormField name="outcome">
          <URadioGroup v-model="input.outcome" legend="Decision" :items="outcomeItems" />
        </UFormField>
        <UFormField label="Decided on" name="decidedOn">
          <UInput v-model="input.decidedOn" type="date" :max="today()" class="w-44" />
        </UFormField>
        <UFormField label="Evidence" name="evidence" help="Such as an email or meeting minutes.">
          <UTextarea v-model="input.evidence" autoresize :rows="2" :maxrows="8" class="w-full" />
        </UFormField>
        <UFormField
          v-if="supersedable.length > 0"
          label="Supersedes"
          name="supersedesDecisionId"
          help="An earlier acceptance stays as it was recorded."
        >
          <USelect v-model="input.supersedesDecisionId" :items="supersedesItems" class="w-full" />
        </UFormField>
        <UFormField
          v-if="input.supersedesDecisionId !== noSupersession"
          label="Reason"
          name="reason"
        >
          <UTextarea v-model="input.reason" autoresize :rows="2" :maxrows="8" class="w-full" />
        </UFormField>
        <template v-if="input.outcome === 'accepted_with_conditions'">
          <fieldset
            v-for="(condition, index) in input.conditions"
            :key="condition.key"
            class="space-y-3 rounded-md border border-default p-3"
          >
            <legend class="px-1 text-sm font-medium">Condition {{ index + 1 }}</legend>
            <UFormField label="Commitment" :name="`conditions.${index}.commitment`">
              <UTextarea v-model="condition.commitment" autoresize :rows="2" class="w-full" />
            </UFormField>
            <UFormField label="Owner" :name="`conditions.${index}.owner`">
              <UInput v-model="condition.owner" class="w-full" />
            </UFormField>
            <UFormField label="Due date" :name="`conditions.${index}.dueOn`">
              <UInput v-model="condition.dueOn" type="date" :min="input.decidedOn" class="w-44" />
            </UFormField>
            <UButton
              v-if="input.conditions.length > 1"
              label="Remove condition"
              color="neutral"
              variant="link"
              class="px-0"
              @click="input.conditions.splice(index, 1)"
            />
          </fieldset>
          <UFormField name="conditions">
            <UButton
              label="Add condition"
              icon="i-lucide-plus"
              color="neutral"
              variant="outline"
              size="sm"
              :disabled="input.conditions.length >= decisionLimits.conditions"
              @click="input.conditions.push(blankCondition())"
            />
          </UFormField>
        </template>
        <UButton type="submit" label="Save decision" :loading="saving" />
      </UForm>
    </template>
  </UModal>
</template>
