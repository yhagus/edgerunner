<script setup lang="ts">
/** One report draft: its texts, and a preview as each audience would read it. */
definePageMeta({ permission: 'user_acceptance:read' })

const route = useRoute()
const reportId = String(route.params.reportId)
const toast = useToast()
const { change } = useQueryChanges()
const { can } = useProjectPermissions()
const { projectId, readReport, updateReport } = useAcceptanceReports()

const {
  data: draft,
  error,
  refresh,
} = useAsyncData(`acceptance-report-${projectId}-${reportId}`, () => readReport(reportId))

/** The audience previewed, when it is not the one the draft is for. */
const audience = computed(() => {
  const requested = queryText(route.query.template) ?? ''
  return isReportTemplate(requested) && requested !== draft.value?.template ? requested : undefined
})
/** The language previewed, when it is not the one of the draft. */
const otherLanguage = computed(() => {
  const requested = queryText(route.query.language) ?? ''
  return isReportLanguage(requested) && requested !== draft.value?.language ? requested : undefined
})
const isOtherView = computed(() => Boolean(audience.value || otherLanguage.value))
const {
  data: otherView,
  error: otherViewError,
  refresh: reloadOtherView,
} = useAsyncData(
  `acceptance-report-view-${projectId}-${reportId}`,
  async () =>
    isOtherView.value
      ? readReport(reportId, { template: audience.value, language: otherLanguage.value })
      : undefined,
  { watch: [audience, otherLanguage, () => draft.value?.version] },
)
const preview = computed(() => {
  if (!isOtherView.value) return draft.value
  const view = otherView.value
  const isRequested =
    view?.template === (audience.value ?? draft.value?.template) &&
    view?.language === (otherLanguage.value ?? draft.value?.language)
  return isRequested ? view : undefined
})
const languageItems = Object.entries(reportLanguages).map(([value, { label }]) => ({
  value,
  label,
}))

const canEdit = computed(() => can('user_acceptance:update'))
const chosenTab = ref(canEdit.value ? 'edit' : 'preview')
const tabs = computed(() => [
  ...(canEdit.value
    ? [
        { value: 'edit', slot: 'edit' as const, label: 'Edit' },
        { value: 'translations', slot: 'translations' as const, label: 'Translations' },
      ]
    : []),
  { value: 'preview', slot: 'preview' as const, label: 'Preview' },
  ...(canEdit.value ? [{ value: 'issue', slot: 'issue' as const, label: 'Review and issue' }] : []),
])
/** The preview, once the chosen tab is gone with the permission to edit. */
const tab = computed({
  get: () =>
    tabs.value.some(({ value }) => value === chosenTab.value) ? chosenTab.value : 'preview',
  set: (value) => (chosenTab.value = value),
})
const hasTextChanges = ref(false)
const hasTranslationChanges = ref(false)
const hasChanges = computed(() => hasTextChanges.value || hasTranslationChanges.value)

const { failure, saving, submit } = useSaveForm({ errorMessages: reportErrorMessages })

async function handleUse(view: { template?: string; language?: ReportLanguage }, done: string) {
  await submit(async () => {
    if (!draft.value) return
    draft.value = await updateReport(reportId, { version: draft.value.version, ...view })
    await change({ template: undefined, language: undefined })
    toast.add({ title: done, color: 'success' })
  })
}
</script>

<template>
  <div class="max-w-3xl space-y-6">
    <UButton
      :to="reportsLink(projectId)"
      label="All reports"
      icon="i-lucide-arrow-left"
      color="neutral"
      variant="link"
      class="-ml-2.5"
    />

    <RequestError
      v-if="error"
      title="The report could not load"
      :error="error"
      @retry="refresh()"
    />
    <div v-else-if="!draft" role="status" aria-label="Loading the report">
      <USkeleton class="h-64 w-full" />
    </div>
    <template v-else>
      <header class="space-y-1">
        <h2 class="text-lg font-semibold wrap-anywhere text-highlighted">
          {{ reportTypeLabel(draft.type) }} draft
        </h2>
        <p class="text-sm text-muted">
          Private to the Project, for the {{ reportTemplateLabel(draft.template) }} audience.
          Nothing is published.
        </p>
        <ULink :to="editionsLink(projectId, draft.reviewId)" class="text-sm underline">
          Issued revisions of this review
        </ULink>
        <p v-if="draft.scheduledFor" class="text-sm text-muted">
          Prepared on schedule, due
          <NuxtTime :datetime="draft.scheduledFor" date-style="medium" time-style="short" />.
        </p>
      </header>

      <UTabs
        v-model="tab"
        :items="tabs"
        :unmount-on-hide="false"
        variant="link"
        color="neutral"
        :ui="{ content: 'pt-4' }"
      >
        <template #edit>
          <AcceptanceReportEditor
            v-model:has-changes="hasTextChanges"
            :report="draft"
            @saved="(saved) => (draft = saved)"
          />
        </template>
        <template #translations>
          <AcceptanceReportTranslations
            v-model:has-changes="hasTranslationChanges"
            :report="draft"
            @saved="(saved) => (draft = saved)"
          />
        </template>
        <template #preview>
          <div class="space-y-6">
            <URadioGroup
              :model-value="audience ?? draft.template"
              legend="Audience"
              orientation="horizontal"
              :items="reportTemplateItems"
              @update:model-value="(template) => change({ template: String(template) })"
            />
            <URadioGroup
              :model-value="otherLanguage ?? draft.language"
              legend="Report language"
              orientation="horizontal"
              :items="languageItems"
              @update:model-value="(language) => change({ language: String(language) })"
            />
            <UAlert v-if="failure" role="alert" color="error" variant="subtle" :title="failure" />
            <UButton
              v-if="audience && canEdit"
              :label="`Use ${reportTemplateLabel(audience)} for this draft`"
              color="neutral"
              variant="outline"
              :loading="saving"
              @click="handleUse({ template: audience }, 'Changed the audience of the draft')"
            />
            <UButton
              v-if="otherLanguage && canEdit"
              :label="`Use ${reportLanguageLabel(otherLanguage)} for this draft`"
              color="neutral"
              variant="outline"
              :loading="saving"
              @click="handleUse({ language: otherLanguage }, 'Changed the language of the draft')"
            />
            <p v-if="hasChanges" role="status" class="text-sm text-warning">
              The preview shows the saved draft. Save to see your changes.
            </p>
            <RequestError
              v-if="otherViewError"
              title="This audience could not load"
              :error="otherViewError"
              @retry="reloadOtherView()"
            />
            <p v-else-if="!preview" role="status">Loading the preview…</p>
            <template v-else>
              <AcceptanceReportPublication
                :publication="preview.publication"
                :language="preview.language"
              />
              <div class="rounded-md border border-default p-4 sm:p-6">
                <AcceptanceReportDocument :report="preview" />
              </div>
            </template>
          </div>
        </template>
        <template #issue>
          <!-- Mounted only while shown: an approval is given to what is on screen. -->
          <AcceptanceReportIssue
            v-if="tab === 'issue'"
            :report="draft"
            :has-unsaved-changes="hasChanges"
            @saved="(saved) => (draft = saved)"
          />
        </template>
      </UTabs>
      <UnsavedChangesGuard :has-changes="hasChanges" />
    </template>
  </div>
</template>
