<script setup lang="ts">
import { describeError } from '~/api/api-error'

const props = defineProps<{ turn: ChatTurn }>()
const { readTurn } = useChatThreads()
const toast = useToast()
const loading = ref<number>()
const preview = ref<{ url: string; name: string }>()
const open = ref(false)

async function showFile(index: number) {
  if (loading.value !== undefined) return
  loading.value = index
  try {
    const { threadId, id } = props.turn
    const file = (await readTurn(threadId, id, true)).attachments[index]
    if (!file?.data) throw new Error('Missing attachment')
    if (file.mediaType.startsWith('image/')) {
      preview.value = { url: `data:${file.mediaType};base64,${file.data}`, name: file.name }
      open.value = true
      return
    }
    const bytes = Uint8Array.from(atob(file.data), (character) => character.charCodeAt(0))
    const url = URL.createObjectURL(new Blob([bytes], { type: 'application/octet-stream' }))
    const link = document.createElement('a')
    link.href = url
    link.download = file.name
    link.click()
    URL.revokeObjectURL(url)
  } catch (error) {
    toast.add({
      title: 'Could not open the attachment',
      description: describeError(error),
      color: 'error',
    })
  } finally {
    loading.value = undefined
  }
}
</script>

<template>
  <div class="flex flex-wrap gap-1.5 py-1">
    <UButton
      v-for="(file, index) in turn.attachments"
      :key="index"
      :icon="file.mediaType.startsWith('image/') ? 'i-lucide-image' : 'i-lucide-download'"
      :aria-label="`${file.mediaType.startsWith('image/') ? 'View' : 'Download'} ${file.name}`"
      :title="file.name"
      :loading="loading === index"
      :disabled="loading !== undefined"
      color="neutral"
      variant="outline"
      size="sm"
      class="max-w-full"
      @click="showFile(index)"
    >
      <span class="truncate">{{ file.name }}</span>
      <span class="shrink-0 text-xs text-muted">{{ byteSize(file.size) }}</span>
    </UButton>
    <UModal
      v-if="preview"
      v-model:open="open"
      :title="preview.name"
      :ui="{ content: 'sm:max-w-4xl', title: 'wrap-anywhere' }"
      @after:leave="preview = undefined"
    >
      <template #body>
        <img
          :src="preview.url"
          :alt="preview.name"
          class="mx-auto max-h-[70dvh] max-w-full object-contain"
        />
      </template>
    </UModal>
  </div>
</template>
