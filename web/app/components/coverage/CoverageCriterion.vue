<script setup lang="ts">
/** One agreed criterion: its confirmed coverage and what the agent proposes. */
const props = defineProps<{
  criterion: CoveredCriterion
  mayDecide: boolean
  isSaving: boolean
}>()
const emit = defineEmits<{ confirm: [entryId: string]; dismiss: [entryId: string] }>()

const state = computed(() => coverageStateOf(props.criterion.state))
</script>

<template>
  <li :aria-label="criterion.text" class="space-y-2 border-t border-default pt-3">
    <div class="flex flex-wrap items-start justify-between gap-2">
      <p class="min-w-0 flex-1 wrap-anywhere">
        {{ criterion.text }}
        <span class="text-sm text-muted">
          ({{ criterion.mandatory ? 'mandatory' : 'optional' }})
        </span>
      </p>
      <UBadge :label="state.label" :color="state.color" variant="subtle" />
    </div>
    <CoverageEntryDetails v-if="criterion.confirmed" :entry="criterion.confirmed" />
    <section
      v-if="criterion.proposal"
      aria-label="Proposal"
      class="space-y-2 rounded-md border border-dashed border-default p-3"
    >
      <p class="text-sm font-medium">
        Proposed: {{ coverageStateOf(criterion.proposal.coverage).label }}
      </p>
      <CoverageEntryDetails :entry="criterion.proposal" />
      <div v-if="mayDecide" class="flex flex-wrap gap-2">
        <UButton
          label="Confirm"
          size="sm"
          :disabled="isSaving"
          @click="emit('confirm', criterion.proposal.id)"
        />
        <UButton
          label="Dismiss"
          size="sm"
          color="neutral"
          variant="outline"
          :disabled="isSaving"
          @click="emit('dismiss', criterion.proposal.id)"
        />
      </div>
    </section>
  </li>
</template>
