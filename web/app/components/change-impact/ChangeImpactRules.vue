<script setup lang="ts">
/** The check rules of a review and what they started. Revoked ones stay on record. */
const props = defineProps<{
  reviewId: string
  rules: CheckRule[]
  choices: RuleChoice[]
  mayAuthorize: boolean
  isSaving: boolean
}>()
const emit = defineEmits<{
  create: []
  run: [criterionIds: string[]]
  changed: []
}>()

const { can } = useProjectPermissions()
const { profile } = useSession()
const { projectId, revokeRule } = useChangeImpact()

const headingId = useId()
const revoking = ref<CheckRule>()

function criterionText(criterionId: string): string {
  return (
    props.choices.find((choice) => choice.criterionId === criterionId)?.text ??
    'A removed criterion'
  )
}

async function handleRevoke() {
  if (!revoking.value) return
  try {
    await revokeRule(props.reviewId, revoking.value.id)
  } finally {
    emit('changed')
  }
}
</script>

<template>
  <section :aria-labelledby="headingId" class="space-y-2">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <h3 :id="headingId" class="font-medium text-highlighted">Automatic check rules</h3>
      <UButton
        v-if="mayAuthorize"
        label="New check rule"
        icon="i-lucide-plus"
        color="neutral"
        variant="outline"
        size="sm"
        @click="emit('create')"
      />
    </div>
    <p class="text-sm text-muted">
      A rule lets its creator run the covering Test Specs of the listed criteria. Permissions are
      checked before each start.
    </p>
    <p v-if="rules.length === 0" class="text-sm text-muted">No automatic checks are authorized.</p>
    <ul v-else class="divide-y divide-default rounded-md border border-default">
      <li
        v-for="(rule, index) in rules"
        :key="rule.id"
        :aria-label="`Rule ${index + 1}`"
        class="space-y-2 p-3 text-sm"
      >
        <p class="flex flex-wrap items-center gap-2 wrap-anywhere">
          {{ rule.environmentName }} · by {{ rule.createdByName }} on
          <NuxtTime :datetime="rule.createdAt" date-style="medium" time-style="short" />
          <UBadge v-if="rule.revokedAt" label="Revoked" color="neutral" variant="outline" />
          <UBadge v-else label="Active" color="success" variant="outline" />
        </p>
        <ul aria-label="Authorized criteria" class="list-disc pl-5">
          <li v-for="criterion in rule.criteria" :key="criterion.criterionId" class="wrap-anywhere">
            {{ criterionText(criterion.criterionId) }}
            <span v-if="criterion.outdated" class="text-muted">(changed since, not covered)</span>
          </li>
        </ul>
        <ul v-if="rule.checks.length > 0" aria-label="Started by this rule">
          <li v-for="check in rule.checks" :key="check.testRunId">
            <ULink
              v-if="can('test_runs:read')"
              :to="testRunLink(projectId, check.testRunId)"
              class="underline"
            >
              Test Run
            </ULink>
            <span v-else>Test Run</span>
            of
            <NuxtTime :datetime="check.createdAt" date-style="medium" time-style="short" />
          </li>
        </ul>
        <div v-if="!rule.revokedAt" class="flex flex-wrap gap-2">
          <UButton
            v-if="
              mayAuthorize &&
              rule.createdById === profile?.id &&
              runnableCriterionIds(rule).length > 0
            "
            label="Run now"
            icon="i-lucide-play"
            size="sm"
            :disabled="isSaving"
            @click="emit('run', runnableCriterionIds(rule))"
          />
          <!-- A completed review still lets a rule be revoked. -->
          <UButton
            v-if="can('user_acceptance:update')"
            label="Revoke"
            icon="i-lucide-ban"
            color="neutral"
            variant="outline"
            size="sm"
            @click="revoking = rule"
          />
        </div>
      </li>
    </ul>
    <ConfirmModal
      v-if="revoking"
      :open="true"
      title="Revoke this check rule?"
      description="Nothing more starts under it. It stays on record with what it started."
      confirm-label="Revoke rule"
      :error-messages="checkRuleErrorMessages"
      :action="handleRevoke"
      @update:open="revoking = undefined"
    />
  </section>
</template>
