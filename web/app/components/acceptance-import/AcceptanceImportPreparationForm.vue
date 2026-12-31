<script setup lang="ts">
import { describeError } from '~/api/api-error'

/**
 * Sends source material to the agent in a new Chat Thread, where it proposes
 * requirements and exclusions for the user to review.
 */
const { projectId, createThread, sendPrompt } = useChatThreads()
const {
  environments,
  authProfiles,
  loadError,
  environmentId,
  overrides,
  authProfileId,
  model,
  isSlowMotion,
  missing,
  request,
  handleSent,
} = useTurnSettings(
  () => undefined,
  () => [],
)

const settingsReady = computed(() =>
  Boolean(environments.value && authProfiles.value && !loadError.value),
)
const files = shallowRef<File[]>([])
const guidance = ref('')
const problem = ref<string>()
const isSending = ref(false)
// Kept when the prompt is refused, so that trying again does not leave empty threads behind.
let threadId: string | undefined

function handleFiles(event: Event) {
  if (!(event.target instanceof HTMLInputElement)) return
  files.value = [...(event.target.files ?? [])]
  problem.value = attachmentProblem(files.value)
}

async function handleSubmit() {
  if (isSending.value || !settingsReady.value) return
  problem.value = files.value.length
    ? (attachmentProblem(files.value) ?? missing.value)
    : 'Attach a document or spreadsheet.'
  if (problem.value) return
  isSending.value = true
  try {
    const { title, prompt } = preparationRequest(
      files.value.map(({ name }) => name),
      guidance.value,
    )
    const attachments = await Promise.all(files.value.map(encodeAttachment))
    threadId ??= (await createThread({ title, targetEnvironmentId: environmentId.value })).id
    await sendPrompt(threadId, { prompt, attachments, ...request() })
    handleSent()
    await navigateTo({ path: importsLink(projectId), query: { thread: threadId } })
  } catch (failure) {
    problem.value = describeError(failure, chatErrors)
  } finally {
    isSending.value = false
  }
}
</script>

<template>
  <form class="space-y-4" novalidate @submit.prevent="handleSubmit">
    <UAlert v-if="problem" role="alert" color="error" variant="subtle" :title="problem" />
    <RequestError v-if="loadError" title="The settings could not load" :error="loadError" />
    <UFormField
      label="Source material"
      help="Up to 5 PDF, DOCX, XLSX, CSV, TSV or text files, 2 MiB in all and 128 KiB of text."
    >
      <input
        type="file"
        multiple
        accept=".md,.txt,.csv,.tsv,.pdf,.docx,.xlsx"
        aria-label="Source material"
        class="block w-full text-sm"
        @change="handleFiles"
      />
    </UFormField>
    <UFormField label="What to focus on" hint="Optional">
      <UTextarea v-model="guidance" autoresize :rows="2" :maxrows="8" class="w-full" />
    </UFormField>
    <div class="flex items-center gap-2">
      <ChatTurnSettings
        v-model:environment-id="environmentId"
        v-model:overrides="overrides"
        v-model:auth-profile-id="authProfileId"
        v-model:model="model"
        v-model:slow-motion="isSlowMotion"
        :environments="environments"
        :auth-profiles="authProfiles"
      />
      <UButton
        type="submit"
        label="Prepare"
        icon="i-lucide-sparkles"
        :loading="isSending"
        :disabled="!settingsReady"
      />
    </div>
  </form>
</template>
