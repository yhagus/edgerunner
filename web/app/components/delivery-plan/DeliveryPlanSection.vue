<script setup lang="ts">
/** The target date and Planned Checkpoints in force, and the versions before. */
const props = defineProps<{ reviewId: string; plans: DeliveryPlans }>()
const emit = defineEmits<{ changed: [] }>()

const { canEdit } = useReviewEditing()
const headingId = useId()
const isRecording = ref(false)
const earlier = computed(() => props.plans.history.slice(0, -1).toReversed())
</script>

<template>
  <section :aria-labelledby="headingId" class="space-y-3">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <h3 :id="headingId" class="font-semibold text-highlighted">Delivery plan</h3>
      <UButton
        v-if="canEdit('user_acceptance:update')"
        :label="plans.current ? 'Change plan' : 'Record plan'"
        icon="i-lucide-calendar-range"
        color="neutral"
        variant="outline"
        size="sm"
        @click="isRecording = true"
      />
    </div>
    <p v-if="!plans.current" class="text-sm text-muted">
      No target date or Planned Checkpoints have been recorded.
    </p>
    <DeliveryPlanVersion v-else :plan="plans.current" />
    <details v-if="earlier.length > 0" class="text-sm">
      <summary class="cursor-pointer text-muted">Earlier versions ({{ earlier.length }})</summary>
      <div class="mt-2 space-y-3">
        <DeliveryPlanVersion v-for="plan in earlier" :key="plan.version" :plan="plan" />
      </div>
    </details>
    <DeliveryPlanModal
      v-if="isRecording"
      v-model:open="isRecording"
      :review-id="reviewId"
      :current="plans.current"
      @changed="emit('changed')"
    />
  </section>
</template>
