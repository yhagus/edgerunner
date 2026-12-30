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
const {
  data: otherView,
  error: otherViewError,
  refresh: reloadOtherView,
} = useAsyncData(
  `acceptance-report-audience-${projectId}-${reportId}`,
  async () => (audience.value ? readReport(reportId, audience.value) : undefined),
  { watch: [audience, () => draft.value?.version] },
)
const preview = computed(() => {
  if (!audience.value) return draft.value
  return otherView.value?.template === audience.value ? otherView.value : undefined
})
const audienceItems = Object.entries(reportTemplates).map(([value, { label }]) => ({
  value,
  label,
}))

const canEdit = computed(() => can('user_acceptance:update'))
const tab = ref(canEdit.value ? 'edit' : 'preview')
const tabs = computed(() => [
  ...(canEdit.value ? [{ value: 'edit', slot: 'edit' as const, label: 'Edit' }] : []),
  { value: 'preview', slot: 'preview' as const, label: 'Preview' },
])
const hasChanges = ref(false)

const { failure, saving, submit } = useSaveForm({ errorMessages: reportErrorMessages })

async function handleUseAudience(template: string) {
  await submit(async () => {
    if (!draft.value) return
    draft.value = await updateReport(reportId, { version: draft.value.version, template })
    await change({ template: undefined })
    toast.add({ title: 'Changed the audience of the draft', color: 'success' })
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
            v-model:has-changes="hasChanges"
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
              :items="audienceItems"
              @update:model-value="(template) => change({ template: String(template) })"
            />
            <UAlert v-if="failure" role="alert" color="error" variant="subtle" :title="failure" />
            <UButton
              v-if="audience && canEdit"
              :label="`Use ${reportTemplateLabel(audience)} for this draft`"
              color="neutral"
              variant="outline"
              :loading="saving"
              @click="handleUseAudience(audience)"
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
            <div v-else class="rounded-md border border-default p-4 sm:p-6">
              <AcceptanceReportDocument :report="preview" />
            </div>
          </div>
        </template>
      </UTabs>
      <UnsavedChangesGuard :has-changes="hasChanges" />
    </template>
  </div>
</template>
