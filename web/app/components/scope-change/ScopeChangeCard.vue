<script setup lang="ts">
/** One Scope Change: what it would do, and what was decided about it. */
const props = defineProps<{ reviewId: string; change: ScopeChange; number: number }>()
const emit = defineEmits<{ changed: [] }>()

const { canEdit } = useReviewEditing()
const { projectId } = useScopeChanges()

const isDeciding = ref(false)
const headingId = useId()
const status = computed(() => changeStatus(props.change))
const isPending = computed(() => props.change.status === 'pending')
</script>

<template>
  <article :aria-labelledby="headingId" class="space-y-3 rounded-md border border-default p-4">
    <header class="flex flex-wrap items-center justify-between gap-2">
      <h3 :id="headingId" class="font-semibold text-highlighted">Scope Change {{ number }}</h3>
      <UBadge :label="status.label" :color="status.color" variant="subtle" />
    </header>
    <p class="wrap-anywhere whitespace-pre-wrap">{{ change.reason }}</p>
    <dl class="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1 text-sm">
      <dt class="text-muted">Representative</dt>
      <dd class="wrap-anywhere">{{ change.representative }}</dd>
      <dt class="text-muted">Responsible</dt>
      <dd class="wrap-anywhere">{{ change.responsiblePeople.join(', ') }}</dd>
      <dt class="text-muted">Raised on</dt>
      <dd>{{ change.raisedOn }}</dd>
      <dt class="text-muted">Proposed by</dt>
      <dd class="wrap-anywhere">{{ change.proposedBy.name }}</dd>
      <dt class="text-muted">Against</dt>
      <dd>Revision {{ change.agreementRevision }}</dd>
    </dl>
    <ul :aria-label="`Differences of Scope Change ${number}`" class="space-y-2">
      <ScopeChangeDifference
        v-for="(difference, index) in change.changes"
        :key="index"
        :difference="difference"
      />
    </ul>
    <dl
      v-if="change.decision"
      class="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1 border-t border-default pt-3 text-sm"
    >
      <dt class="text-muted">Evidence</dt>
      <dd class="wrap-anywhere whitespace-pre-wrap">{{ change.decision.evidence }}</dd>
      <dt class="text-muted">Decided on</dt>
      <dd>{{ change.decision.decidedOn }}</dd>
      <dt class="text-muted">Entered by</dt>
      <dd class="wrap-anywhere">{{ change.decision.recordedBy.name }}</dd>
      <template v-if="change.decision.revision">
        <dt class="text-muted">Made</dt>
        <dd>Revision {{ change.decision.revision }}</dd>
      </template>
    </dl>
    <div v-if="isPending" class="flex flex-wrap gap-2">
      <UButton
        v-if="canEdit('user_acceptance:update')"
        label="Record decision"
        icon="i-lucide-gavel"
        @click="isDeciding = true"
      />
      <UButton
        v-if="canEdit('user_acceptance:create')"
        :to="{
          path: `${reviewLink(projectId, reviewId)}/changes/new`,
          query: { supersedes: change.id },
        }"
        label="Replace proposal"
        icon="i-lucide-replace"
        color="neutral"
        variant="outline"
      />
    </div>
    <ScopeChangeDecideModal
      v-if="isDeciding"
      v-model:open="isDeciding"
      :review-id="reviewId"
      :change="change"
      @changed="emit('changed')"
    />
  </article>
</template>
