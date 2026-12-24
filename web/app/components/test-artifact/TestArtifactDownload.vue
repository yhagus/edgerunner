<script setup lang="ts">
import { describeError } from '~/api/api-error'

/** Downloads a Test Artifact. */
const props = defineProps<{ artifact: TestArtifact; compact?: boolean }>()

const createLink = useArtifactLinks()
const toast = useToast()

async function handleDownload() {
  try {
    const { url } = await createLink(props.artifact.id)
    // The answer is an attachment, so the browser saves it and stays on this page.
    window.location.assign(`${url}?download=true`)
  } catch (error) {
    toast.add({
      title: `${props.artifact.name} could not be downloaded`,
      description: describeError(error, { NOT_FOUND: 'It has expired.' }),
      color: 'error',
    })
  }
}
</script>

<template>
  <UButton
    :label="compact ? undefined : 'Download'"
    :aria-label="`Download ${testArtifactTitle(artifact)}`"
    icon="i-lucide-download"
    color="neutral"
    :variant="compact ? 'ghost' : 'outline'"
    loading-auto
    @click="handleDownload"
  />
</template>
