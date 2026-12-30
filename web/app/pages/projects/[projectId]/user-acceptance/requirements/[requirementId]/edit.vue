<script setup lang="ts">
/** Edits a Business Requirement. */
definePageMeta({ permission: 'user_acceptance:update' })

const toast = useToast()
const requirementId = String(useRoute().params.requirementId)
const { projectId, readRequirement, updateRequirement } = useBusinessRequirements()
const { data: areas, error: areasError, refresh: refreshAreas } = useBusinessAreas()

const {
  data: initial,
  error,
  refresh,
} = useAsyncData(`business-requirement-edit-${projectId}-${requirementId}`, async () =>
  inputOfRequirement(await readRequirement(requirementId)),
)

async function save(input: RequirementInput) {
  if (!initial.value) return requirementId
  await updateRequirement(requirementId, requirementChanges(initial.value, input))
  toast.add({ title: 'Saved the Business Requirement', color: 'success' })
  return requirementId
}

async function handleRetry() {
  await Promise.all([refresh(), refreshAreas()])
}
</script>

<template>
  <div class="max-w-3xl space-y-4">
    <header>
      <UButton
        :to="requirementLink(projectId, requirementId)"
        label="Back to the requirement"
        icon="i-lucide-arrow-left"
        color="neutral"
        variant="link"
        class="-ml-2.5"
      />
      <h2 class="mt-3 text-lg font-semibold text-highlighted">Edit Business Requirement</h2>
    </header>

    <RequestError
      v-if="error || areasError"
      title="The Business Requirement could not load"
      :error="error ?? areasError"
      @retry="handleRetry"
    />
    <div v-else-if="!initial || !areas" role="status" aria-label="Loading the form">
      <USkeleton class="h-64 w-full" />
    </div>
    <BusinessRequirementForm
      v-else
      :initial="initial"
      :areas="areas"
      submit-label="Save changes"
      :save="save"
    />
  </div>
</template>
