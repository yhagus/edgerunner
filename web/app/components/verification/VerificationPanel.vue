<script setup lang="ts">
/**
 * Delivery, checks and outcomes of one review. A draft shows only the prior
 * evidence for what it has in scope.
 */
const props = defineProps<{ reviewId: string; isConfirmed: boolean }>()

const { canEdit } = useReviewEditing()
const toast = useToast()
const { projectId, readVerification, confirmAttempts } = useVerification()

const {
  data: verification,
  error,
  refresh,
} = useAsyncData(`verification-${projectId}-${props.reviewId}`, () =>
  readVerification(props.reviewId),
)

const canConfirm = computed(() => canEdit('user_acceptance:update'))
const selected = ref<string[]>([])
const isConfirmingSelected = ref(false)
const isRejectingSelected = ref(false)
const confirmableIds = computed(() => {
  const current = verification.value
  if (!current) return []
  return current.requirements.flatMap(({ requirementId, criteria }) =>
    criteria.flatMap((criterion) =>
      criterionHistory(current, requirementId, criterion)
        .attempts.filter((attempt) => attempt.canConfirm)
        .map(({ id }) => id),
    ),
  )
})
const outsideScope = computed(() =>
  verification.value ? attemptsOutsideScope(verification.value) : [],
)

/** Reads again, and keeps only what can still be decided selected. */
async function reload() {
  await refresh()
  selected.value = selected.value.filter((id) => confirmableIds.value.includes(id))
}

async function confirm(attemptIds: string[]) {
  if (!verification.value) return
  const { agreementRevision } = verification.value
  try {
    await confirmAttempts(props.reviewId, { agreementRevision, attemptIds })
  } finally {
    // After a refusal too, to show what somebody else changed or confirmed.
    await reload()
  }
  toast.add({ title: 'Confirmed the results', color: 'success' })
}
</script>

<template>
  <RequestError
    v-if="error && !verification"
    title="The verification could not load"
    :error="error"
    @retry="refresh()"
  />
  <p v-else-if="!verification" role="status">Loading the verification…</p>
  <div v-else class="space-y-6">
    <p v-if="!isConfirmed" class="text-sm text-muted">
      Confirm the Agreed Scope to record delivery and checks. Earlier evidence does not count until
      QA reconfirms it.
    </p>
    <div v-if="selected.length > 0" class="flex flex-wrap justify-end gap-2">
      <UButton
        :label="`Reject selected (${selected.length})`"
        icon="i-lucide-ban"
        color="neutral"
        variant="outline"
        @click="isRejectingSelected = true"
      />
      <UButton
        :label="`Confirm selected (${selected.length})`"
        icon="i-lucide-check-check"
        @click="isConfirmingSelected = true"
      />
    </div>
    <p v-if="verification.requirements.length === 0" class="text-sm text-muted">
      No requirements are in scope.
    </p>
    <VerificationRequirementCard
      v-for="requirement in verification.requirements"
      :key="requirement.requirementId"
      v-model:selected="selected"
      :review-id="reviewId"
      :is-confirmed="isConfirmed"
      :requirement="requirement"
      :verification="verification"
      :confirm="confirm"
      @changed="reload()"
    />
    <section v-if="outsideScope.length > 0" class="space-y-2">
      <h3 class="font-medium text-highlighted">Earlier checks outside the current scope</h3>
      <ul class="space-y-2">
        <li v-for="attempt in outsideScope" :key="attempt.id">
          <p class="wrap-anywhere text-muted">{{ attempt.criterionText }}</p>
          <VerificationAttemptDetails :review-id="reviewId" :attempt="attempt" />
        </li>
      </ul>
    </section>
    <VerificationRejectModal
      v-if="isRejectingSelected"
      v-model:open="isRejectingSelected"
      :review-id="reviewId"
      :attempt-ids="selected"
      @changed="reload()"
    />
    <ConfirmModal
      v-if="canConfirm"
      v-model:open="isConfirmingSelected"
      title="Confirm the selected results?"
      description="They become QA's official results. A mistake can only be corrected by a further check."
      confirm-label="Confirm results"
      confirm-color="primary"
      :error-messages="verificationErrorMessages"
      :action="() => confirm(selected)"
    />
  </div>
</template>
