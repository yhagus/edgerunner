<script setup lang="ts">
/** Records what the business representative decided about a Scope Change. */
const props = defineProps<{ reviewId: string; change: ScopeChange }>()
const open = defineModel<boolean>('open', { required: true })
/** The change is no longer what the page shows, decided here or elsewhere. */
const emit = defineEmits<{ changed: [] }>()

const toast = useToast()
const { decideScopeChange } = useScopeChanges()

const input = reactive({
  outcome: undefined as ScopeDecisionOutcome | undefined,
  evidence: '',
  decidedOn: today(),
})
const outcomeItems = computed(() => [
  { value: 'approved', label: 'Approved', disabled: props.change.outdated },
  { value: 'rejected', label: 'Rejected' },
])

const { failure, form, saving, submit, dialog } = useSaveForm({
  open,
  errorMessages: scopeChangeErrorMessages,
})

async function handleSubmit() {
  await submit(async () => {
    try {
      await decideScopeChange(props.reviewId, props.change.id, { ...input })
    } catch (error) {
      // Shows what somebody else decided, behind the reason.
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
    title="Record the decision"
    :description="`What ${change.representative} decided. Only approval changes the Agreed Scope.`"
  >
    <template #body>
      <UForm
        ref="form"
        :schema="decisionSchema"
        :state="input"
        class="space-y-4"
        @submit="handleSubmit"
      >
        <UAlert v-if="failure" role="alert" color="error" variant="subtle" :title="failure" />
        <UFormField
          name="outcome"
          :help="
            change.outdated
              ? 'The Agreed Scope changed since this was proposed, so it can only be rejected.'
              : undefined
          "
        >
          <URadioGroup v-model="input.outcome" legend="Decision" :items="outcomeItems" />
        </UFormField>
        <UFormField label="Evidence" name="evidence" help="An email, minutes or a ticket.">
          <UTextarea v-model="input.evidence" autoresize :rows="3" :maxrows="10" class="w-full" />
        </UFormField>
        <UFormField label="Decision date" name="decidedOn">
          <UInput v-model="input.decidedOn" type="date" :max="today()" class="w-44" />
        </UFormField>
        <UButton type="submit" label="Record decision" :loading="saving" />
      </UForm>
    </template>
  </UModal>
</template>
