<script setup lang="ts">
import { apiErrorOf, describeError } from '~/api/api-error'

/** Exports a QA Finding as Markdown, for an external issue tracker. */
const props = defineProps<{ findingId: string }>()

const toast = useToast()
const { exportFinding } = useQaFindings()

async function handleCopy() {
  const report = exportFinding(props.findingId)
  try {
    // Safari only lets a click copy when it hands over the promise at once.
    const text = report.then(({ markdown }) => new Blob([markdown], { type: 'text/plain' }))
    await navigator.clipboard.write([new ClipboardItem({ 'text/plain': text })])
    toast.add({ title: 'Copied the report as Markdown', color: 'success' })
  } catch {
    const failure = await report.then(
      () => undefined,
      (error: unknown) => error,
    )
    // Browsers also refuse to copy on a page without HTTPS.
    toast.add({
      title: 'The report was not copied',
      description: apiErrorOf(failure)
        ? describeError(failure)
        : 'The browser does not allow it here. Download the report instead.',
      color: 'error',
    })
  }
}

async function handleDownload() {
  try {
    const { filename, markdown } = await exportFinding(props.findingId)
    const url = URL.createObjectURL(new Blob([markdown], { type: 'text/markdown' }))
    const link = document.createElement('a')
    link.href = url
    link.download = filename
    link.click()
    URL.revokeObjectURL(url)
  } catch (error) {
    toast.add({
      title: 'The report could not be downloaded',
      description: describeError(error),
      color: 'error',
    })
  }
}
</script>

<template>
  <UFieldGroup>
    <UButton
      label="Copy as Markdown"
      icon="i-lucide-clipboard-copy"
      color="neutral"
      variant="outline"
      loading-auto
      @click="handleCopy"
    />
    <UTooltip text="Download as Markdown">
      <UButton
        icon="i-lucide-download"
        color="neutral"
        variant="outline"
        aria-label="Download as Markdown"
        loading-auto
        @click="handleDownload"
      />
    </UTooltip>
  </UFieldGroup>
</template>
