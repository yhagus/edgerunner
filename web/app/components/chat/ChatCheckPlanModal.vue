<script setup lang="ts">
import { describeError } from '~/api/api-error'

/**
 * Shows what is left to check for the delivery, and authorizes the agent of the
 * thread to check the criteria that QA selects.
 */
const props = defineProps<{ threadId: string; focus: AcceptanceFocus; mode: CheckMode }>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ authorized: [mode: CheckMode] }>()

const { projectId, readCheckPlan, saveFocus } = useAcceptanceAssistance()

const {
  data: plan,
  error,
  refresh,
} = useAsyncData(`check-plan-${projectId}-${props.threadId}-${props.mode}`, () =>
  readCheckPlan(props.focus.reviewId, props.mode, props.focus.businessAreaId),
)
const delivery = computed(() => {
  if (!plan.value) return ''
  const { reviewName, releaseVersion, phase, agreementRevision } = plan.value
  return [
    `Delivery under evaluation: ${reviewName}`,
    releaseVersion && `Version ${releaseVersion}`,
    phase,
    `Revision ${agreementRevision}`,
  ]
    .filter(Boolean)
    .join(' · ')
})
const selected = ref<string[]>([])
watch(
  plan,
  (read) => {
    selected.value = (read?.checks ?? [])
      .slice(0, maxCheckCriteria)
      .map(({ criterionId }) => criterionId)
  },
  { immediate: true },
)

function toggle(criterionId: string, isSelected: boolean) {
  selected.value = isSelected
    ? [...selected.value, criterionId]
    : selected.value.filter((id) => id !== criterionId)
}

const problem = ref<string>()
const isSaving = ref(false)

async function handleAuthorize() {
  problem.value = undefined
  isSaving.value = true
  try {
    await saveFocus(props.threadId, {
      reviewId: props.focus.reviewId,
      businessAreaId: props.focus.businessAreaId,
      testingFocus: props.focus.testingFocus,
      checkCriterionIds: selected.value,
    })
    emit('authorized', props.mode)
    open.value = false
  } catch (failure) {
    problem.value = describeError(failure, coverageErrorMessages)
  } finally {
    isSaving.value = false
  }
}
</script>

<template>
  <UModal
    v-model:open="open"
    :title="checkModes[mode].label"
    description="The agent may propose results only for the criteria that you select here. You confirm or reject each one."
  >
    <template #body>
      <div class="space-y-4">
        <UAlert v-if="problem" role="alert" color="error" variant="subtle" :title="problem" />
        <RequestError
          v-if="error"
          title="The checks could not load"
          :error="error"
          @retry="refresh()"
        />
        <p v-else-if="!plan" role="status">Loading the checks…</p>
        <template v-else>
          <p class="text-sm wrap-anywhere text-muted">{{ delivery }}</p>
          <p v-if="plan.checks.length === 0" class="text-sm">{{ checkModes[mode].empty }}</p>
          <ul v-else aria-label="Checks to run" class="space-y-3">
            <li
              v-for="check in plan.checks"
              :key="check.criterionId"
              :aria-label="check.text"
              class="space-y-1 text-sm"
            >
              <UCheckbox
                :model-value="selected.includes(check.criterionId)"
                :label="check.text"
                class="wrap-anywhere"
                @update:model-value="(value) => toggle(check.criterionId, value === true)"
              />
              <p class="flex flex-wrap items-center gap-2 pl-6 text-muted">
                <span class="wrap-anywhere">{{ check.reference }} {{ check.title }}</span>
                <BusinessRequirementPriority :priority="check.priority" />
                <VerificationBadge :labels="criterionStates" :value="check.state" />
                <span>{{ deliveryStatusLabel(check.deliveryStatus) }}</span>
                <span>Coverage: {{ coverageStateOf(check.coverage).label }}</span>
              </p>
              <p v-if="check.assets.length > 0" class="pl-6 wrap-anywhere text-muted">
                Relevant checks: {{ check.assets.join(', ') }}
              </p>
              <p v-if="check.pendingProposals > 0" class="pl-6 text-muted">
                Results waiting for QA: {{ check.pendingProposals }}
              </p>
            </li>
          </ul>
          <UButton
            label="Authorize these checks"
            :loading="isSaving"
            :disabled="selected.length === 0 || selected.length > maxCheckCriteria"
            @click="handleAuthorize"
          />
        </template>
      </div>
    </template>
  </UModal>
</template>
