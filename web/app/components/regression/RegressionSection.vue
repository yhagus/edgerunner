<script setup lang="ts">
/** What has stopped working, what recovered or came back, and every failure. */
const props = defineProps<{ summary: RegressionSummary; failures: FailureHistory[] }>()

const headingId = useId()
const counts = computed(() => regressionCounts(props.summary, props.failures))
</script>

<template>
  <section :aria-labelledby="headingId" class="space-y-3">
    <h3 :id="headingId" class="font-semibold text-highlighted">Regressions and failures</h3>
    <dl class="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
      <div v-for="count in counts" :key="count.label" class="rounded-md bg-elevated/50 p-3">
        <dt class="text-sm text-muted">{{ count.label }}</dt>
        <dd>
          <span class="text-xl font-semibold text-highlighted">{{
            count.requirements.length
          }}</span>
          <span v-for="name in count.requirements" :key="name" class="block text-sm wrap-anywhere">
            {{ name }}
          </span>
        </dd>
      </div>
    </dl>
    <p v-if="failures.length === 0" class="text-sm text-muted">
      No agreed criterion has a confirmed failure.
    </p>
    <ul v-else aria-label="Failed criteria" class="space-y-2">
      <li
        v-for="history in failures"
        :key="`${history.requirementId}-${history.criterionId}`"
        class="space-y-2 rounded-md border border-default p-3 text-sm"
      >
        <p class="wrap-anywhere text-highlighted">
          <span class="font-mono">{{ history.reference }}</span> {{ history.title }}
        </p>
        <p class="wrap-anywhere">{{ history.criterionText }}</p>
        <div class="flex flex-wrap items-center gap-2">
          <BusinessRequirementPriority :priority="history.priority" />
          <VerificationBadge
            v-if="history.status"
            :labels="regressionStatuses"
            :value="history.status"
          />
        </div>
        <p v-if="outstandingImpact(history)" class="wrap-anywhere whitespace-pre-wrap">
          Business impact: {{ outstandingImpact(history) }}
        </p>
        <RegressionHistory :history="history" />
      </li>
    </ul>
  </section>
</template>
