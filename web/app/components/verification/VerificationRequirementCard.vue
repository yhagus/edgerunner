<script setup lang="ts">
/** The delivery, the criteria and the outcome of one requirement in scope. */
const props = defineProps<{
  reviewId: string
  isConfirmed: boolean
  requirement: RequirementVerification
  verification: Verification
  confirm: (attemptIds: string[]) => Promise<void>
}>()
/** The proposed attempts ticked to be confirmed together. */
const selected = defineModel<string[]>('selected', { required: true })
const emit = defineEmits<{ changed: [] }>()

const { canEdit } = useReviewEditing()

const isRecordingDelivery = ref(false)
const headingId = useId()
const failures = computed(() =>
  props.verification.failures.filter(
    ({ requirementId }) => requirementId === props.requirement.requirementId,
  ),
)
const regression = computed(() =>
  requirementRegression(failures.value, props.requirement.requirementId),
)
const deliveries = computed(() =>
  props.verification.deliveryUpdates.filter(
    ({ requirementId }) => requirementId === props.requirement.requirementId,
  ),
)
</script>

<template>
  <article :aria-labelledby="headingId" class="space-y-4 rounded-md border border-default p-4">
    <header class="space-y-2">
      <p class="font-mono text-sm wrap-anywhere text-muted">{{ requirement.reference }}</p>
      <h3 :id="headingId" class="font-semibold wrap-anywhere text-highlighted">
        {{ requirement.title }}
      </h3>
      <div v-if="isConfirmed" class="flex flex-wrap items-center gap-2">
        <BusinessRequirementPriority :priority="requirement.priority" />
        <VerificationBadge :labels="requirementOutcomes" :value="requirement.outcome" />
        <VerificationBadge
          v-if="regression"
          :labels="regressionStatuses"
          :value="regression.status"
        />
        <VerificationBadge :labels="deliveryStatuses" :value="requirement.deliveryStatus" />
        <UButton
          v-if="canEdit('user_acceptance:create')"
          label="Record delivery"
          icon="i-lucide-truck"
          color="neutral"
          variant="outline"
          size="sm"
          @click="isRecordingDelivery = true"
        />
      </div>
      <p
        v-for="impact in regression?.businessImpacts"
        :key="impact"
        class="text-sm wrap-anywhere whitespace-pre-wrap"
      >
        Business impact: {{ impact }}
      </p>
    </header>

    <ul
      v-if="deliveries.length > 0"
      :aria-label="`Delivery history of ${requirement.reference}`"
      class="space-y-1 text-sm"
    >
      <li v-for="update in deliveries" :key="update.id" class="wrap-anywhere">
        {{ deliveryStatusLabel(update.status) }} on {{ update.reportedOn }}, reported by
        {{ update.representative }}, recorded by {{ update.recordedBy.name }}
        <span v-if="update.note" class="block whitespace-pre-wrap text-muted">
          {{ update.note }}
        </span>
      </li>
    </ul>

    <VerificationCriterion
      v-for="criterion in requirement.criteria"
      :key="criterion.criterionId"
      v-model:selected="selected"
      :review-id="reviewId"
      :is-confirmed="isConfirmed"
      :agreement-revision="verification.agreementRevision"
      :requirement-id="requirement.requirementId"
      :criterion="criterion"
      :history="criterionHistory(verification, requirement.requirementId, criterion)"
      :failure="failures.find(({ criterionId }) => criterionId === criterion.criterionId)"
      :confirm="confirm"
      @changed="emit('changed')"
    />

    <VerificationDeliveryModal
      v-if="isRecordingDelivery"
      v-model:open="isRecordingDelivery"
      :review-id="reviewId"
      :requirement="requirement"
      @changed="emit('changed')"
    />
  </article>
</template>
