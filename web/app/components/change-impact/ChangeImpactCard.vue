<script setup lang="ts">
/** One suggestion: what changed, the evidence it may undo and what QA can do. */
const props = defineProps<{
  review: AcceptanceReview
  impact: ChangeImpact
  selected: boolean
  isSaving: boolean
}>()
const emit = defineEmits<{
  select: [isSelected: boolean]
  dismiss: []
  changed: []
}>()

const { can } = useProjectPermissions()
const { canEdit } = useReviewEditing()
const projectId = useProject().value.id

const headingId = useId()
const isRequiringReverification = ref(false)
const hasVerdict = computed(() => ['met', 'failed'].includes(props.impact.state))
</script>

<template>
  <article :aria-labelledby="headingId" class="space-y-3 rounded-md border border-default p-4">
    <header class="space-y-1">
      <p class="font-mono text-sm wrap-anywhere text-muted">
        {{ impact.reference }}
      </p>
      <h4 :id="headingId" class="font-semibold wrap-anywhere text-highlighted">
        {{ impact.title }}
      </h4>
      <UCheckbox
        v-if="canEdit('user_acceptance:update') && !impact.outdated"
        :model-value="selected"
        :label="impact.criterionText"
        class="wrap-anywhere"
        @update:model-value="(value) => emit('select', value === true)"
      />
      <p v-else class="wrap-anywhere">{{ impact.criterionText }}</p>
      <div class="flex flex-wrap items-center gap-2 text-sm">
        <BusinessRequirementPriority :priority="impact.priority" />
        <VerificationBadge :labels="criterionStates" :value="impact.state" />
        <UBadge v-if="impact.authorized" label="Authorized" color="info" variant="outline" />
        <UBadge
          v-if="impact.outdated"
          label="Wording changed since"
          color="warning"
          variant="outline"
        />
      </div>
    </header>

    <p class="text-sm wrap-anywhere whitespace-pre-wrap">{{ impact.reason }}</p>

    <ul aria-label="Repository changes" class="space-y-1 text-sm">
      <li v-for="repository in impact.changes" :key="repository.repositoryId">
        <p class="wrap-anywhere">
          {{ repository.repositoryName }}:
          <span class="font-mono">
            {{ shortSha(repository.baseCommit) }} to
            {{ shortSha(repository.headCommit) }}
          </span>
        </p>
        <p class="font-mono wrap-anywhere text-muted">
          {{ repository.files.join(', ') }}
        </p>
      </li>
    </ul>

    <div class="space-y-1 text-sm">
      <p v-if="!impact.prior" class="text-muted">Never confirmed.</p>
      <template v-else>
        <p class="wrap-anywhere">
          Last confirmed:
          <VerificationBadge :labels="attemptResults" :value="impact.prior.result" />
          on {{ impact.prior.observedOn }}
          <template v-if="impact.prior.reviewName">in {{ impact.prior.reviewName }}</template>
        </p>
        <ul aria-label="Earlier Test Runs">
          <li v-for="run in impact.prior.testRuns" :key="run.testRunId" class="wrap-anywhere">
            <ULink
              v-if="can('test_runs:read')"
              :to="testRunLink(projectId, run.testRunId)"
              class="underline"
            >
              Test Run
            </ULink>
            <span v-else>Test Run</span>
            <span v-for="commit in run.commits" :key="commit.repositoryName" class="text-muted">
              · {{ commit.repositoryName }} {{ commit.ref }}
              {{ shortSha(commit.commit) }}
            </span>
          </li>
        </ul>
      </template>
      <p v-if="impact.testSpecs.length > 0" class="wrap-anywhere text-muted">
        Test Specs: {{ impact.testSpecs.join(', ') }}
      </p>
    </div>

    <div class="flex flex-wrap items-center gap-2">
      <UButton
        v-if="hasVerdict && !impact.outdated && canEdit('user_acceptance:update')"
        label="Require Reverification"
        icon="i-lucide-shield-question"
        color="neutral"
        variant="outline"
        size="sm"
        @click="isRequiringReverification = true"
      />
      <UButton
        :to="`${reviewLink(projectId, review.id)}?tab=verification`"
        label="Open verification"
        color="neutral"
        variant="link"
        size="sm"
      />
      <UButton
        v-if="canEdit('user_acceptance:update')"
        label="Dismiss"
        color="neutral"
        variant="ghost"
        size="sm"
        :disabled="isSaving"
        @click="emit('dismiss')"
      />
    </div>

    <VerificationReverificationModal
      v-if="isRequiringReverification"
      v-model:open="isRequiringReverification"
      :review-id="review.id"
      :agreement-revision="review.agreementRevision"
      :requirement-id="impact.requirementId"
      :criterion="{
        criterionId: impact.criterionId,
        text: impact.criterionText,
      }"
      @changed="emit('changed')"
    />
  </article>
</template>
