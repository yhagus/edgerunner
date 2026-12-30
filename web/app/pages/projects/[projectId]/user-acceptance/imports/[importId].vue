<script setup lang="ts">
/** Reviews one Acceptance Import and adds the selection to a draft review. */
definePageMeta({ permission: 'user_acceptance:create' })

const route = useRoute()
const importId = String(route.params.importId)
const { projectId, readImport } = useAcceptanceImports()
const { data, error, refresh } = useAsyncData(`acceptance-import-${projectId}-${importId}`, () =>
  readImport(importId),
)
</script>

<template>
  <div class="max-w-3xl space-y-4">
    <UButton
      :to="importsLink(projectId)"
      label="All suggestions"
      icon="i-lucide-arrow-left"
      color="neutral"
      variant="link"
      class="-ml-2.5"
    />
    <RequestError
      v-if="error"
      title="The suggestions could not load"
      :error="error"
      @retry="refresh()"
    />
    <p v-else-if="!data" role="status">Loading suggestions…</p>
    <AcceptanceImportReview v-else v-model="data" />
  </div>
</template>
