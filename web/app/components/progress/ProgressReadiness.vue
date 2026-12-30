<script setup lang="ts">
/** What the evidence supports, with what is missing and what to do next. */
const props = defineProps<{ readiness: Progress['readiness']; language?: string }>()

const words = computed(() => reportWords(props.language ?? 'en'))

const headingId = useId()
const nextActions = computed<Partial<Record<string, string>>>(() => words.value.nextActions)
const hasEssentialRisk = computed(() => isEssentialAtRisk(props.readiness.reasons))
</script>

<template>
  <section :aria-labelledby="headingId" class="space-y-3">
    <div class="flex flex-wrap items-center gap-2">
      <h3 :id="headingId" class="font-semibold text-highlighted">
        {{ words.text.readinessTitle }}
      </h3>
      <VerificationBadge :labels="words.badges.readiness" :value="readiness.status" />
    </div>
    <UAlert
      v-if="hasEssentialRisk"
      role="alert"
      color="error"
      variant="subtle"
      icon="i-lucide-triangle-alert"
      :title="words.text.essentialAtRisk"
      :description="words.text.essentialAtRiskDetail"
    />
    <p v-if="readiness.reasons.length === 0" class="text-sm text-muted">
      {{ words.text.everythingMet }}
    </p>
    <ul v-else :aria-label="words.text.reasonsList" class="space-y-2">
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
          <BusinessRequirementPriority
            v-if="reason.priority"
            :priority="reason.priority"
            :label="wordFor(words.priorities, reason.priority)"
          />
          <VerificationBadge :labels="words.badges.reasons" :value="reason.code" />
        </div>
        <p class="text-muted">
          {{ words.text.next }}: {{ nextActions[reason.code] ?? reason.nextAction }}
        </p>
      </li>
    </ul>
  </section>
</template>
