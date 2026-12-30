<script setup lang="ts">
/** Records how much of a requirement the Delivery Representative reported. */
const props = defineProps<{ reviewId: string; requirement: RequirementVerification }>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ changed: [] }>()

const toast = useToast()
const { recordDelivery } = useVerification()

const input = reactive({
  status: undefined as DeliveryStatus | undefined,
  representative: '',
  reportedOn: today(),
  note: '',
})
const statusItems = Object.entries(deliveryStatuses).map(([value, { label }]) => ({ value, label }))

const { failure, form, saving, submit, dialog } = useSaveForm({
  open,
  errorMessages: verificationErrorMessages,
})

async function handleSubmit() {
  await submit(async () => {
    await recordDelivery(props.reviewId, {
      requirementId: props.requirement.requirementId,
      ...input,
    })
    emit('changed')
    toast.add({ title: 'Recorded the delivery', color: 'success' })
    open.value = false
  })
}
</script>

<template>
  <UModal
    v-model:open="open"
    v-bind="dialog"
    title="Record delivery"
    :description="`How much of ${requirement.reference} is available to check.`"
  >
    <template #body>
      <UForm
        ref="form"
        :schema="deliveryUpdateSchema"
        :state="input"
        class="space-y-4"
        @submit="handleSubmit"
      >
        <UAlert v-if="failure" role="alert" color="error" variant="subtle" :title="failure" />
        <UFormField name="status">
          <URadioGroup v-model="input.status" legend="Delivery Status" :items="statusItems" />
        </UFormField>
        <UFormField label="Delivery Representative" name="representative">
          <UInput v-model="input.representative" class="w-full" />
        </UFormField>
        <UFormField label="Reported on" name="reportedOn">
          <UInput v-model="input.reportedOn" type="date" :max="today()" class="w-44" />
        </UFormField>
        <UFormField label="Note" name="note">
          <UTextarea v-model="input.note" autoresize :rows="2" :maxrows="8" class="w-full" />
        </UFormField>
        <UButton type="submit" label="Save delivery" :loading="saving" />
      </UForm>
    </template>
  </UModal>
</template>
