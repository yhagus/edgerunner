<script setup lang="ts">
/** Every occurrence of the failures of one criterion, with its evidence. */
defineProps<{ history: FailureHistory }>()
</script>

<template>
  <UCollapsible class="space-y-2">
    <UButton
      :label="`Failure history (${history.failures.length})`"
      :aria-label="`Failure history of ${history.reference}: ${history.criterionText}`"
      trailing-icon="i-lucide-chevron-down"
      color="neutral"
      variant="link"
      class="p-0"
    />
    <template #content>
      <ol :aria-label="`Occurrences of ${history.reference}`" class="space-y-2">
        <li
          v-for="(episode, index) in history.failures"
          :key="episode.failed[0]?.attempt.id ?? index"
          :aria-label="`Occurrence ${index + 1}`"
          class="space-y-3 rounded-md border border-default p-3 text-sm"
        >
          <p class="flex flex-wrap items-center gap-2">
            <span class="font-medium text-highlighted">Occurrence {{ index + 1 }}</span>
            <VerificationBadge :labels="failureKinds" :value="episode.kind" />
          </p>
          <RegressionEvidence
            v-if="episode.priorSuccess"
            label="Last worked"
            :record="episode.priorSuccess"
          />
          <RegressionEvidence
            v-for="record in episode.failed"
            :key="record.attempt.id"
            label="Failed"
            :record="record"
          />
          <RegressionEvidence
            v-if="episode.recovery"
            label="Recovered"
            :record="episode.recovery"
          />
          <p v-else class="text-muted">No recovery is confirmed.</p>
        </li>
      </ol>
    </template>
  </UCollapsible>
</template>
