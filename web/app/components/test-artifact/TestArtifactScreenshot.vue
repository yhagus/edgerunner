<script setup lang="ts">
/** Shows a screenshot, fitted to the page or in its own size. */
const props = defineProps<{ artifact: TestArtifact }>()

const { url, error, renew } = useArtifactLink(props.artifact.id)

const isFullSize = ref(false)
const cannotShow = ref(false)
</script>

<template>
  <TestArtifactProblem v-if="error" :error="error" @retry="renew()" />
  <UEmpty
    v-else-if="cannotShow"
    role="alert"
    variant="naked"
    icon="i-lucide-image-off"
    title="This image cannot be shown"
    description="It may be damaged. Download it to look at the file."
  />
  <template v-else>
    <div class="flex justify-end border-b border-default px-3 py-1.5">
      <UButton
        :label="isFullSize ? 'Fit to page' : 'Full size'"
        :icon="isFullSize ? 'i-lucide-minimize' : 'i-lucide-maximize'"
        color="neutral"
        variant="ghost"
        @click="isFullSize = !isFullSize"
      />
    </div>
    <div class="min-h-0 flex-1 overflow-auto bg-elevated/50 p-3" tabindex="0">
      <img
        v-if="url"
        :src="url"
        :alt="`Screenshot ${artifact.name}`"
        class="mx-auto"
        :class="isFullSize ? 'max-w-none' : 'max-h-full max-w-full object-contain'"
        @error="cannotShow = true"
      />
    </div>
  </template>
</template>
