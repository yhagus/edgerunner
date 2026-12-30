<script setup lang="ts">
/** What does not work now and what it costs, with QA's advice. */
defineProps<{ content: ReportContent }>()
</script>

<template>
  <div class="space-y-10">
    <section class="space-y-2">
      <h3 class="font-semibold text-highlighted">Outstanding problems</h3>
      <p v-if="content.problems.length === 0" class="text-sm text-muted">
        No Regression is outstanding.
      </p>
      <ul v-else aria-label="Outstanding problems" class="space-y-2 text-sm">
        <li
          v-for="problem in content.problems"
          :key="`${problem.requirementId}-${problem.criterionId}`"
          class="wrap-anywhere"
        >
          <p>{{ problemText(problem) }}</p>
          <p v-if="problem.businessImpact" class="whitespace-pre-wrap">
            {{ impactText(problem.businessImpact) }}
          </p>
        </li>
      </ul>
    </section>

    <section class="space-y-2">
      <h3 class="font-semibold text-highlighted">QA recommendation</h3>
      <p v-if="!content.recommendation" class="text-sm text-muted">
        QA has not recorded a recommendation.
      </p>
      <template v-else>
        <VerificationBadge :labels="readinessStatuses" :value="content.recommendation.status" />
        <p v-if="content.recommendation.outdated" class="text-sm text-warning">
          Made for an earlier state of the records.
        </p>
        <p class="wrap-anywhere whitespace-pre-wrap">{{ content.recommendation.summary }}</p>
        <ul class="list-disc pl-5 text-sm">
          <li
            v-for="action in content.recommendation.nextActions"
            :key="action"
            class="wrap-anywhere"
          >
            {{ action }}
          </li>
        </ul>
      </template>
    </section>
  </div>
</template>
