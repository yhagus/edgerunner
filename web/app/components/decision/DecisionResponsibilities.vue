<script setup lang="ts">
/** Who does what for the review. Naming somebody gives them no access to the Project. */
const props = defineProps<{ review: AcceptanceReview; record: Decisions }>()
const emit = defineEmits<{ changed: [] }>()

const toast = useToast()
const { canEdit, askOwner, isReadOnly } = useReviewEditing()
const { revokeResponsibility } = useDecisions()

const headingId = useId()
const isAssigning = ref(false)
const deciding = shallowRef<ResponsibilityAssignment>()
const revoking = shallowRef<ResponsibilityAssignment>()
const canRecord = computed(
  () => props.review.status === 'confirmed' && canEdit('user_acceptance:create'),
)

function currentDecision({ currentDecisionId }: ResponsibilityAssignment) {
  return props.record.decisions.find(({ id }) => id === currentDecisionId)
}

async function handleRevoke() {
  if (!revoking.value) return
  await revokeResponsibility(props.review.id, revoking.value.id)
  emit('changed')
  toast.add({ title: 'Revoked the responsibility', color: 'success' })
}
</script>

<template>
  <section :aria-labelledby="headingId" class="space-y-3">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <h3 :id="headingId" class="font-semibold text-highlighted">Responsibilities</h3>
      <UButton
        v-if="canEdit('user_acceptance:assign')"
        label="Assign responsibility"
        icon="i-lucide-user-plus"
        color="neutral"
        variant="outline"
        size="sm"
        @click="isAssigning = true"
      />
    </div>
    <p class="text-sm text-muted">
      For people who take part outside Edgerunner. Naming them gives them no access to the Project.
    </p>
    <p v-if="!isReadOnly && !canEdit('user_acceptance:assign')" class="text-sm text-muted">
      {{ askOwner('assign responsibilities') }}
    </p>
    <p v-if="review.status !== 'confirmed'" class="text-sm text-muted">
      Confirm the Agreed Scope to record decisions.
    </p>
    <p v-if="record.assignments.length === 0" class="text-sm text-muted">
      Nobody has a responsibility yet.
    </p>
    <ul v-else aria-label="Responsibilities" class="space-y-2">
      <li
        v-for="assignment in record.assignments"
        :key="assignment.id"
        class="flex flex-wrap items-center justify-between gap-2 rounded-md border border-default p-3 text-sm"
      >
        <div class="min-w-0 space-y-1">
          <p class="font-medium wrap-anywhere text-highlighted">
            {{ assignment.participant }}
          </p>
          <p class="wrap-anywhere text-muted">
            {{ responsibilityLabel(assignment.responsibility) }},
            {{ areaLabel(assignment) }}
          </p>
          <p v-if="assignment.revokedBy" class="text-muted">
            Revoked by {{ assignment.revokedBy.name }}
          </p>
          <p v-else-if="!assignment.inScope" class="text-muted">The area is out of scope now</p>
          <VerificationBadge
            v-else-if="currentDecision(assignment)"
            :labels="decisionOutcomes"
            :value="currentDecision(assignment)?.outcome ?? ''"
          />
        </div>
        <div class="flex gap-2">
          <UButton
            v-if="canRecord && canDecide(assignment)"
            label="Record decision"
            :aria-label="`Record decision of ${assignment.participant}, ${areaLabel(assignment)}`"
            color="neutral"
            variant="outline"
            size="sm"
            @click="deciding = assignment"
          />
          <UButton
            v-if="canEdit('user_acceptance:assign') && !assignment.revokedAt"
            label="Revoke"
            :aria-label="`Revoke ${assignment.participant}, ${areaLabel(assignment)}`"
            color="error"
            variant="ghost"
            size="sm"
            @click="revoking = assignment"
          />
        </div>
      </li>
    </ul>

    <DecisionAssignModal
      v-if="isAssigning"
      v-model:open="isAssigning"
      :review="review"
      @changed="emit('changed')"
    />
    <DecisionRecordModal
      v-if="deciding"
      :open="true"
      :review-id="review.id"
      :agreement-revision="record.agreementRevision"
      :assignment="deciding"
      :supersedable="supersedableDecisions(record.prior, deciding)"
      @update:open="deciding = undefined"
      @changed="emit('changed')"
    />
    <ConfirmModal
      :open="revoking !== undefined"
      title="Revoke this responsibility?"
      description="It stays listed with its decisions, which stop counting."
      confirm-label="Revoke responsibility"
      :error-messages="decisionErrorMessages"
      :action="handleRevoke"
      @update:open="revoking = undefined"
    />
  </section>
</template>
