<script setup lang="ts">
/** Shows a Test Artifact in the viewer for its kind. Fills a flex column with a height. */
const props = defineProps<{ artifact: TestArtifact }>()

const viewer = computed(() => viewerOf(props.artifact))
</script>

<template>
  <TestArtifactReport v-if="viewer === 'report'" :artifact="artifact" />
  <TestArtifactTrace v-else-if="viewer === 'trace'" :artifact="artifact" />
  <TestArtifactVideo v-else-if="viewer === 'video'" :artifact="artifact" />
  <TestArtifactScreenshot v-else-if="viewer === 'screenshot'" :artifact="artifact" />
  <TestArtifactText v-else-if="viewer === 'text'" :artifact="artifact" />
  <UEmpty
    v-else
    variant="naked"
    icon="i-lucide-file-question-mark"
    title="This file cannot be shown here"
    description="Download it to open it on your computer. A test wrote it, so be as careful as with any file from elsewhere."
  />
</template>
