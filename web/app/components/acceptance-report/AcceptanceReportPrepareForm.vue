<script setup lang="ts">
import * as v from 'valibot'

/**
 * Drafts a report of a confirmed review. The server takes the figures; nothing
 * here can change them.
 */
const props = defineProps<{
  type: ReportType
  /** The review to start with. */
  reviewId?: string
  /** Whether the review is given and cannot be changed. */
  isReviewFixed?: boolean
}>()
const emit = defineEmits<{ prepared: [AcceptanceReport] }>()

const { listReviews } = useAcceptanceReviews()
const { projectId, listReports, prepareReport } = useAcceptanceReports()

/** The selects have no empty value, so the defaults need one. */
const usualTemplate = 'usual'
const latestReport = 'latest'
const initialLanguage: ReportLanguage = 'en'
const input = reactive<{
  reviewId: string
  type: ReportType
  language: ReportLanguage
  template: string
  at: string
  sinceReportId: string
  title: string
}>({
  reviewId: props.reviewId ?? '',
  type: props.type,
  // A report's language has nothing to do with that of the dashboard.
  language: initialLanguage,
  template: usualTemplate,
  at: '',
  sinceReportId: latestReport,
  title: '',
})
const today = new Date().toISOString().slice(0, 10)
const schema = v.object({
  reviewId: v.pipe(v.string(), v.nonEmpty('Choose the Acceptance Review')),
  at: v.pipe(
    v.string(),
    v.check((date) => date <= today, 'Choose today or an earlier date'),
  ),
  title: v.pipe(
    v.string(),
    v.maxLength(reportLimits.title, `Use at most ${reportLimits.title} characters`),
  ),
})

const { data: reviews, error: reviewsError } = useAsyncData(`report-reviews-${projectId}`, () =>
  listReviews({ page: 1, limit: 100 }),
)
const reviewItems = computed(
  () =>
    reviews.value?.items
      .filter(({ status }) => status === 'confirmed')
      .map(({ id, name }) => ({ value: id, label: name })) ?? [],
)

const { data: previous, error: previousError } = useAsyncData(
  `report-previous-${projectId}-${useId()}`,
  async () =>
    input.reviewId ? listReports({ reviewId: input.reviewId, page: 1, limit: 100 }) : undefined,
  { watch: [() => input.reviewId] },
)
const sinceItems = computed(() => [
  { value: latestReport, label: 'The latest earlier report' },
  ...earlierReports(previous.value?.items ?? [], input.at).map((report) => ({
    value: report.id,
    label: `${report.title} (${report.effectiveAt.slice(0, 10)})`,
  })),
])
watch(sinceItems, (items) => {
  if (!items.some(({ value }) => value === input.sinceReportId)) input.sinceReportId = latestReport
})

const typeItems = Object.entries(reportTypes).map(([value, { label }]) => ({ value, label }))
const languageItems = Object.entries(reportLanguages).map(([value, { label }]) => ({
  value,
  label,
}))
const templateItems = [
  { value: usualTemplate, label: 'Usual for the report type' },
  ...Object.entries(reportTemplates).map(([value, { label }]) => ({ value, label })),
]

const { failure, form, saving, submit } = useSaveForm({ errorMessages: reportErrorMessages })

async function handleSubmit() {
  await submit(async () => {
    const body = prepareReportBody({
      type: input.type,
      language: input.language,
      date: input.at,
      title: input.title,
      template: input.template === usualTemplate ? '' : input.template,
      sinceReportId: input.sinceReportId === latestReport ? '' : input.sinceReportId,
    })
    emit('prepared', await prepareReport(input.reviewId, body))
  })
}
</script>

<template>
  <UForm
    ref="form"
    :schema="schema"
    :state="input"
    :validate-on="['change', 'input']"
    class="space-y-4"
    @submit="handleSubmit"
  >
    <UAlert v-if="failure" role="alert" color="error" variant="subtle" :title="failure" />
    <UAlert
      v-if="reviewsError || previousError"
      role="alert"
      color="error"
      variant="subtle"
      title="The reviews or earlier reports could not load. Reload the page."
    />

    <UFormField v-if="!isReviewFixed" label="Acceptance Review" name="reviewId">
      <USelect
        v-model="input.reviewId"
        :items="reviewItems"
        placeholder="Choose a confirmed review"
        class="w-full"
      />
    </UFormField>
    <URadioGroup v-model="input.type" legend="Report" :items="typeItems" />
    <URadioGroup
      v-model="input.language"
      legend="Report language"
      orientation="horizontal"
      :items="languageItems"
    />
    <UFormField label="Audience" name="template">
      <USelect v-model="input.template" :items="templateItems" class="w-full" />
    </UFormField>
    <UFormField
      label="Effective date"
      name="at"
      help="The figures at the end of this day in UTC. Empty means now."
    >
      <UInput v-model="input.at" type="date" :max="today" class="w-44" />
    </UFormField>
    <UFormField label="Count changes from" name="sinceReportId">
      <USelect v-model="input.sinceReportId" :items="sinceItems" class="w-full" />
    </UFormField>
    <UFormField label="Title" name="title" hint="Optional">
      <UInput v-model="input.title" autocomplete="off" class="w-full" />
    </UFormField>

    <UButton type="submit" :label="`Prepare ${reportTypeLabel(input.type)}`" :loading="saving" />
  </UForm>
</template>
