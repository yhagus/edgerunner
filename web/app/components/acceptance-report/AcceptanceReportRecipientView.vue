<script setup lang="ts">
import type { Schemas } from '~/api/api-client'

/** What a recipient of a revision reads: the report and its files. */
const props = defineProps<{
  content: Schemas['ReportEditionContent']
  media: Schemas['ReportEditionMedia'][]
  sourceKey: string
  load: (mediaId: string) => Promise<Schemas['ReportMediaContent']>
}>()

const report = computed<ReportDocumentData>(() => ({
  type: props.content.type,
  template: props.content.template,
  language: props.content.language,
  localizedTitle: props.content.title,
  localizedCommentary: props.content.commentary,
  content: props.content.content,
  omittedSections: props.content.omittedSections,
}))
const words = computed(() => reportWords(props.content.language))

function captionOf(evidenceId: string) {
  const evidence = props.content.content.evidence.find(({ id }) => id === evidenceId)
  return evidence ? `${evidence.reference} ${evidence.title}: ${evidence.criterionText}` : ''
}
</script>

<template>
  <AcceptanceReportDocument :report="report">
    <section v-if="media.length" :aria-label="words.text.files" class="space-y-4">
      <h3 class="font-semibold text-highlighted">{{ words.text.files }}</h3>
      <AcceptanceReportEditionMedia
        v-for="file in media"
        :key="file.id"
        :media="file"
        :caption="captionOf(file.evidenceId)"
        :source-key="sourceKey"
        :load="load"
      />
    </section>
  </AcceptanceReportDocument>
</template>
