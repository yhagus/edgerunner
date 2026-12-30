<script setup lang="ts">
/** The files and note of a proposed or confirmed coverage. */
defineProps<{ entry: CoverageEntry }>()

const { can } = useProjectPermissions()
const projectId = useProject().value.id
</script>

<template>
  <div class="space-y-1 text-sm">
    <ul v-if="entry.assets.length > 0" aria-label="Checks">
      <li v-for="asset in entry.assets" :key="asset.path" class="font-mono wrap-anywhere">
        <NuxtLink
          v-if="asset.exists && can('qa_assets:read')"
          :to="qaAssetLink(projectId, { path: asset.path })"
          class="text-primary underline"
        >
          {{ asset.path }}
        </NuxtLink>
        <template v-else>{{ asset.path }}</template>
        <span v-if="!asset.exists" class="text-muted">(no longer exists)</span>
      </li>
    </ul>
    <p v-if="entry.note" class="wrap-anywhere whitespace-pre-wrap text-muted">{{ entry.note }}</p>
    <p v-if="entry.confirmedByName" class="text-muted">Confirmed by {{ entry.confirmedByName }}</p>
  </div>
</template>
