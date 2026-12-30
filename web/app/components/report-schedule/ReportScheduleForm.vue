<script setup lang="ts">
import * as v from 'valibot'
import type { FormSubmitEvent } from '@nuxt/ui'

/** Creates a Report Schedule, or edits `schedule` when there is one. */
const props = defineProps<{ schedule?: ReportSchedule }>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ saved: [] }>()

/** The API's limit, see api/project/v1/report_schedule.proto. */
const cronLength = 200
const defaultCron = '0 6 * * 1'

// The API decides which expressions are valid and words the refusal.
const schema = v.object({
  reviewId: v.pipe(v.string(), v.nonEmpty('Choose the Acceptance Review')),
  template: v.string(),
  cron: v.pipe(
    v.string(),
    v.trim(),
    v.nonEmpty('Enter when a draft is due'),
    v.maxLength(cronLength, `Use at most ${cronLength} characters`),
  ),
  timeZone: v.pipe(v.string(), v.nonEmpty('Choose a time zone')),
})
type ScheduleInput = v.InferOutput<typeof schema>

const toast = useToast()
const { listReviews } = useAcceptanceReviews()
const { createSchedule, projectId, updateSchedule } = useReportSchedules()

const { data: reviews, error: reviewsError } = useAsyncData(
  `report-schedule-reviews-${projectId}`,
  () => listReviews({ page: 1, limit: 100 }),
)
const reviewItems = computed(() => {
  const { schedule } = props
  // The review of a schedule cannot be changed, and may be beyond the list.
  if (schedule) return [{ value: schedule.reviewId, label: schedule.reviewName }]
  return (reviews.value?.items ?? [])
    .filter((review) => review.status === 'confirmed')
    .map(({ id, name }) => ({ value: id, label: name }))
})
const audienceItems = Object.entries(reportTemplates).map(([value, { label }]) => ({
  value,
  label,
}))

const draft = reactive<ScheduleInput>({ reviewId: '', template: '', cron: '', timeZone: '' })
const { dialog, failure, saving, submit } = useSaveForm({
  open,
  errorMessages: reportScheduleErrors,
})

watch(open, (isOpen) => {
  if (!isOpen) return
  const { schedule } = props
  Object.assign(draft, {
    reviewId: schedule?.reviewId ?? '',
    template: schedule?.template ?? 'executive_summary',
    cron: schedule?.cron ?? defaultCron,
    timeZone: schedule?.timeZone ?? ownTimeZone(),
  })
})

const timeZones = computed(() => [
  ...new Set([...(props.schedule ? [props.schedule.timeZone] : []), ...timeZoneChoices()]),
])

async function handleSubmit({ data }: FormSubmitEvent<ScheduleInput>) {
  await submit(async () => {
    const { schedule } = props
    const { reviewId, ...changes } = data
    await (schedule ? updateSchedule(schedule.id, changes) : createSchedule(data))
    toast.add({
      title: schedule ? 'Saved the schedule' : 'Created the schedule',
      color: 'success',
    })
    open.value = false
    emit('saved')
  })
}
</script>

<template>
  <USlideover
    v-model:open="open"
    v-bind="dialog"
    :title="schedule ? 'Edit Report Schedule' : 'New Report Schedule'"
    description="Prepares a private Progress Report draft at each due time. It runs no tests."
    :ui="{ footer: 'justify-end' }"
  >
    <template #body>
      <UForm
        id="report-schedule-form"
        ref="form"
        :schema="schema"
        :state="draft"
        class="space-y-4"
        @submit="handleSubmit"
      >
        <UAlert v-if="failure" role="alert" color="error" variant="subtle" :title="failure" />
        <UAlert
          v-if="reviewsError"
          role="alert"
          color="error"
          variant="subtle"
          title="The reviews could not load. Reload the page to try again."
        />
        <UFormField label="Acceptance Review" name="reviewId">
          <USelect
            v-model="draft.reviewId"
            :items="reviewItems"
            :disabled="Boolean(schedule)"
            placeholder="Choose a confirmed review"
            class="w-full"
          />
        </UFormField>
        <UFormField label="Audience" name="template">
          <USelect v-model="draft.template" :items="audienceItems" class="w-full" />
        </UFormField>

        <UFormField
          label="Reporting period"
          name="cron"
          help="A cron expression: minute, hour, day of the month, month and day of the week."
        >
          <UInput
            v-model="draft.cron"
            autocomplete="off"
            spellcheck="false"
            class="w-full"
            :ui="{ base: 'font-mono' }"
          />
        </UFormField>
        <div role="group" aria-label="Common choices" class="flex flex-wrap gap-1.5">
          <UButton
            v-for="{ label, cron } in commonReportSchedules"
            :key="cron"
            :label="label"
            size="xs"
            color="neutral"
            variant="outline"
            :aria-pressed="draft.cron === cron"
            active-variant="subtle"
            :active="draft.cron === cron"
            @click="draft.cron = cron"
          />
        </div>
        <UFormField label="Time zone" name="timeZone">
          <USelectMenu
            v-model="draft.timeZone"
            :items="timeZones"
            virtualize
            icon="i-lucide-globe"
            :search-input="{ placeholder: 'Find a time zone' }"
            class="w-full"
          />
        </UFormField>
        <ScheduledRunPreview :schedule="{ cron: draft.cron, timeZone: draft.timeZone }" />

        <ul class="list-disc space-y-1 ps-4 text-sm text-muted">
          <li>Each draft shows the changes since the report before it. The first has none.</li>
          <li>Nothing is published or shared.</li>
          <li>Drafts are prepared with your permission.</li>
        </ul>
      </UForm>
    </template>
    <template #footer>
      <UButton
        label="Cancel"
        color="neutral"
        variant="outline"
        :disabled="saving"
        @click="open = false"
      />
      <UButton
        type="submit"
        form="report-schedule-form"
        :label="schedule ? 'Save' : 'Create'"
        :loading="saving"
      />
    </template>
  </USlideover>
</template>
