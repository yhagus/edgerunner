<script setup lang="ts">
/** Shows what a scope of a review checks and what it leaves out. */
defineProps<{ scope: AcceptanceScope }>()

const exclusionsHeadingId = useId()
</script>

<template>
  <div class="space-y-6">
    <p v-if="scope.requirements.length === 0" class="text-sm text-muted">
      No requirements are in scope yet.
    </p>
    <article
      v-for="requirement in scope.requirements"
      :key="requirement.requirementId"
      :aria-label="requirement.reference"
      class="space-y-3 rounded-md border border-default p-4"
    >
      <header class="space-y-1">
        <p class="font-mono text-sm wrap-anywhere text-muted">{{ requirement.reference }}</p>
        <h3 class="font-semibold wrap-anywhere text-highlighted">{{ requirement.title }}</h3>
        <p class="flex flex-wrap items-center gap-2 text-sm text-muted">
          <BusinessRequirementPriority :priority="requirement.priority" />
          <span class="wrap-anywhere">{{ requirement.businessAreaName }}</span>
        </p>
        <BusinessRequirementOrigin :source="requirement.source" :basis="requirement.basis" />
      </header>
      <p v-if="requirement.description" class="wrap-anywhere whitespace-pre-wrap">
        {{ requirement.description }}
      </p>
      <BusinessRequirementCriteria :criteria="requirement.criteria" />
    </article>

    <section class="space-y-2">
      <h3 :id="exclusionsHeadingId" class="font-medium text-highlighted">Exclusions</h3>
      <p v-if="scope.exclusions.length === 0" class="text-sm text-muted">Nothing is left out.</p>
      <ul
        v-else
        :aria-labelledby="exclusionsHeadingId"
        class="divide-y divide-default rounded-md border border-default"
      >
        <li v-for="(exclusion, index) in scope.exclusions" :key="index" class="flex gap-3 p-3">
          <span v-if="exclusion.reference" class="font-mono text-muted">
            {{ exclusion.reference }}
          </span>
          <span class="min-w-0 flex-1 wrap-anywhere whitespace-pre-wrap">
            {{ exclusion.description }}
          </span>
        </li>
      </ul>
    </section>
  </div>
</template>
