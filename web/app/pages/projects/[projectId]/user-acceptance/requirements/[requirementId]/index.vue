<script setup lang="ts">
/** One Business Requirement with its Acceptance Criteria. */
definePageMeta({ permission: 'user_acceptance:read' })

const requirementId = String(useRoute().params.requirementId)
const { can } = useProjectPermissions()
const { projectId, readRequirement } = useBusinessRequirements()

const {
  data: requirement,
  error,
  refresh,
} = useAsyncData(`business-requirement-${projectId}-${requirementId}`, () =>
  readRequirement(requirementId),
)
</script>

<template>
  <div class="max-w-3xl space-y-6">
    <UButton
      :to="requirementsLink(projectId)"
      label="All requirements"
      icon="i-lucide-arrow-left"
      color="neutral"
      variant="link"
      class="-ml-2.5"
    />

    <RequestError
      v-if="error"
      title="The Business Requirement could not load"
      :error="error"
      @retry="refresh()"
    />
    <div
      v-else-if="!requirement"
      role="status"
      aria-label="Loading the Business Requirement"
      class="space-y-3"
    >
      <USkeleton class="h-10 w-full max-w-lg" />
      <USkeleton class="h-64 w-full" />
    </div>
    <template v-else>
      <header class="flex flex-wrap items-start justify-between gap-3">
        <div class="min-w-0 space-y-1">
          <p class="font-mono text-sm wrap-anywhere text-muted">{{ requirement.reference }}</p>
          <h2 class="text-lg font-semibold wrap-anywhere text-highlighted">
            {{ requirement.title }}
          </h2>
          <p class="flex flex-wrap items-center gap-2 text-sm text-muted">
            <BusinessRequirementPriority :priority="requirement.priority" />
            <span class="wrap-anywhere">{{ requirement.businessAreaName }}</span>
          </p>
          <BusinessRequirementOrigin :source="requirement.source" :basis="requirement.basis" />
        </div>
        <UButton
          v-if="can('user_acceptance:update')"
          :to="`${requirementLink(projectId, requirement.id)}/edit`"
          label="Edit"
          icon="i-lucide-pencil"
          color="neutral"
          variant="outline"
        />
      </header>
      <p v-if="requirement.description" class="wrap-anywhere whitespace-pre-wrap">
        {{ requirement.description }}
      </p>
      <BusinessRequirementCriteria :criteria="requirement.criteria" />
    </template>
  </div>
</template>
