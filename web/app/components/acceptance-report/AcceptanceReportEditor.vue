<script setup lang="ts">
/** QA's texts and evidence of a draft. Its figures cannot be edited. */
const props = defineProps<{ report: AcceptanceReport }>()
const emit = defineEmits<{ saved: [AcceptanceReport] }>()
const hasChanges = defineModel<boolean>('hasChanges', { required: true })

const toast = useToast()
const { updateReport } = useAcceptanceReports()

const input = reactive({
  title: props.report.title,
  commentary: { ...props.report.commentary },
  evidenceIds: [...props.report.evidenceIds],
})
const savedText = ref(JSON.stringify(input))
watch(
  () => JSON.stringify(input) !== savedText.value,
  (isChanged) => (hasChanges.value = isChanged),
  { immediate: true },
)

const { failure, form, saving, submit } = useSaveForm({ errorMessages: reportErrorMessages })

async function handleSubmit() {
  await submit(async () => {
    const saved = await updateReport(props.report.id, {
      version: props.report.version,
      title: input.title,
      commentary: input.commentary,
      evidence: { ids: input.evidenceIds },
    })
    input.title = saved.title
    input.commentary = { ...saved.commentary }
    input.evidenceIds = [...saved.evidenceIds]
    savedText.value = JSON.stringify(input)
    emit('saved', saved)
    toast.add({ title: 'Saved the draft', color: 'success' })
  })
}

function handleEvidence(id: string, isSelected: boolean) {
  input.evidenceIds = isSelected
    ? [...input.evidenceIds, id]
    : input.evidenceIds.filter((selected) => selected !== id)
}
</script>

<template>
  <UForm ref="form" :state="input" class="space-y-6" @submit="handleSubmit">
    <UAlert v-if="failure" role="alert" color="error" variant="subtle" :title="failure" />

    <UFormField label="Title" name="title">
      <UInput
        v-model="input.title"
        required
        :maxlength="reportLimits.title"
        autocomplete="off"
        class="w-full"
      />
    </UFormField>

    <div v-for="{ key, label } in commentaryFields" :key="key" class="space-y-2">
      <UFormField :label="label" :name="`commentary.${key}`">
        <UTextarea
          v-model="input.commentary[key]"
          :maxlength="reportLimits.commentary"
          autoresize
          :rows="3"
          :maxrows="14"
          class="w-full"
        />
      </UFormField>
      <div v-if="report.suggestions[key]" class="space-y-2 rounded-md bg-elevated/50 p-3 text-sm">
        <p class="text-muted">Suggested by the agent, not part of the report</p>
        <p class="wrap-anywhere whitespace-pre-wrap">{{ report.suggestions[key] }}</p>
        <UButton
          :label="`Use suggestion for ${label}`"
          color="neutral"
          variant="outline"
          size="xs"
          @click="
            input.commentary[key] = withSuggestion(input.commentary[key], report.suggestions[key])
          "
        />
      </div>
    </div>

    <fieldset class="space-y-2">
      <legend class="font-semibold text-highlighted">Evidence shown in the report</legend>
      <p v-if="report.template === 'executive_summary'" class="text-sm text-muted">
        The Executive Summary leaves evidence out. Other audiences show what you select.
      </p>
      <p v-if="report.evidenceCandidates.length === 0" class="text-sm text-muted">
        No confirmed result can be shown.
      </p>
      <UCheckbox
        v-for="evidence in report.evidenceCandidates"
        :key="evidence.id"
        :model-value="input.evidenceIds.includes(evidence.id)"
        :label="`${evidence.reference} ${evidence.title}: ${evidence.criterionText}`"
        :description="`${attemptResultLabel(evidence.result)} on ${evidence.observedOn}. ${evidence.observation}`"
        :ui="{ label: 'wrap-anywhere', description: 'wrap-anywhere' }"
        @update:model-value="(isSelected) => handleEvidence(evidence.id, isSelected === true)"
      />
    </fieldset>

    <UButton type="submit" label="Save draft" :loading="saving" />
  </UForm>
</template>
