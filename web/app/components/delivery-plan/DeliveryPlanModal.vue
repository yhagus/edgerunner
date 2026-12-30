<script setup lang="ts">
/** Records the next version of the plan; the ones before are kept. */
const props = defineProps<{ reviewId: string; current: DeliveryPlan | null }>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ changed: [] }>()

const toast = useToast()
const { recordDeliveryPlan } = useProgress()

// Kept from when the dialog opened, so that a newer version is not overwritten unseen.
const version = props.current?.version ?? 0
const input = reactive({
  targetDate: props.current?.targetDate ?? '',
  checkpoints: props.current?.checkpoints.map((checkpoint) => ({ ...checkpoint })) ?? [],
})

const { failure, form, saving, submit, dialog } = useSaveForm({
  open,
  errorMessages: deliveryPlanErrorMessages,
})

function handleAdd() {
  input.checkpoints.push({ date: '', delivered: 0, verified: 0, met: 0 })
}

function handleRemove(index: number) {
  input.checkpoints.splice(index, 1)
}

async function handleSubmit() {
  await submit(async () => {
    try {
      await recordDeliveryPlan(props.reviewId, {
        version,
        targetDate: input.targetDate,
        checkpoints: input.checkpoints,
      })
    } catch (error) {
      emit('changed')
      throw error
    }
    emit('changed')
    toast.add({ title: 'Recorded the delivery plan', color: 'success' })
    open.value = false
  })
}
</script>

<template>
  <UModal
    v-model:open="open"
    v-bind="dialog"
    title="Delivery plan"
    description="What was agreed to be reached by when. It is not a forecast, and earlier versions are kept."
  >
    <template #body>
      <UForm
        ref="form"
        :schema="deliveryPlanSchema"
        :state="input"
        class="space-y-4"
        @submit="handleSubmit"
      >
        <UAlert v-if="failure" role="alert" color="error" variant="subtle" :title="failure" />
        <UFormField label="Target date" name="targetDate" help="Optional.">
          <UInput v-model="input.targetDate" type="date" class="w-44" />
        </UFormField>
        <fieldset
          v-for="(checkpoint, index) in input.checkpoints"
          :key="index"
          class="space-y-3 rounded-md border border-default p-3"
        >
          <legend class="px-1 text-sm font-medium">Planned Checkpoint {{ index + 1 }}</legend>
          <UFormField label="Date" :name="`checkpoints.${index}.date`">
            <UInput v-model="checkpoint.date" type="date" class="w-44" />
          </UFormField>
          <div class="grid grid-cols-3 gap-3">
            <UFormField
              v-for="{ key, label } in progressMeasures"
              :key="key"
              :label="`${label} %`"
              :name="`checkpoints.${index}.${key}`"
            >
              <UInput v-model.number="checkpoint[key]" type="number" min="0" max="100" />
            </UFormField>
          </div>
          <UButton
            :label="`Remove checkpoint ${index + 1}`"
            color="neutral"
            variant="link"
            class="-ml-2.5"
            @click="handleRemove(index)"
          />
        </fieldset>
        <div class="flex flex-wrap gap-2">
          <UButton
            label="Add checkpoint"
            icon="i-lucide-plus"
            color="neutral"
            variant="outline"
            @click="handleAdd"
          />
          <UButton type="submit" label="Save plan" :loading="saving" />
        </div>
      </UForm>
    </template>
  </UModal>
</template>
