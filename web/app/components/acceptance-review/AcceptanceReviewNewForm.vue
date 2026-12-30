<script setup lang="ts">
import * as v from 'valibot'

/** Creates a draft review, empty or with the scope of an earlier one. */
const props = defineProps<{ previous: AcceptanceReviewSummary[] }>()

/** USelect takes no empty value. */
const noSource = 'none'

const toast = useToast()
const { projectId, createReview } = useAcceptanceReviews()

const sourceItems = computed(() => [
  { value: noSource, label: 'An empty draft' },
  ...props.previous.map(({ id, name }) => ({ value: id, label: name })),
])
const source = ref(noSource)
const delivery = ref<DeliveryInput>({
  name: '',
  releaseVersion: '',
  phase: '',
  deliverySequence: '',
  deliveryOrder: 1,
})
const saved = ref(false)
const hasChanges = computed(() => !saved.value && delivery.value.name !== '')

const { failure, form, saving, submit } = useSaveForm({ errorMessages: reviewErrorMessages })

async function handleSubmit() {
  await submit(async () => {
    const { id } = await createReview({
      ...deliveryBody(delivery.value),
      ...(source.value !== noSource && { sourceReviewId: source.value }),
    })
    toast.add({ title: 'Created the Acceptance Review', color: 'success' })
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
    <UFormField
      label="Start from"
      name="sourceReviewId"
      help="Copies the scope and exclusions of a review, never its results."
    >
      <USelect v-model="source" :items="sourceItems" class="w-72" />
    </UFormField>
    <UButton type="submit" label="Create review" :loading="saving" />
    <UnsavedChangesGuard :has-changes="hasChanges" />
  </UForm>
</template>
