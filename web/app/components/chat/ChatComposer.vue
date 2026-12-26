<script setup lang="ts">
import type { Schemas } from '~/api/api-client'
import { apiErrorOf, describeError } from '~/api/api-error'

/** Writes the next prompt of a Chat Thread and chooses what it runs with. */
const props = defineProps<{
  thread?: ChatThread
  turns: readonly ChatTurn[]
  /** A turn is active, so nobody can send another one. */
  isBusy: boolean
  send?: (body: Schemas['ChatThreadServiceCreateChatTurnBody']) => Promise<void>
}>()

const emit = defineEmits<{ created: [thread: ChatThread] }>()
const { projectId, createThread, sendPrompt } = useChatThreads()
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
type Failure = { title: string; details: string[] }
const failure = shallowRef<Failure>()
// A thread and its first turn are separate requests. Carry a rejected turn
// across navigation so the user can correct it in the newly created thread.
type TurnBody = Schemas['ChatThreadServiceCreateChatTurnBody']
const retries = useState<Record<string, { body: TurnBody; problem: Failure }>>(
  `chat-retries-${profile.value?.id}`,
  () => ({}),
)
const retry = retries.value[draftId]
if (retry) {
  const { body, problem } = retry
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
  if (sending.value || props.isBusy || !prompt.value.trim()) return
  if (settings.missing.value) {
    failure.value = { title: settings.missing.value, details: [] }
    return
  }
  sending.value = true
  failure.value = undefined
  let created: ChatThread | undefined
  const body = { prompt: prompt.value, ...settings.request() }
  try {
    if (props.send) {
      await props.send(body)
    } else {
      created = await createThread({ targetEnvironmentId: environmentId.value })
      emit('created', created)
      await sendPrompt(created.id, body)
    }
    settings.handleSent()
    prompt.value = ''
  } catch (error) {
    const problem = { title: describeError(error, chatErrors), details: detailsOf(error) }
    if (created) {
      retries.value[created.id] = { body, problem }
      prompt.value = ''
    } else {
      failure.value = problem
    }
  } finally {
    if (created && mounted) await navigateTo(chatThreadLink(projectId, created.id))
    sending.value = false
  }
}

/** The API names here who is busy, which repositories have no code, or what is wrong. */
function detailsOf(error: unknown): string[] {
  const failed = apiErrorOf(error)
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
      aria-label="Prompt"
      placeholder="Ask about code, explore the product or write tests"
      variant="subtle"
      color="neutral"
      :readonly="sending"
      class="rounded-2xl p-3 gap-3 dark:bg-elevated ring-accented"
      :ui="{ base: 'px-1 py-0.5 text-base placeholder:text-muted' }"
      :rows="2"
      :maxrows="10"
      :autofocus="false"
      @submit="handleSubmit"
    >
      <template #footer>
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
          icon="i-lucide-arrow-up"
          aria-label="Send"
          square
          :loading="sending"
          :disabled="isBusy || !prompt.trim() || !environments?.length || !authProfiles?.length"
          class="size-8 self-end justify-center rounded-full disabled:bg-accented disabled:text-muted"
        />
      </template>
    </UChatPrompt>
  </div>
</template>
