<script setup lang="ts">
import type { Schemas } from '~/api/api-client'

/** The screenshots and recordings of the selected evidence, to include in the report. */
const props = defineProps<{
  report: AcceptanceReport
  candidates: ReportMediaCandidate[]
  busy: boolean
}>()
const emit = defineEmits<{
  change: [Pick<Schemas['AcceptanceReportServiceUpdateReportBody'], 'media' | 'reviewedMediaIds'>]
}>()

const rows = computed(() => reportMediaRows(props.candidates, props.report.media))

function evidenceLabel(evidenceId: string) {
  const evidence = props.report.evidenceCandidates.find(({ id }) => id === evidenceId)
  return evidence ? `${evidence.reference} ${evidence.title}: ${evidence.criterionText}` : ''
}

function changeSelection(items: Schemas['ReportMediaItem'][]) {
  emit('change', { media: { items } })
}
</script>

<template>
  <fieldset class="space-y-3">
    <legend class="font-semibold text-highlighted">Screenshots and recordings</legend>
    <p v-if="report.template === 'executive_summary'" class="text-sm text-muted">
      The Executive Summary leaves evidence out, so no file is issued with it.
    </p>
    <p v-if="rows.length === 0" class="text-sm text-muted">
      The selected evidence has no screenshot or recording.
    </p>
    <div
      v-for="row in rows"
      :key="`${row.evidenceId}-${row.id}`"
      class="space-y-2 rounded-md border border-default p-3"
    >
      <UCheckbox
        :model-value="Boolean(row.selected)"
        :label="`Include ${row.name}`"
        :description="evidenceLabel(row.evidenceId)"
        :disabled="busy || (!row.available && !row.selected)"
        @update:model-value="changeSelection(toggledMedia(report.media, row))"
      />
      <p v-if="!row.available" class="text-sm text-warning">
        {{ row.name }} is no longer available.
        {{ row.selected ? 'Omit it, or include another file instead.' : '' }}
      </p>
      <AcceptanceReportMediaItem
        v-else-if="row.selected"
        :report-id="report.id"
        :media="row.selected"
        :busy="busy"
        @redact="(masks) => changeSelection(maskedMedia(report.media, row.id, masks))"
        @review="emit('change', { reviewedMediaIds: [row.id] })"
      />
    </div>
  </fieldset>
</template>
