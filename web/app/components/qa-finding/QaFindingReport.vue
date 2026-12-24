<script setup lang="ts">
/** What a QA Finding says. Users, the agent and product code wrote it, so it is shown as plain text. */
defineProps<{ finding: Pick<QaFinding, 'description' | 'steps'> }>()

const descriptionId = useId()
const stepsId = useId()
</script>

<template>
  <p v-if="!finding.description && finding.steps.length === 0" class="text-sm text-muted">
    Nobody has described this QA Finding yet.
  </p>
  <template v-else>
    <section v-if="finding.description" :aria-labelledby="descriptionId" class="space-y-2">
      <h3 :id="descriptionId" class="text-sm font-medium text-highlighted">Description</h3>
      <p class="max-w-prose text-sm wrap-anywhere whitespace-pre-wrap">{{ finding.description }}</p>
    </section>
    <section v-if="finding.steps.length > 0" :aria-labelledby="stepsId" class="space-y-2">
      <h3 :id="stepsId" class="text-sm font-medium text-highlighted">Steps to reproduce</h3>
      <ol :aria-labelledby="stepsId" class="max-w-prose list-decimal space-y-2 ps-6 text-sm">
        <li
          v-for="(step, index) in finding.steps"
          :key="index"
          class="wrap-anywhere whitespace-pre-wrap marker:text-muted"
        >
          {{ step }}
        </li>
      </ol>
    </section>
  </template>
</template>
