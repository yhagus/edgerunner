<script setup lang="ts">
/**
 * What was decided and committed, kept apart from where the same requirements
 * stand in their latest delivery.
 */
const props = defineProps<{ content: ReportContent; language: string }>()

const words = computed(() => reportWords(props.language))

const position = computed(() => props.content.currentPosition)
</script>

<template>
  <div class="space-y-10">
    <section :aria-label="words.text.decisionTitle" class="space-y-2">
      <h3 class="font-semibold text-highlighted">{{ words.text.decisionTitle }}</h3>
      <p v-if="content.completedAt" class="text-sm text-muted">
        {{ words.text.historicalFrom }}
        <NuxtTime :datetime="content.completedAt" :locale="words.locale" date-style="medium" />.
        {{ words.text.historicalTo }}
      </p>
      <VerificationBadge
        v-if="content.decision.status"
        :labels="words.badges.decisions"
        :value="content.decision.status"
      />
      <p v-else class="text-sm text-muted">{{ words.text.noDecision }}</p>
      <ul v-if="content.decision.decisions.length > 0" class="space-y-1 text-sm">
        <li
          v-for="(decision, index) in content.decision.decisions"
          :key="index"
          class="wrap-anywhere"
        >
          {{ decision.decisionMaker }},
          {{ wordFor(words.responsibilities, decision.responsibility) }},
          {{ decision.businessAreaName || words.text.wholeReview }}:
          {{ badgeLabel(words.badges.decisions, decision.outcome) }} {{ words.text.decidedOn }}
          <AcceptanceReportDate :date="decision.decidedOn" :locale="words.locale" />
        </li>
      </ul>
    </section>

    <section class="space-y-2">
      <h3 class="font-semibold text-highlighted">{{ words.text.commitmentsTitle }}</h3>
      <p v-if="content.commitments.length === 0" class="text-sm text-muted">
        {{ words.text.noCommitments }}
      </p>
      <ul v-else :aria-label="words.text.commitmentsTitle" class="space-y-1 text-sm">
        <li v-for="item in content.commitments" :key="item.conditionId" class="wrap-anywhere">
          {{ item.commitment }}. {{ words.text.owner }} {{ item.owner }}, {{ words.text.due }}
          <AcceptanceReportDate :date="item.dueOn" :locale="words.locale" /><template
            v-if="item.overdue"
            >, {{ words.text.overdue }}</template
          >.
        </li>
      </ul>
    </section>

    <section :aria-label="words.text.currentReadinessTitle" class="space-y-3">
      <h3 class="font-semibold text-highlighted">{{ words.text.currentReadinessTitle }}</h3>
      <p class="text-sm wrap-anywhere text-muted">
        {{ words.text.byLatestDelivery }}: {{ position.reviewNames.join(', ') }}.
      </p>
      <VerificationBadge :labels="words.badges.readiness" :value="position.readiness.status" />
      <ProgressMeasureCards :measures="position.measures" :language="language" />
    </section>
  </div>
</template>
