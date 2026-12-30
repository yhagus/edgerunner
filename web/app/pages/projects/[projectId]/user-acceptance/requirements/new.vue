<script setup lang="ts">
/** The form of a new Business Requirement. */
definePageMeta({ permission: 'user_acceptance:create' })

const toast = useToast()
const { createRequirement, projectId } = useBusinessRequirements()
const { data: areas, error, refresh } = useBusinessAreas()
const initial = emptyRequirement(queryText(useRoute().query.area))

async function save(input: RequirementInput) {
  const { id } = await createRequirement(newRequirementBody(input))
  toast.add({ title: 'Created the Business Requirement', color: 'success' })
  return id
}
</script>

<template>
  <div class="max-w-3xl space-y-4">
    <header>
      <UButton
        :to="requirementsLink(projectId)"
        label="All requirements"
        icon="i-lucide-arrow-left"
        color="neutral"
        variant="link"
        class="-ml-2.5"
      />
      <h2 class="mt-3 text-lg font-semibold text-highlighted">New Business Requirement</h2>
      <p class="text-sm text-muted">
        Describe an outcome the business needs, and how anybody can tell that it is met.
      </p>
    </header>

    <RequestError
      v-if="error"
      title="The Business Areas could not load"
      :error="error"
      @retry="refresh()"
    />
    <div v-else-if="!areas" role="status" aria-label="Loading the form">
      <USkeleton class="h-64 w-full" />
    </div>
    <UEmpty
      v-else-if="areas.length === 0"
      variant="naked"
      icon="i-lucide-folder-plus"
      title="Add a Business Area first"
      description="Every Business Requirement belongs to one."
    />
    <BusinessRequirementForm
      v-else
      :initial="initial"
      :areas="areas"
      submit-label="Create requirement"
      is-new
      :save="save"
    />
  </div>
</template>
