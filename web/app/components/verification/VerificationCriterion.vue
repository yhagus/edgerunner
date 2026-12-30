<script setup lang="ts">
import { describeError } from '~/api/api-error'

/** One criterion: its state, its checks here and the evidence from before. */
const props = defineProps<{
  reviewId: string
  isConfirmed: boolean
  agreementRevision: number
  requirementId: string
  criterion: CriterionVerification
  history: CriterionHistory
  /** Absent while the criterion has never failed. */
  failure?: FailureHistory
  confirm: (attemptIds: string[]) => Promise<void>
}>()
const selected = defineModel<string[]>('selected', { required: true })
const emit = defineEmits<{ changed: [] }>()

const { canEdit } = useReviewEditing()
const toast = useToast()

const headingId = useId()
/** `true` for a new check, or the attempt that it corrects. */
const recording = ref<true | VerificationAttempt>()
const reconfirming = ref<PriorEvidence>()
const isRequiringReverification = ref(false)
const hasVerdict = computed(() => ['met', 'failed'].includes(props.criterion.state))
const confirmingId = ref<string>()
const rejectingId = ref<string>()

function toggle(attemptId: string, isSelected: boolean) {
  selected.value = isSelected
    ? [...selected.value, attemptId]
    : selected.value.filter((id) => id !== attemptId)
}

async function handleConfirm(attemptId: string) {
  confirmingId.value = attemptId
  try {
    await props.confirm([attemptId])
  } catch (error) {
    toast.add({
      title: 'Could not confirm the result',
      description: describeError(error, verificationErrorMessages),
      color: 'error',
    })
  } finally {
    confirmingId.value = undefined
  }
}
</script>

<template>
  <section :aria-labelledby="headingId" class="space-y-3 border-t border-default pt-3">
    <div class="flex flex-wrap items-start justify-between gap-2">
      <div class="min-w-0 space-y-1">
        <h4 :id="headingId" class="wrap-anywhere text-highlighted">
          {{ criterion.text }}
        </h4>
        <p class="flex flex-wrap items-center gap-2 text-sm text-muted">
          {{ criterion.mandatory ? 'Mandatory' : 'Optional' }}
          <VerificationBadge
            v-if="isConfirmed"
            :labels="criterionStates"
            :value="criterion.state"
          />
          <VerificationBadge
            v-if="failure?.status"
            :labels="regressionStatuses"
            :value="failure.status"
          />
        </p>
      </div>
      <div v-if="isConfirmed" class="flex flex-wrap gap-2">
        <UButton
          v-if="hasVerdict && canEdit('user_acceptance:update')"
          label="Require Reverification"
          icon="i-lucide-shield-question"
          color="neutral"
          variant="ghost"
          size="sm"
          @click="isRequiringReverification = true"
        />
        <UButton
          v-if="canEdit('user_acceptance:create')"
          label="Record check"
          icon="i-lucide-clipboard-check"
          color="neutral"
          variant="outline"
          size="sm"
          @click="recording = true"
        />
      </div>
    </div>

    <RegressionHistory v-if="failure" :history="failure" />

    <ul v-if="history.reverifications.length > 0" aria-label="Reverifications" class="space-y-1">
      <li
        v-for="reverification in history.reverifications"
        :key="reverification.id"
        class="text-sm wrap-anywhere"
      >
        Reverification required by {{ reverification.recordedBy.name }} on
        <NuxtTime :datetime="reverification.recordedAt" date-style="medium" time-style="short" />:
        <span class="whitespace-pre-wrap text-muted">{{ reverification.reason }}</span>
      </li>
    </ul>

    <ol v-if="history.attempts.length > 0" aria-label="Checks" class="space-y-2">
      <li
        v-for="(attempt, index) in history.attempts"
        :key="attempt.id"
        :aria-label="`Check ${index + 1}`"
        class="space-y-2 rounded-md bg-elevated/50 p-3"
      >
        <VerificationAttemptDetails :review-id="reviewId" :attempt="attempt">
          <UBadge v-if="attempt.isCurrent" label="Counts" color="info" variant="outline" />
          <UBadge v-if="attempt.isCorrected" label="Corrected" color="neutral" variant="outline" />
          <UBadge
            v-if="attempt.isEarlierWording"
            label="Earlier wording"
            color="neutral"
            variant="outline"
          />
        </VerificationAttemptDetails>
        <div v-if="isConfirmed" class="flex flex-wrap items-center gap-2">
          <template v-if="attempt.canConfirm && canEdit('user_acceptance:update')">
            <UCheckbox
              :model-value="selected.includes(attempt.id)"
              :aria-label="`Select check ${index + 1} of ${criterion.text}`"
              @update:model-value="(value) => toggle(attempt.id, value === true)"
            />
            <UButton
              label="Confirm result"
              icon="i-lucide-check"
              size="sm"
              :loading="confirmingId === attempt.id"
              @click="handleConfirm(attempt.id)"
            />
          </template>
          <UButton
            v-if="attempt.canReject && canEdit('user_acceptance:update')"
            label="Reject"
            icon="i-lucide-ban"
            color="neutral"
            variant="ghost"
            size="sm"
            @click="rejectingId = attempt.id"
          />
          <UButton
            v-if="canEdit('user_acceptance:create')"
            label="Correct"
            icon="i-lucide-pencil"
            color="neutral"
            variant="ghost"
            size="sm"
            @click="recording = attempt"
          />
        </div>
      </li>
    </ol>

    <div v-if="history.prior.length > 0" class="space-y-2">
      <p class="text-sm font-medium text-muted">Prior evidence</p>
      <ul aria-label="Prior evidence" class="space-y-2">
        <li
          v-for="evidence in history.prior"
          :key="evidence.attempt.id"
          class="space-y-2 rounded-md border border-dashed border-default p-3"
        >
          <p class="text-sm wrap-anywhere text-muted">From {{ evidence.reviewName }}</p>
          <VerificationAttemptDetails
            :review-id="evidence.attempt.reviewId"
            :attempt="evidence.attempt"
          />
          <UButton
            v-if="isConfirmed && evidence.canReconfirm && canEdit('user_acceptance:update')"
            label="Reconfirm"
            icon="i-lucide-rotate-ccw"
            size="sm"
            @click="reconfirming = evidence"
          />
        </li>
      </ul>
    </div>

    <VerificationAttemptModal
      v-if="recording"
      :open="true"
      :review-id="reviewId"
      :agreement-revision="agreementRevision"
      :requirement-id="requirementId"
      :criterion="criterion"
      :corrects="recording === true ? undefined : recording"
      @update:open="recording = undefined"
      @changed="emit('changed')"
    />
    <VerificationRejectModal
      v-if="rejectingId"
      :open="true"
      :review-id="reviewId"
      :attempt-ids="[rejectingId]"
      @update:open="rejectingId = undefined"
      @changed="emit('changed')"
    />
    <VerificationReverificationModal
      v-if="isRequiringReverification"
      v-model:open="isRequiringReverification"
      :review-id="reviewId"
      :agreement-revision="agreementRevision"
      :requirement-id="requirementId"
      :criterion="criterion"
      @changed="emit('changed')"
    />
    <VerificationReconfirmModal
      v-if="reconfirming"
      :open="true"
      :review-id="reviewId"
      :agreement-revision="agreementRevision"
      :requirement-id="requirementId"
      :criterion="criterion"
      :source="reconfirming"
      @update:open="reconfirming = undefined"
      @changed="emit('changed')"
    />
  </section>
</template>
