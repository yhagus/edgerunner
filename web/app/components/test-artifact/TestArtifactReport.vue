<script setup lang="ts">
/**
 * Shows a Playwright report in a frame. Tests wrote it, so it runs in an
 * origin of its own: the API's sandbox policy says so too, however it is opened.
 */
const props = defineProps<{ artifact: TestArtifact }>()

const { url, isExpired, error, renew } = useArtifactLink(props.artifact.id)
</script>

<template>
  <TestArtifactProblem v-if="error" :error="error" @retry="renew()" />
  <template v-else-if="url">
    <div
      v-if="isExpired"
      role="status"
      class="flex flex-wrap items-center justify-between gap-2 bg-warning/10 px-3 py-2 text-sm"
    >
      <p>
        The link of this report has expired. What is open stays readable, but images and videos no
        longer load.
      </p>
      <UButton label="Reload the report" color="neutral" variant="outline" @click="renew()" />
    </div>
    <p class="border-b border-default px-3 py-2 text-xs text-muted">
      Traces do not open inside the report. Open them from the Artifacts of the Test Run.
    </p>
    <iframe
      :src="url"
      title="Playwright report"
      sandbox="allow-scripts allow-popups allow-downloads"
      referrerpolicy="no-referrer"
      class="min-h-0 w-full flex-1 bg-white"
    />
  </template>
  <USkeleton v-else role="status" aria-label="Loading the report" class="m-3 flex-1" />
</template>
