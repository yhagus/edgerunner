<script setup lang="ts">
/** What the evidence supports, with what is missing and what to do next. */
const props = defineProps<{ readiness: Progress['readiness'] }>()

const headingId = useId()
const hasEssentialRisk = computed(() => isEssentialAtRisk(props.readiness.reasons))
</script>

<template>
  <section :aria-labelledby="headingId" class="space-y-3">
    <div class="flex flex-wrap items-center gap-2">
      <h3 :id="headingId" class="font-semibold text-highlighted">Business Readiness</h3>
      <VerificationBadge :labels="readinessStatuses" :value="readiness.status" />
    </div>
    <UAlert
      v-if="hasEssentialRisk"
      role="alert"
      color="error"
      variant="subtle"
      icon="i-lucide-triangle-alert"
      title="An Essential capability is broken or needs checking"
      description="The overall percentages do not show this launch risk."
    />
    <p v-if="readiness.reasons.length === 0" class="text-sm text-muted">
      Every agreed requirement is met.
    </p>
    <ul v-else aria-label="Reasons and next actions" class="space-y-2">
      <li
        v-for="reason in readiness.reasons"
        :key="`${reason.requirementId}-${reason.code}`"
        class="space-y-1 rounded-md bg-elevated/50 p-3 text-sm"
      >
        <p v-if="reason.requirementId" class="wrap-anywhere text-highlighted">
          <span class="font-mono">{{ reason.reference }}</span>
          {{ reason.title }}
        </p>
        <div class="flex flex-wrap items-center gap-2">
          <BusinessRequirementPriority v-if="reason.priority" :priority="reason.priority" />
          <VerificationBadge :labels="readinessReasonCodes" :value="reason.code" />
        </div>
        <p class="text-muted">Next: {{ reason.nextAction }}</p>
      </li>
    </ul>
  </section>
</template>
