<script setup lang="ts">
/** What does not work now and what it costs, with QA's advice. */
const props = defineProps<{ content: ReportContent; language: string }>()

const words = computed(() => reportWords(props.language))
</script>

<template>
  <div class="space-y-10">
    <section class="space-y-2">
      <h3 class="font-semibold text-highlighted">{{ words.text.problemsTitle }}</h3>
      <p v-if="content.problems.length === 0" class="text-sm text-muted">
        {{ words.text.noProblems }}
      </p>
      <ul v-else :aria-label="words.text.problemsTitle" class="space-y-2 text-sm">
        <li
          v-for="problem in content.problems"
          :key="`${problem.requirementId}-${problem.criterionId}`"
          class="wrap-anywhere"
        >
          <p>{{ words.movement.problem(problem) }}</p>
          <p v-if="problem.businessImpact" class="whitespace-pre-wrap">
            {{ words.movement.impact(problem.businessImpact) }}
          </p>
        </li>
      </ul>
    </section>

    <section class="space-y-2">
      <h3 class="font-semibold text-highlighted">{{ words.text.recommendationTitle }}</h3>
      <p v-if="!content.recommendation" class="text-sm text-muted">
        {{ words.text.noRecommendation }}
      </p>
      <template v-else>
        <VerificationBadge
          :labels="words.badges.readiness"
          :value="content.recommendation.status"
        />
        <p v-if="content.recommendation.outdated" class="text-sm text-warning">
          {{ words.text.outdatedRecommendation }}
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
