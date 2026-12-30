<script setup lang="ts">
/**
 * A report as its audience reads it, and nothing else: no editing controls and
 * no links into the Project.
 */
const props = defineProps<{ report: ReportDocumentData }>()

const content = computed(() => props.report.content)
const filtered = computed(() => omittedText(props.report.omittedSections))
const isShown = (section: string) => !props.report.omittedSections.includes(section)
const commentaryOf = computed(() =>
  commentaryFields.filter(({ key }) => props.report.commentary[key].trim() !== ''),
)
</script>

<template>
  <article class="space-y-10">
    <header class="space-y-2">
      <p class="text-sm text-muted">
        {{ reportTypeLabel(report.type) }} · {{ reportTemplateLabel(report.template) }}
      </p>
      <h3 class="text-xl font-semibold wrap-anywhere text-highlighted">{{ report.title }}</h3>
      <p class="text-sm wrap-anywhere">
        {{ content.reviewName }}
        <template v-if="content.releaseVersion">, version {{ content.releaseVersion }}</template>
        <template v-if="content.phase">, phase {{ content.phase }}</template>
        , Delivery Order {{ deliveryText(content) }}
      </p>
      <p class="text-sm text-muted">
        Agreed Scope revision {{ content.agreementRevision }}, as recorded on
        <NuxtTime :datetime="content.effectiveAt" date-style="medium" time-style="short" />.
      </p>
      <p v-if="filtered" class="text-sm text-muted">{{ filtered }}</p>
    </header>

    <section v-for="{ key, label } in commentaryOf" :key="key" class="space-y-2">
      <h3 class="font-semibold text-highlighted">{{ label }}</h3>
      <p class="wrap-anywhere whitespace-pre-wrap">{{ report.commentary[key] }}</p>
    </section>

    <section aria-label="Scope and progress" class="space-y-3">
      <h3 class="font-semibold text-highlighted">Scope and progress</h3>
      <p class="text-sm">
        {{ scopeGrowthText(content.originalTotal, content.overall.total) }} Compared with what was
        first agreed.
      </p>
      <ProgressMeasureCards :measures="content.overall" />
    </section>

    <ProgressReadiness :readiness="content.readiness" />
    <AcceptanceReportImpact :content="content" />
    <AcceptanceReportChanges :changes="content.changes" />
    <AcceptanceReportDecision :content="content" />
    <AcceptanceReportScope :content="content" :is-shown="isShown" />
  </article>
</template>
