<script setup lang="ts">
/**
 * What the agent works on in this Chat Thread, and the guided actions on it.
 * Only the creator of the thread sees it.
 */
const props = defineProps<{ threadId: string; isBusy: boolean }>()

const { can } = useProjectPermissions()
const { projectId, readFocus } = useAcceptanceAssistance()
const prompt = useChatPrompt(props.threadId)

const maySelect = computed(() => can('user_acceptance:read') && can('chat_threads:update'))
const {
  data: view,
  error,
  refresh,
} = useAsyncData(`acceptance-focus-${projectId}-${props.threadId}`, async () =>
  maySelect.value ? readFocus(props.threadId) : undefined,
)
const focus = computed(() => view.value?.focus)

const { readReview } = useAcceptanceReviews()
// A completed review takes no more checks or coverage.
const {
  data: focusedReview,
  error: focusedReviewError,
  refresh: reloadFocusedReview,
} = useAsyncData(
  `acceptance-focus-review-${projectId}-${props.threadId}`,
  async () => (focus.value ? readReview(focus.value.reviewId) : undefined),
  { watch: [focus] },
)
const isCompleted = computed(() => Boolean(focusedReview.value?.completedAt))

// The agreement may have changed while the agent worked.
watch(
  () => props.isBusy,
  (isBusy) => !isBusy && void refresh(),
)

const isSelecting = ref(false)
const checking = ref<CheckMode>()

/**
 * Each puts its request into the prompt, for the user to complete and send. A
 * check first asks which criteria the agent may check.
 */
const guidedActions = computed(() =>
  // An unread review may be completed.
  focusedReview.value &&
  !isCompleted.value &&
  can('chat_threads:prompt') &&
  can('user_acceptance:create')
    ? [
        {
          label: 'Assess coverage',
          icon: 'i-lucide-list-checks',
          run: () => addRequest(assessCoverageRequest),
        },
        {
          label: 'Assess recent changes',
          icon: 'i-lucide-git-compare',
          run: () => addRequest(assessChangesRequest),
        },
        ...(['outstanding', 'issues'] as const).map((mode) => ({
          label: checkModes[mode].label,
          icon: checkModes[mode].icon,
          run: () => (checking.value = mode),
        })),
      ]
    : [],
)

/** A report may also be prepared of a completed review, which takes no checks. */
const preparing = ref<ReportType>()
const preparedReport = ref<AcceptanceReport>()
const canPrepare = computed(
  () => focusedReview.value?.status === 'confirmed' && can('user_acceptance:create'),
)

function handlePrepared(report: AcceptanceReport) {
  preparing.value = undefined
  preparedReport.value = report
  if (can('chat_threads:prompt')) addRequest(explainReportRequest(report))
}

function handleAuthorized(mode: CheckMode) {
  addRequest(checkModes[mode].request)
  void refresh()
}

function addRequest(request: string) {
  prompt.value = withGuidedRequest(prompt.value, request)
}
</script>

<template>
  <!-- On a phone it gives its height to the conversation while the agent works. -->
  <section
    v-if="maySelect"
    aria-label="Acceptance focus"
    class="mx-auto w-full max-w-3xl shrink-0 space-y-2"
    :class="{ 'max-sm:hidden': isBusy }"
  >
    <RequestError
      v-if="error"
      title="The acceptance focus could not load"
      :error="error"
      @retry="refresh()"
    />
    <!-- One row on a phone, to leave the height to the conversation. -->
    <div
      v-else-if="view"
      class="flex items-center gap-2 *:shrink-0 max-sm:overflow-x-auto sm:flex-wrap"
    >
      <UButton
        :label="focus ? focus.reviewName : 'Select Acceptance Review'"
        :aria-label="focus ? `Change acceptance focus, ${focus.reviewName}` : undefined"
        icon="i-lucide-target"
        color="neutral"
        variant="outline"
        size="sm"
        class="max-w-full"
        @click="isSelecting = true"
      />
      <template v-if="focus">
        <p class="min-w-0 text-xs text-muted max-sm:whitespace-nowrap sm:wrap-anywhere">
          Revision {{ focus.agreementRevision }} ·
          {{ focus.businessAreaName || 'All Business Areas' }}
          <template v-if="focus.testingFocus">· {{ focus.testingFocus }}</template>
        </p>
        <UButton
          v-for="action in guidedActions"
          :key="action.label"
          :label="action.label"
          :icon="action.icon"
          color="neutral"
          variant="soft"
          size="sm"
          @click="action.run()"
        />
        <template v-if="canPrepare">
          <UButton
            v-for="(entry, type) in reportTypes"
            :key="type"
            :label="`Prepare ${entry.label}`"
            icon="i-lucide-file-plus"
            color="neutral"
            variant="soft"
            size="sm"
            @click="preparing = type"
          />
        </template>
        <UButton
          :to="coverageLink(projectId, focus.reviewId)"
          label="Coverage"
          color="neutral"
          variant="link"
          size="sm"
        />
      </template>
    </div>
    <RequestError
      v-if="focusedReviewError"
      title="The focused review could not load"
      :error="focusedReviewError"
      @retry="reloadFocusedReview()"
    />
    <UAlert
      v-if="focus && !focus.businessAreaInScope"
      role="alert"
      color="warning"
      variant="subtle"
      :title="`${focus.businessAreaName} is no longer in the Agreed Scope`"
      description="Select another Business Area."
    />

    <p v-if="preparedReport" role="status" class="text-xs text-muted">
      Prepared a private draft.
      <ULink :to="reportLink(projectId, preparedReport.id)" class="underline">
        Open {{ preparedReport.title }}
      </ULink>
    </p>
    <p v-if="isCompleted" class="text-xs text-muted">
      This review is completed. Select a Follow-up Review to check again.
    </p>
    <p v-if="focus && focus.checkCriterionIds.length > 0" class="text-xs text-muted">
      Criteria the agent may check: {{ focus.checkCriterionIds.length }}
    </p>
    <UAlert
      v-if="focus && focus.outdatedCheckCriterionIds.length > 0"
      role="alert"
      color="warning"
      variant="subtle"
      :title="`Authorized criteria changed since: ${focus.outdatedCheckCriterionIds.length}`"
      description="The agent may not check them until you authorize the new wording."
    />

    <UModal
      v-if="preparing && focus"
      :open="true"
      :title="`Prepare ${reportTypeLabel(preparing)}`"
      :description="`A private draft of ${focus.reviewName} from what was recorded.`"
      @update:open="preparing = undefined"
    >
      <template #body>
        <AcceptanceReportPrepareForm
          :review-id="focus.reviewId"
          :type="preparing"
          is-review-fixed
          @prepared="handlePrepared"
        />
      </template>
    </UModal>
    <ChatCheckPlanModal
      v-if="checking && focus"
      :open="true"
      :thread-id="threadId"
      :focus="focus"
      :mode="checking"
      @update:open="checking = undefined"
      @authorized="handleAuthorized"
    />
    <ChatAcceptanceFocusModal
      v-if="isSelecting"
      v-model:open="isSelecting"
      :thread-id="threadId"
      :focus="focus ?? undefined"
      @changed="refresh()"
    />
  </section>
</template>
