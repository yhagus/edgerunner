<script setup lang="ts">
/** The Acceptance Criteria of a Business Requirement, marking the mandatory ones. */
defineProps<{ criteria: AcceptanceCriterion[] }>()

const headingId = useId()
</script>

<template>
  <section class="space-y-2">
    <h3 :id="headingId" class="font-medium text-highlighted">Acceptance Criteria</h3>
    <p v-if="criteria.length === 0" class="text-sm text-muted">None recorded yet.</p>
    <ol
      v-else
      :aria-labelledby="headingId"
      class="divide-y divide-default rounded-md border border-default"
    >
      <li v-for="criterion in criteria" :key="criterion.id" class="flex items-start gap-3 p-3">
        <span class="min-w-0 flex-1 wrap-anywhere whitespace-pre-wrap">{{ criterion.text }}</span>
        <UBadge
          :label="criterion.mandatory ? 'Mandatory' : 'Optional'"
          :color="criterion.mandatory ? 'primary' : 'neutral'"
          variant="subtle"
        />
      </li>
    </ol>
  </section>
</template>
