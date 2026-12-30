<script setup lang="ts">
/** The detail behind the figures, as much of it as the audience is shown. */
const props = defineProps<{
  content: ReportContent
  language: string
  isShown: (section: string) => boolean
}>()

const words = computed(() => reportWords(props.language))
const scopeChanges = computed(() =>
  props.content.scopeChanges.map((change) => scopeItem(change, words.value.movement)),
)
/** The rows are named after priorities in the language of the report. */
const priorities = computed(() =>
  priorityRows(props.content.priorities).map((row) => ({
    ...row,
    name: wordFor(words.value.priorities, row.key),
  })),
)
</script>

<template>
  <div class="space-y-10">
    <section v-if="scopeChanges.length > 0" class="space-y-2">
      <h3 class="font-semibold text-highlighted">{{ words.text.approvedChanges }}</h3>
      <ul :aria-label="words.text.approvedChanges" class="space-y-2 text-sm">
        <li v-for="item in scopeChanges" :key="item.key" class="wrap-anywhere">
          <p>{{ item.text }}</p>
          <p v-if="item.detail">{{ item.detail }}</p>
        </li>
      </ul>
    </section>

    <section v-if="isShown('areas')" class="space-y-4">
      <ProgressBreakdown
        :caption="words.text.byArea"
        :group-label="words.text.area"
        :language="language"
        :rows="areaRows(content.areas)"
      />
      <ProgressBreakdown
        :caption="words.text.byPriority"
        :group-label="words.text.priority"
        :language="language"
        :rows="priorities"
      />
    </section>

    <section v-if="isShown('requirements')" class="space-y-3">
      <h3 class="font-semibold text-highlighted">{{ words.text.currentScope }}</h3>
      <ul :aria-label="words.text.currentScope" class="space-y-3">
        <li
          v-for="requirement in content.requirements"
          :key="requirement.requirementId"
          class="space-y-1 rounded-md border border-default p-3 text-sm"
        >
          <p class="wrap-anywhere text-highlighted">
            <span class="font-mono">{{ requirement.reference }}</span> {{ requirement.title }}
          </p>
          <VerificationBadge :labels="words.badges.outcomes" :value="requirement.outcome" />
          <p class="wrap-anywhere whitespace-pre-wrap text-muted">{{ requirement.description }}</p>
          <ul v-if="isShown('criteria')" class="list-disc pl-5">
            <li
              v-for="criterion in requirement.criteria"
              :key="criterion.criterionId"
              class="wrap-anywhere"
            >
              {{ criterion.text }}: {{ badgeLabel(words.badges.criteria, criterion.state) }}
              <template v-if="!criterion.mandatory">({{ words.text.optional }})</template>
            </li>
          </ul>
        </li>
      </ul>
      <p v-for="exclusion in content.exclusions" :key="exclusion" class="text-sm wrap-anywhere">
        {{ words.text.excluded }}: {{ exclusion }}
      </p>
    </section>

    <section v-if="isShown('original_scope')" class="space-y-2">
      <h3 class="font-semibold text-highlighted">{{ words.text.originalScope }}</h3>
      <ul :aria-label="words.text.originalScope" class="list-disc pl-5 text-sm">
        <li
          v-for="requirement in content.originalScope"
          :key="requirement.requirementId"
          class="wrap-anywhere"
        >
          <span class="font-mono">{{ requirement.reference }}</span> {{ requirement.title }}
        </li>
      </ul>
      <p
        v-for="exclusion in content.originalExclusions"
        :key="exclusion"
        class="text-sm wrap-anywhere"
      >
        {{ words.text.excluded }}: {{ exclusion }}
      </p>
    </section>

    <section v-if="isShown('evidence')" class="space-y-2">
      <h3 class="font-semibold text-highlighted">{{ words.text.evidenceTitle }}</h3>
      <p v-if="content.evidence.length === 0" class="text-sm text-muted">
        {{ words.text.noEvidence }}
      </p>
      <ul v-else :aria-label="words.text.evidenceTitle" class="space-y-2 text-sm">
        <li v-for="evidence in content.evidence" :key="evidence.id" class="wrap-anywhere">
          <p>
            <span class="font-mono">{{ evidence.reference }}</span> {{ evidence.criterionText }}:
            {{ badgeLabel(words.badges.results, evidence.result) }} {{ words.text.observedOn }}
            <AcceptanceReportDate :date="evidence.observedOn" :locale="words.locale" />
          </p>
          <p class="whitespace-pre-wrap text-muted">{{ evidence.observation }}</p>
        </li>
      </ul>
    </section>
  </div>
</template>
