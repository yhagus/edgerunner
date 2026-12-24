<script setup lang="ts">
import * as v from 'valibot'
import { describeError, formErrors } from '~/api/api-error'

/** Writes or edits a QA Finding, then opens it. */
const props = defineProps<{
  initial: QaFindingInput
  submitLabel: string
  /** Returns the ID of the saved finding. */
  save: (input: QaFindingInput) => Promise<string>
}>()

/** The API's limits, see api/project/v1/qa_finding.proto. */
const titleLength = 200
const descriptionLength = 10_000
const stepLength = 2_000

const { can } = usePermissions()
const { projectId } = useQaFindings()

const schema = v.object({
  title: v.pipe(
    v.string(),
    v.trim(),
    v.nonEmpty('Enter a title'),
    v.maxLength(titleLength, `Use at most ${titleLength} characters`),
  ),
  severity: v.pipe(v.string(), v.nonEmpty('Choose a severity')),
  description: v.pipe(
    v.string(),
    v.maxLength(descriptionLength, `Use at most ${descriptionLength} characters`),
  ),
  steps: v.array(
    v.pipe(
      v.string(),
      v.trim(),
      v.nonEmpty('Describe this step, or remove it'),
      v.maxLength(stepLength, `Use at most ${stepLength} characters`),
    ),
  ),
})

const severityItems = Object.entries(qaFindingSeverities).map(([value, { label, icon }]) => ({
  value,
  label,
  icon,
}))
const statusItems = Object.entries(qaFindingStatuses).map(([value, { label, icon }]) => ({
  value,
  label,
  icon,
}))

const input = reactive<QaFindingInput>({ ...props.initial, steps: [...props.initial.steps] })
const initialText = JSON.stringify(props.initial)
const saved = ref(false)
const hasChanges = computed(() => !saved.value && JSON.stringify(input) !== initialText)

const saving = ref(false)
const failure = ref<string>()
const form = useTemplateRef('form')

// Errors name items by their place, which another item takes over.
watch(
  () => input.steps.length,
  () => form.value?.clear(/^steps\b/),
)
watch(
  () => input.codeReferences.length,
  () => form.value?.clear(/^codeReferences\b/),
)
watch(
  () => input.artifacts.length,
  () => form.value?.clear(/^artifactIds\b/),
)

async function handleSubmit() {
  if (saving.value) return
  failure.value = undefined
  saving.value = true
  let findingId: string
  try {
    findingId = await props.save(input)
  } catch (error) {
    form.value?.setErrors(formErrors(error))
    failure.value = describeError(error)
    return
  } finally {
    saving.value = false
  }
  saved.value = true
  // Lets UnsavedChangesGuard see that nothing is left to lose.
  await nextTick()
  await navigateTo(qaFindingLink(projectId, findingId))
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

    <UFormField label="Title" name="title">
      <UInput
        v-model="input.title"
        autocomplete="off"
        placeholder="The total ignores the discount"
        class="w-full"
      />
    </UFormField>
    <div class="flex flex-wrap gap-4">
      <UFormField label="Severity" name="severity">
        <USelect
          v-model="input.severity"
          :items="severityItems"
          placeholder="Choose one"
          class="w-40"
        />
      </UFormField>
      <UFormField label="Status" name="status">
        <USelect v-model="input.status" :items="statusItems" class="w-40" />
      </UFormField>
    </div>
    <UFormField
      label="Description"
      name="description"
      hint="Optional"
      help="What is wrong, and what you expected instead. Plain text."
    >
      <UTextarea v-model="input.description" autoresize :rows="4" :maxrows="16" class="w-full" />
    </UFormField>

    <QaFindingSteps v-model="input.steps" />
    <QaFindingCodeFields v-model="input.codeReferences" />
    <QaFindingEvidenceFields
      v-model:test-run="input.testRun"
      v-model:environment="input.environment"
      v-model:artifacts="input.artifacts"
    />
    <QaFindingEnvironmentField
      v-if="can('target_environments:read')"
      v-model="input.environment"
      :is-from-test-run="Boolean(input.testRun)"
    />

    <UButton type="submit" :label="submitLabel" :loading="saving" />
    <UnsavedChangesGuard :has-changes="hasChanges" />
  </UForm>
</template>
