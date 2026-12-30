<script setup lang="ts">
/**
 * Each business text of a draft beside its translation, to correct it and to
 * approve what the agent translated.
 */
const props = defineProps<{ report: AcceptanceReport }>()
const emit = defineEmits<{ saved: [AcceptanceReport] }>()
const hasChanges = defineModel<boolean>('hasChanges', { required: true })

const toast = useToast()
const { updateReport } = useAcceptanceReports()
const { failure, form, saving, submit } = useSaveForm({ errorMessages: reportErrorMessages })

// Only what the user typed or read is kept, so that what others save shows.
const input = reactive<TranslationInput>({ edits: {}, readTexts: {} })
const patch = computed(() => translationPatch(props.report.translations, input))
watch(patch, (next) => (hasChanges.value = next !== undefined), { immediate: true })

const languageName = computed(() => reportLanguageLabel(props.report.language))
const request = computed(() => translateReportRequest(props.report.id, props.report.language))

function handleReviewed(entry: ReportTranslation, isReviewed: boolean) {
  if (isReviewed) input.readTexts[entry.id] = translationValue(entry, input)
  else delete input.readTexts[entry.id]
}

function statusOf(entry: ReportTranslation) {
  const value = translationValue(entry, input)
  if (needsReview(entry, value)) {
    return { label: 'Machine translation, needs review', color: 'warning' as const }
  }
  if (entry.text === '') return { label: 'Not translated', color: 'neutral' as const }
  if (entry.reviewedBy) {
    return { label: `Reviewed by ${entry.reviewedBy.name}`, color: 'success' as const }
  }
  return { label: 'Written by a user', color: 'neutral' as const }
}

async function handleSubmit() {
  const changes = patch.value
  if (!changes) return
  await submit(async () => {
    const saved = await updateReport(props.report.id, {
      version: props.report.version,
      translations: { language: props.report.language, ...changes },
    })
    input.edits = {}
    input.readTexts = {}
    emit('saved', saved)
    toast.add({ title: 'Saved the translations', color: 'success' })
  })
}
</script>

<template>
  <UForm ref="form" :state="input" class="space-y-6" @submit="handleSubmit">
    <p class="text-sm text-muted">
      The texts of this draft in {{ languageName }}. References, names, figures and decisions are
      the same in every language.
    </p>
    <AcceptanceReportPublication :publication="report.publication" :language="report.language" />
    <p v-if="report.publication.untranslated > 0" class="text-sm text-muted">
      Write the translations here, or ask the agent in a Chat Thread focused on this review:
      <span class="wrap-anywhere text-default">{{ request }}</span>
    </p>

    <ul aria-label="Translations" class="space-y-4">
      <li
        v-for="entry in report.translations"
        :key="entry.id"
        class="space-y-2 rounded-md border border-default p-3 text-sm"
      >
        <UBadge v-bind="statusOf(entry)" variant="subtle" />
        <p class="text-muted">Original</p>
        <p class="wrap-anywhere whitespace-pre-wrap">{{ entry.source }}</p>
        <UFormField :label="`Translation in ${languageName}`">
          <UTextarea
            :model-value="translationValue(entry, input)"
            :lang="report.language"
            :maxlength="translationLimit"
            autoresize
            :rows="1"
            :maxrows="14"
            class="w-full"
            @update:model-value="(text) => (input.edits[entry.id] = String(text))"
          />
        </UFormField>
        <UCheckbox
          v-if="needsReview(entry, translationValue(entry, input))"
          :model-value="isMarkedReviewed(entry, input)"
          label="I have checked this translation against the original"
          @update:model-value="(isReviewed) => handleReviewed(entry, isReviewed === true)"
        />
      </li>
    </ul>

    <UAlert v-if="failure" role="alert" color="error" variant="subtle" :title="failure" />
    <UButton type="submit" label="Save translations" :loading="saving" :disabled="!patch" />
  </UForm>
</template>
