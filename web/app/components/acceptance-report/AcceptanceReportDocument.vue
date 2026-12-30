<script setup lang="ts">
/**
 * A report as its audience reads it, and nothing else: no editing controls and
 * no links into the Project.
 */
const props = defineProps<{ report: ReportDocumentData }>()

const content = computed(() => props.report.content)
const words = computed(() => reportWords(props.report.language))
const filtered = computed(() => words.value.omitted(props.report.omittedSections))
const isShown = (section: string) => !props.report.omittedSections.includes(section)
const delivery = computed(() => {
  const { reviewName, releaseVersion, phase, deliverySequence, deliveryOrder } = content.value
  const { text } = words.value
  return [
    reviewName,
    releaseVersion && `${text.version} ${releaseVersion}`,
    phase && `${text.phase} ${phase}`,
    `${text.deliveryOrder} ${deliverySequence || text.mainSequence}`,
    String(deliveryOrder),
  ]
    .filter(Boolean)
    .join(', ')
})
const commentaryOf = computed(() =>
  commentaryFields.filter(({ key }) => props.report.localizedCommentary[key].trim() !== ''),
)
</script>

<template>
  <article :lang="report.language" class="space-y-10">
    <header class="space-y-2">
      <p class="text-sm text-muted">
        {{ wordFor(words.types, report.type) }} · {{ wordFor(words.templates, report.template) }}
      </p>
      <h3 class="text-xl font-semibold wrap-anywhere text-highlighted">
        {{ report.localizedTitle }}
      </h3>
      <p class="text-sm wrap-anywhere">{{ delivery }}</p>
      <p class="text-sm text-muted">
        {{ words.text.agreedScopeRevision }} {{ content.agreementRevision }},
        {{ words.text.asRecordedOn }}
        <NuxtTime
          :datetime="content.effectiveAt"
          :locale="words.locale"
          date-style="medium"
          time-style="short"
        />.
      </p>
      <p v-if="filtered" class="text-sm text-muted">{{ filtered }}</p>
    </header>

    <section v-for="{ key } in commentaryOf" :key="key" class="space-y-2">
      <h3 class="font-semibold text-highlighted">{{ words.commentary[key] }}</h3>
      <p class="wrap-anywhere whitespace-pre-wrap">{{ report.localizedCommentary[key] }}</p>
    </section>

    <section :aria-label="words.text.scopeAndProgress" class="space-y-3">
      <h3 class="font-semibold text-highlighted">{{ words.text.scopeAndProgress }}</h3>
      <p class="text-sm">
        {{ words.scopeGrowth(content.originalTotal, content.overall.total) }}
        {{ words.text.comparedWithFirst }}
      </p>
      <ProgressMeasureCards :measures="content.overall" :language="report.language" />
    </section>

    <ProgressReadiness :readiness="content.readiness" :language="report.language" />
    <AcceptanceReportImpact :content="content" :language="report.language" />
    <AcceptanceReportStability :stability="content.stability" :language="report.language" />
    <AcceptanceReportChanges :changes="content.changes" :language="report.language" />
    <AcceptanceReportDecision :content="content" :language="report.language" />
    <AcceptanceReportScope :content="content" :language="report.language" :is-shown="isShown" />
    <slot />
  </article>
</template>
