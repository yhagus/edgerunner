<script setup lang="ts">
import type { Schemas } from '~/api/api-client'
import { describeError } from '~/api/api-error'

/** Downloads the supporting documents and screenshots of an attempt. */
const props = defineProps<{
  reviewId: string
  attemptId: string
  files: Schemas['VerificationFileInfo'][]
}>()

const { readFile } = useVerification()
const toast = useToast()
const loadingId = ref<string>()

async function handleDownload(fileId: string) {
  loadingId.value = fileId
  try {
    const { name, data } = await readFile(props.reviewId, props.attemptId, fileId)
    const bytes = Uint8Array.from(atob(data), (character) => character.charCodeAt(0))
    // Never opened in the page: the content comes from a user.
    const url = URL.createObjectURL(new Blob([bytes], { type: 'application/octet-stream' }))
    const link = document.createElement('a')
    link.href = url
    link.download = name
    link.click()
    URL.revokeObjectURL(url)
  } catch (error) {
    toast.add({
      title: 'Could not download the file',
      description: describeError(error),
      color: 'error',
    })
  } finally {
    loadingId.value = undefined
  }
}
</script>

<template>
  <div class="flex flex-wrap gap-1.5">
    <UButton
      v-for="file in files"
      :key="file.id"
      icon="i-lucide-download"
      :aria-label="`Download ${file.name}`"
      :loading="loadingId === file.id"
      :disabled="loadingId !== undefined"
      color="neutral"
      variant="outline"
      size="sm"
      class="max-w-full"
      @click="handleDownload(file.id)"
    >
      <span class="truncate">{{ file.name }}</span>
      <span class="shrink-0 text-xs text-muted">{{ byteSize(file.size) }}</span>
    </UButton>
  </div>
</template>
