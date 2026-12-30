<script setup lang="ts">
import { describeError } from '~/api/api-error'

/**
 * Which checks cover each agreed criterion, the proposals of the current user
 * and the risks the agent suggested to them beyond the agreement.
 */
const props = defineProps<{ reviewId: string }>()

const { canEdit } = useReviewEditing()
const { projectId, readCoverage, confirmCoverage, dismissProposal } = useAcceptanceAssistance()

const {
  data: coverage,
  error,
  refresh,
} = useAsyncData(`coverage-${projectId}-${props.reviewId}`, () => readCoverage(props.reviewId))

const mayDecide = computed(() => canEdit('user_acceptance:update'))
const proposalIds = computed(() => confirmableProposalIds(coverage.value?.requirements ?? []))

const problem = ref<string>()
const isSaving = ref(false)

async function change(action: () => Promise<unknown>) {
  problem.value = undefined
  isSaving.value = true
  try {
    await action()
  } catch (failure) {
    problem.value = describeError(failure, coverageErrorMessages)
  } finally {
    // After a refusal too, to show what somebody else changed or confirmed.
    await refresh()
    isSaving.value = false
  }
}

const handleConfirm = (ids: string[]) => change(() => confirmCoverage(props.reviewId, ids))
const handleDismiss = (id: string) => change(() => dismissProposal(props.reviewId, id))
</script>

<template>
  <RequestError
    v-if="error && !coverage"
    title="The coverage could not load"
    :error="error"
    @retry="refresh()"
  />
  <p v-else-if="!coverage" role="status">Loading the coverage…</p>
  <div v-else class="space-y-6">
    <p class="text-sm text-muted">
      To assess coverage, select this review in one of your Chat Threads. Proposals are visible only
      to you until you confirm them. Coverage records no results.
    </p>
    <UAlert v-if="problem" role="alert" color="error" variant="subtle" :title="problem" />
    <UButton
      v-if="mayDecide && proposalIds.length > 1"
      :label="`Confirm all ${proposalIds.length} proposals`"
      icon="i-lucide-check-check"
      :loading="isSaving"
      @click="handleConfirm(proposalIds)"
    />
    <p v-if="coverage.requirements.length === 0" class="text-sm text-muted">
      No requirements are in scope.
    </p>
    <article
      v-for="requirement in coverage.requirements"
      :key="requirement.requirementId"
      :aria-label="requirement.reference"
      class="space-y-3 rounded-md border border-default p-4"
    >
      <header class="space-y-1">
        <p class="font-mono text-sm wrap-anywhere text-muted">{{ requirement.reference }}</p>
        <h3 class="font-semibold wrap-anywhere text-highlighted">{{ requirement.title }}</h3>
        <p class="text-sm wrap-anywhere text-muted">{{ requirement.businessAreaName }}</p>
      </header>
      <ul class="space-y-3">
        <CoverageCriterion
          v-for="criterion in requirement.criteria"
          :key="criterion.criterionId"
          :criterion="criterion"
          :may-decide="mayDecide"
          :is-saving="isSaving"
          @confirm="(id) => handleConfirm([id])"
          @dismiss="handleDismiss"
        />
      </ul>
    </article>
    <CoverageRisks
      :review-id="reviewId"
      :risks="coverage.risks"
      :may-decide="mayDecide"
      :is-saving="isSaving"
      @dismiss="handleDismiss"
    />
  </div>
</template>
