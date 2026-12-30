<script setup lang="ts">
import * as v from 'valibot'

/** Creates a draft linked to a completed review, with all or part of its scope. */
const props = defineProps<{ predecessor: AcceptanceReview }>()

const toast = useToast()
const { projectId, createFollowUp } = useAcceptanceCompletion()

const { releaseVersion, phase, deliverySequence, deliveryOrder, scope } = props.predecessor
const delivery = ref<DeliveryInput>({
  name: '',
  releaseVersion,
  phase,
  deliverySequence,
  // It reports on the same sequence later than its predecessor.
  deliveryOrder: Math.min(deliveryOrder + 1, reviewLimits.deliveryOrder),
})
const requirementItems = scope.requirements.map(({ requirementId, reference, title }) => ({
  value: requirementId,
  label: `${reference} ${title}`,
}))
const chosen = ref(requirementItems.map(({ value }) => value))

const saved = ref(false)
const hasChanges = computed(() => !saved.value && delivery.value.name !== '')
const { failure, form, saving, submit } = useSaveForm({ errorMessages: reviewErrorMessages })

async function handleSubmit() {
  await submit(async () => {
    const isEverything = chosen.value.length === requirementItems.length
    const { id } = await createFollowUp(props.predecessor.id, {
      ...deliveryBody(delivery.value),
      // Naming none takes the whole scope, with its exclusions.
      requirementIds: isEverything ? [] : chosen.value,
    })
    toast.add({ title: 'Created the Follow-up Review', color: 'success' })
    saved.value = true
    // Lets UnsavedChangesGuard see that nothing is left to lose.
    await nextTick()
    await navigateTo(reviewLink(projectId, id))
  })
}
</script>

<template>
  <UForm
    ref="form"
    :schema="v.object(deliveryEntries)"
    :state="delivery"
    :validate-on="['change', 'input']"
    class="space-y-6"
    @submit="handleSubmit"
  >
    <UAlert v-if="failure" role="alert" color="error" variant="subtle" :title="failure" />
    <AcceptanceReviewDeliveryFields v-model="delivery" />
    <UCheckboxGroup v-model="chosen" legend="Requirements to assess" :items="requirementItems" />
    <UButton
      type="submit"
      label="Create Follow-up Review"
      :loading="saving"
      :disabled="chosen.length === 0"
    />
    <UnsavedChangesGuard :has-changes="hasChanges" />
  </UForm>
</template>
