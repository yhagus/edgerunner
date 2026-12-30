<script setup lang="ts">
import * as v from 'valibot'
import { apiErrorOf, formErrors } from '~/api/api-error'

/** Writes or edits a Business Requirement, then opens it. */
const props = defineProps<{
  initial: RequirementInput
  areas: BusinessArea[]
  submitLabel: string
  /** Only a new requirement can be given its reference. */
  isNew?: boolean
  /** Returns the ID of the saved requirement. */
  save: (input: RequirementInput) => Promise<string>
}>()

/** The API's limits, see api/project/v1/business_requirement.proto. */
const referenceLength = 64
const titleLength = 200
const descriptionLength = 10_000
const criterionLength = 2_000

const referenceTaken = 'This Project already has that reference. Choose another one.'

const { projectId } = useBusinessRequirements()

const schema = v.object({
  businessAreaId: v.pipe(v.string(), v.nonEmpty('Choose a Business Area')),
  reference: v.pipe(
    v.string(),
    v.trim(),
    v.maxLength(referenceLength, `Use at most ${referenceLength} characters`),
  ),
  title: v.pipe(
    v.string(),
    v.trim(),
    v.nonEmpty('Enter a title'),
    v.maxLength(titleLength, `Use at most ${titleLength} characters`),
  ),
  description: v.pipe(
    v.string(),
    v.maxLength(descriptionLength, `Use at most ${descriptionLength} characters`),
  ),
  priority: v.pipe(v.string(), v.nonEmpty('Choose a priority')),
  criteria: v.array(
    v.object({
      text: v.pipe(
        v.string(),
        v.trim(),
        v.nonEmpty('Describe this criterion, or remove it'),
        v.maxLength(criterionLength, `Use at most ${criterionLength} characters`),
      ),
    }),
  ),
})

const areaItems = computed(() => props.areas.map(({ id, name }) => ({ value: id, label: name })))
const priorityItems = Object.entries(businessPriorities).map(([value, { label, icon }]) => ({
  value,
  label,
  icon,
}))

const input = reactive<RequirementInput>({
  ...props.initial,
  criteria: [...props.initial.criteria],
})
const initialText = JSON.stringify(props.initial)
const saved = ref(false)
const hasChanges = computed(() => !saved.value && JSON.stringify(input) !== initialText)

const { failure, form, saving, submit } = useSaveForm({
  errorMessages: { REQUIREMENT_REFERENCE_TAKEN: referenceTaken },
  fieldErrors: (error) =>
    apiErrorOf(error)?.code === 'REQUIREMENT_REFERENCE_TAKEN'
      ? [{ name: 'reference', message: referenceTaken }]
      : formErrors(error),
})

// Errors name criteria by their place, which another criterion takes over.
watch(
  () => input.criteria.length,
  () => form.value?.clear(/^criteria\b/),
)

async function handleSubmit() {
  await submit(async () => {
    const requirementId = await props.save(input)
    saved.value = true
    // Lets UnsavedChangesGuard see that nothing is left to lose.
    await nextTick()
    await navigateTo(requirementLink(projectId, requirementId))
  })
}
</script>

<template>
  <!-- Without validation on blur: its message would move the button away from under a click. -->
  <UForm
    ref="form"
    :schema="schema"
    :state="input"
    :validate-on="['change', 'input']"
    class="space-y-6"
    @submit="handleSubmit"
  >
    <UAlert v-if="failure" role="alert" color="error" variant="subtle" :title="failure" />

    <div class="flex flex-wrap gap-4">
      <UFormField label="Business Area" name="businessAreaId">
        <USelect
          v-model="input.businessAreaId"
          :items="areaItems"
          placeholder="Choose one"
          class="w-56"
        />
      </UFormField>
      <UFormField label="Business Priority" name="priority">
        <USelect
          v-model="input.priority"
          :items="priorityItems"
          placeholder="Choose one"
          class="w-40"
        />
      </UFormField>
    </div>
    <UFormField
      v-if="isNew"
      label="Requirement Reference"
      name="reference"
      hint="Optional"
      help="Your client's own reference. Leave it empty to have one generated. It cannot be changed later."
    >
      <UInput v-model="input.reference" autocomplete="off" placeholder="FIN-7" class="w-56" />
    </UFormField>
    <p v-else class="text-sm text-muted">
      Requirement Reference
      <span class="font-mono text-highlighted">{{ input.reference }}</span>
    </p>
    <UFormField label="Title" name="title">
      <UInput
        v-model="input.title"
        autocomplete="off"
        placeholder="Finance can issue an invoice"
        class="w-full"
      />
    </UFormField>
    <UFormField
      label="Description"
      name="description"
      hint="Optional"
      help="What the business needs, in its own words. Plain text."
    >
      <UTextarea v-model="input.description" autoresize :rows="4" :maxrows="16" class="w-full" />
    </UFormField>

    <BusinessRequirementCriteriaFields v-model="input.criteria" />

    <UButton type="submit" :label="submitLabel" :loading="saving" />
    <UnsavedChangesGuard :has-changes="hasChanges" />
  </UForm>
</template>
