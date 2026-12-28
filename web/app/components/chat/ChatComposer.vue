<script setup lang="ts">
import type { Schemas } from '~/api/api-client'
import { apiErrorOf, describeError } from '~/api/api-error'

/** Writes the next prompt of a Chat Thread and chooses what it runs with. */
const props = defineProps<{
  thread?: ChatThread
  turns: readonly ChatTurn[]
  /** A turn is active, so the user cannot send another one. */
  isBusy: boolean
  send?: (body: Schemas['ChatThreadServiceCreateChatTurnBody']) => Promise<void>
}>()

const emit = defineEmits<{ created: [thread: ChatThread] }>()
const { projectId, createThread, sendPrompt, readTurn } = useChatThreads()
const { profile } = useSession()
const draftId = props.thread?.id ?? `new-${projectId}-${profile.value?.id}`
const prompt = useState(`chat-prompt-${draftId}`, () => '')
const settings = useTurnSettings(
  () => props.thread,
  () => props.turns,
)
const {
  environments,
  authProfiles,
  loadError,
  environmentId,
  overrides,
  authProfileId,
  model,
  isSlowMotion,
} = settings

const sending = ref(false)
const files = useState<File[]>(`chat-files-${profile.value?.id}-${draftId}`, () => [])
const hasDraft = computed(() => Boolean(prompt.value.trim() || files.value.length))
const failedTurn = computed(() => {
  if (hasDraft.value || props.isBusy || !props.send) return
  const last = props.turns.at(-1)
  return last?.status === 'failed' ? last : undefined
})
const canSubmit = computed(() => hasDraft.value || Boolean(failedTurn.value))

function selectFiles(next: File[] = []) {
  if (sending.value) return
  const problem = attachmentProblem(next)
  if (problem) {
    failure.value = { title: problem, details: [] }
    return
  }
  failure.value = undefined
  files.value = next
}

type Failure = { title: string; details: string[] }
const failure = shallowRef<Failure>()
// A thread and its first turn are separate requests. Carry a rejected turn
// across navigation so the user can correct it in the newly created thread.
type TurnBody = Schemas['ChatThreadServiceCreateChatTurnBody']
const retries = useState<Record<string, { body: TurnBody; problem: Failure; files: File[] }>>(
  `chat-retries-${profile.value?.id}`,
  () => ({}),
)
const retry = retries.value[draftId]
if (retry) {
  const { body, problem } = retry
  files.value = retry.files
  prompt.value = body.prompt ?? ''
  authProfileId.value = body.authProfileId
  model.value = body.model
  isSlowMotion.value = Boolean(body.slowMotionMs)
  if (body.branchOverrides) {
    overrides.value = Object.fromEntries(
      body.branchOverrides.map((item) => [item.repositoryId, item.ref]),
    )
  }
  failure.value = problem
  delete retries.value[draftId]
}

let mounted = true
onBeforeUnmount(() => {
  mounted = false
})

async function handleSubmit() {
  if (sending.value || props.isBusy || !canSubmit.value) return
  if (settings.missing.value) {
    failure.value = { title: settings.missing.value, details: [] }
    return
  }
  sending.value = true
  failure.value = undefined
  let created: ChatThread | undefined
  const previous = failedTurn.value
  const body: TurnBody = {
    prompt: previous?.prompt ?? (prompt.value.trim() ? prompt.value : 'Review the attached files.'),
    ...settings.request(),
  }
  try {
    if (previous?.attachments?.length) {
      const { attachments } = await readTurn(previous.threadId, previous.id, true)
      if (
        attachments.length !== previous.attachments.length ||
        attachments.some((file) => !file.data)
      ) {
        failure.value = { title: 'Could not reload the attachments. Try again.', details: [] }
        return
      }
      if (!mounted || failedTurn.value?.id !== previous.id) return
      body.attachments = attachments.map(({ name, data }) => ({ name, data }))
    } else if (files.value.length) {
      body.attachments = await Promise.all(files.value.map(encodeAttachment))
    }
    if (props.send) {
      await props.send(body)
    } else {
      created = await createThread({ targetEnvironmentId: environmentId.value })
      emit('created', created)
      await sendPrompt(created.id, body)
    }
    files.value = []
    settings.handleSent()
    prompt.value = ''
  } catch (error) {
    const problem = { title: describeError(error, chatErrors), details: detailsOf(error) }
    if (created) {
      retries.value[created.id] = { body, problem, files: files.value }
      files.value = []
      prompt.value = ''
    } else {
      failure.value = problem
    }
  } finally {
    if (created && mounted) await navigateTo(chatThreadLink(projectId, created.id))
    sending.value = false
  }
}

/** The API names here which repositories have no code, or what is wrong. */
function detailsOf(error: unknown): string[] {
  const failed = apiErrorOf(error)
  // Its detail names who is busy, which in a private thread is the user.
  if (failed?.code === 'CHAT_THREAD_BUSY') return []
  return (failed?.fields ?? []).map(({ field, errors }) => {
    const reason = errors.join('. ')
    return failed?.code === 'REPOSITORY_REFS_UNRESOLVED' ? `${field}: ${reason}` : reason
  })
}
</script>

<template>
  <div class="@container mx-auto w-full max-w-3xl shrink-0 space-y-2">
    <UAlert
      v-if="failure"
      role="alert"
      color="error"
      variant="subtle"
      :title="failure.title"
      close
      @update:open="failure = undefined"
    >
      <template v-if="failure.details.length > 0" #description>
        <ul role="list">
          <li v-for="detail in failure.details" :key="detail" class="wrap-anywhere">
            {{ detail }}
          </li>
        </ul>
      </template>
    </UAlert>
    <UAlert
      v-if="loadError"
      role="alert"
      color="error"
      variant="subtle"
      title="The choices for a prompt could not load"
      :description="describeError(loadError)"
    />
    <UChatPrompt
      v-model="prompt"
      :files="files"
      :disabled="sending"
      @update:files="selectFiles"
      aria-label="Prompt"
      placeholder="Ask a question or paste a screenshot"
      variant="subtle"
      color="neutral"
      class="rounded-2xl p-2.5 gap-2 dark:bg-elevated ring-accented"
      :ui="{
        base: 'px-1 py-0.5 text-base placeholder:text-muted',
        files: 'max-h-32 overflow-y-auto p-1',
      }"
      :rows="1"
      :maxrows="10"
      :autofocus="false"
      @submit="handleSubmit"
    >
      <template #footer="{ open }">
        <UButton
          icon="i-lucide-paperclip"
          aria-label="Attach files"
          title="Attach images, PDFs or text files (up to 5 files, 2 MiB total)"
          color="neutral"
          variant="ghost"
          square
          class="rounded-full"
          :disabled="sending"
          @click="open"
        />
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
          :type="failedTurn ? 'button' : 'submit'"
          :icon="failedTurn ? 'i-lucide-rotate-cw' : 'i-lucide-arrow-up'"
          :aria-label="failedTurn ? 'Retry' : 'Send'"
          :title="failedTurn ? 'Retry the last prompt with current settings' : 'Send'"
          @click="failedTurn && handleSubmit()"
          square
          :loading="sending"
          :disabled="isBusy || !canSubmit || !environments?.length || !authProfiles?.length"
          class="size-8 self-end justify-center rounded-full disabled:bg-accented disabled:text-muted"
        />
      </template>
    </UChatPrompt>
  </div>
</template>
