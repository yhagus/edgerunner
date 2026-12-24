<script setup lang="ts">
/** Shows a log or another text. */
const props = defineProps<{ artifact: TestArtifact }>()

const { data, error, refresh } = useArtifactContent(props.artifact.id, async (response) =>
  plainText(await response.text()),
)
</script>

<template>
  <TestArtifactProblem v-if="error" :error="error" @retry="refresh()" />
  <SourceViewer v-else-if="data" :content="data.content" :path="artifact.name" />
  <USkeleton v-else role="status" aria-label="Loading the text" class="m-3 flex-1" />
</template>
