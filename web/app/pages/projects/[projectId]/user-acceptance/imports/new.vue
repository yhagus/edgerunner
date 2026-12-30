<script setup lang="ts">
/** The guided action that has the agent draft an Acceptance Review from source material. */
definePageMeta({ permission: 'user_acceptance:create' })

const projectId = useProject().value.id
</script>

<template>
  <div class="max-w-xl space-y-4">
    <UButton
      :to="importsLink(projectId)"
      label="All suggestions"
      icon="i-lucide-arrow-left"
      color="neutral"
      variant="link"
      class="-ml-2.5"
    />
    <div class="space-y-1">
      <h2 class="text-lg font-semibold text-highlighted">Prepare acceptance review</h2>
      <p class="text-sm text-muted">
        The agent reads your material and suggests requirements. Nothing is added until you review
        and select it. The Chat Thread and the material in it are visible only to you.
      </p>
    </div>
    <AcceptanceImportPreparationForm />
  </div>
</template>
