<script setup lang="ts">
import type { Schemas } from '~/api/api-client'
import { ApiError } from '~/api/api-error'

/**
 * Reviews what the draft would show its recipient, its files included, and
 * issues that as a numbered revision.
 */
const props = defineProps<{ report: AcceptanceReport; hasUnsavedChanges: boolean }>()
const emit = defineEmits<{ saved: [AcceptanceReport] }>()

const toast = useToast()
const { projectId, previewReport, updateReport, issueEdition, readDraftMedia } =
  useAcceptanceReports()

const {
  data: preview,
  error,
  status,
  refresh,
} = useAsyncData(
  `acceptance-report-preview-${projectId}-${props.report.id}`,
  () => previewReport(props.report.id),
  { watch: [() => props.report.version] },
)

const reason = ref('')
const hasRead = ref(false)
const hasAcknowledged = ref(false)
// An approval is only of the content that was on screen when it was given.
watch(
  () => `${preview.value?.version} ${preview.value?.digest}`,
  () => {
    hasRead.value = false
    hasAcknowledged.value = false
  },
)

const warnings = computed(
  () => preview.value?.textIssues.filter(({ blocked }) => !blocked).map((i) => i.section) ?? [],
)
/** The files of the preview that can still be shown. */
const availableMedia = computed(() => {
  const gone = new Set(preview.value?.unavailableMedia.map(({ id }) => id))
  return preview.value?.media.filter(({ id }) => !gone.has(id)) ?? []
})
const obstacles = computed(() => {
  const current = preview.value
  if (!current) return []
  return [
    current.textIssues.some(({ blocked }) => blocked) &&
      'Remove the secrets, credentials and URLs from the texts.',
    current.unavailableMedia.length > 0 &&
      'Replace or omit the files that are no longer available.',
    current.unreviewedMediaIds.length > 0 && 'Confirm every screenshot and recording.',
    current.pendingTranslationIds.length > 0 &&
      `Review the machine translations in the Translations tab: ${current.pendingTranslationIds.length}.`,
    props.hasUnsavedChanges && 'Save your changes to the draft.',
  ].filter((obstacle) => obstacle !== false)
})
const canIssue = computed(
  () =>
    preview.value?.ready === true &&
    status.value !== 'pending' &&
    !props.hasUnsavedChanges &&
    reason.value.trim() !== '' &&
    hasRead.value &&
    (warnings.value.length === 0 || hasAcknowledged.value),
)

const { failure, form, saving, submit } = useSaveForm({
  errorMessages: {
    ...reportErrorMessages,
    // The API asks for this only for screenshots and recordings of a Test Run.
    AUTH_FORBIDDEN:
      'Your role does not allow this. Files of a Test Run need the permission to read Test Runs: leave them out, or ask somebody who has it to issue the revision.',
  },
})

async function handleMediaChange(
  change: Pick<Schemas['AcceptanceReportServiceUpdateReportBody'], 'media' | 'reviewedMediaIds'>,
) {
  await submit(async () => {
    const saved = await updateReport(props.report.id, {
      version: props.report.version,
      ...change,
    })
    emit('saved', saved)
  })
}

async function handleIssue() {
  const approved = preview.value
  if (!approved || !canIssue.value) return
  await submit(async () => {
    try {
      const edition = await issueEdition(props.report.id, {
        version: approved.version,
        digest: approved.digest,
        reason: reason.value,
        confirmed: true,
        acknowledgedWarnings: warnings.value,
      })
      toast.add({ title: `Issued ${editionLabel(edition)}`, color: 'success' })
      await navigateTo(editionLink(projectId, edition.id))
    } catch (issueError) {
      // Shows what is there now, to be approved again.
      if (issueError instanceof ApiError) await refresh()
      throw issueError
    }
  })
}
</script>

<template>
  <div class="space-y-6">
    <RequestError
      v-if="error"
      title="The preview could not load"
      :error="error"
      @retry="refresh()"
    />
    <p v-else-if="!preview" role="status">Loading the preview…</p>
    <template v-else>
      <AcceptanceReportMediaSelection
        :report="report"
        :candidates="preview.mediaCandidates"
        :busy="saving"
        @change="handleMediaChange"
      />

      <section aria-label="Recipient preview" class="space-y-3">
        <h3 class="font-semibold text-highlighted">Recipient preview</h3>
        <p class="text-sm text-muted">What the next revision keeps, and nothing else.</p>
        <div class="rounded-md border border-default p-4 sm:p-6">
          <AcceptanceReportRecipientView
            :content="preview.content"
            :media="availableMedia"
            :source-key="`preview-${report.id}-${preview.digest}`"
            :load="(mediaId) => readDraftMedia(report.id, mediaId)"
          />
        </div>
      </section>

      <UForm ref="form" :state="{ reason }" class="space-y-4" @submit="handleIssue">
        <h3 class="font-semibold text-highlighted">Issue a revision</h3>
        <SensitiveTextChecks v-model:acknowledged="hasAcknowledged" :issues="preview.textIssues" />
        <ul
          v-if="obstacles.length"
          aria-label="Before this can be issued"
          class="list-disc pl-5 text-sm text-warning"
        >
          <li v-for="obstacle in obstacles" :key="obstacle">{{ obstacle }}</li>
        </ul>
        <UFormField label="Reason for this revision" name="reason">
          <UTextarea
            v-model="reason"
            required
            :maxlength="reportLimits.reason"
            autoresize
            :rows="2"
            class="w-full"
          />
        </UFormField>
        <UCheckbox v-model="hasRead" label="I have read the previewed content and evidence" />
        <p class="text-sm text-muted">A revision never changes. Nothing is published or shared.</p>
        <UAlert v-if="failure" role="alert" color="error" variant="subtle" :title="failure" />
        <UButton type="submit" label="Issue revision" :loading="saving" :disabled="!canIssue" />
      </UForm>
    </template>
  </div>
</template>
