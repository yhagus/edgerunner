<script setup lang="ts">
import { describeError } from '~/api/api-error'

/**
 * What recent repository changes may affect, the risks beyond the agreement and
 * the rules under which checks start by themselves. None of it changes a result.
 */
const props = defineProps<{ review: AcceptanceReview }>()

const { canEdit } = useReviewEditing()
const { projectId, readImpact, dismissImpact, listRules, runChecks } = useChangeImpact()
const { dismissProposal } = useAcceptanceAssistance()

const {
  data: report,
  error,
  refresh,
} = useAsyncData(`change-impact-${projectId}-${props.review.id}`, () => readImpact(props.review.id))
const {
  data: rules,
  error: rulesError,
  refresh: refreshRules,
} = useAsyncData(`check-rules-${projectId}-${props.review.id}`, () => listRules(props.review.id))

const mayDecide = computed(() => canEdit('user_acceptance:update'))
const mayAuthorize = computed(() => mayDecide.value && canEdit('test_runs:create'))
const choices = computed(() => ruleChoices(props.review.scope.requirements))

const selected = ref<string[]>([])
function toggle(criterionId: string, isSelected: boolean) {
  selected.value = isSelected
    ? [...selected.value, criterionId]
    : selected.value.filter((id) => id !== criterionId)
}

/** The criteria that the dialog for a new rule starts with, while it is open. */
const authorizing = ref<string[]>()

const reload = () => Promise.all([refresh(), refreshRules()])

const problem = ref<string>()
const isSaving = ref(false)
const result = ref<AutomaticCheckResult>()

async function change(action: () => Promise<unknown>) {
  problem.value = undefined
  isSaving.value = true
  try {
    await action()
  } catch (failure) {
    problem.value = describeError(failure, checkRuleErrorMessages)
  } finally {
    // After a refusal too, to show what somebody else changed.
    await reload()
    isSaving.value = false
  }
}

function handleRun(criterionIds: string[]) {
  result.value = undefined
  return change(async () => {
    result.value = await runChecks(props.review.id, criterionIds)
  })
}
const handleDismiss = (id: string) => change(() => dismissImpact(props.review.id, id))
const handleDismissRisk = (id: string) => change(() => dismissProposal(props.review.id, id))
</script>

<template>
  <RequestError
    v-if="error && !report"
    title="The change impact could not load"
    :error="error"
    @retry="refresh()"
  />
  <p v-else-if="!report" role="status">Loading the change impact…</p>
  <div v-else class="space-y-6">
    <p class="text-sm text-muted">
      To assess recent changes, select this review in one of your Chat Threads. Suggestions are
      visible only to you and change no result. The compared commits are not proof of what was
      deployed.
    </p>
    <UAlert v-if="problem" role="alert" color="error" variant="subtle" :title="problem" />
    <ChangeImpactRunResult v-if="result" :result="result" :choices="choices" />

    <section aria-label="Possibly affected" class="space-y-3">
      <h3 class="font-medium text-highlighted">Possibly affected</h3>
      <p v-if="report.impacts.length === 0" class="text-sm text-muted">
        No changes were suggested to affect this review.
      </p>
      <div v-if="mayDecide && report.impacts.length > 0" class="flex flex-wrap gap-2">
        <UButton
          :label="`Run selected checks (${selected.length})`"
          icon="i-lucide-play"
          :disabled="selected.length === 0"
          :loading="isSaving"
          @click="handleRun(selected)"
        />
        <UButton
          v-if="mayAuthorize"
          label="Authorize automatic checks"
          icon="i-lucide-shield-check"
          color="neutral"
          variant="outline"
          :disabled="selected.length === 0"
          @click="authorizing = selected"
        />
      </div>
      <ChangeImpactCard
        v-for="impact in report.impacts"
        :key="impact.id"
        :review="review"
        :impact="impact"
        :selected="selected.includes(impact.criterionId)"
        :is-saving="isSaving"
        @select="(isSelected) => toggle(impact.criterionId, isSelected)"
        @dismiss="handleDismiss(impact.id)"
        @changed="refresh()"
      />
    </section>

    <CoverageRisks
      :review-id="review.id"
      :risks="report.outOfScope"
      :may-decide="mayDecide"
      :is-saving="isSaving"
      @dismiss="handleDismissRisk"
    />

    <RequestError
      v-if="rulesError && !rules"
      title="The check rules could not load"
      :error="rulesError"
      @retry="refreshRules()"
    />
    <p v-else-if="!rules" role="status">Loading the check rules…</p>
    <ChangeImpactRules
      v-else
      :review-id="review.id"
      :rules="rules.rules"
      :choices="choices"
      :may-authorize="mayAuthorize"
      :is-saving="isSaving"
      @create="authorizing = []"
      @run="handleRun"
      @changed="reload()"
    />

    <ChangeImpactRuleModal
      v-if="authorizing"
      :open="true"
      :review-id="review.id"
      :choices="choices"
      :preselected="authorizing"
      @update:open="authorizing = undefined"
      @changed="reload()"
    />
  </div>
</template>
