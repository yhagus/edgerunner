<script setup lang="ts">
import type { Schemas } from '~/api/api-client'
import { apiErrorOf, describeError } from '~/api/api-error'

/** Writes the next prompt of a Chat Thread and chooses what it runs with. */
const props = defineProps<{
  thread: ChatThread
  turns: readonly ChatTurn[]
  /** A turn is active, so nobody can send another one. */
  isBusy: boolean
  send: (body: Schemas['ChatThreadServiceCreateChatTurnBody']) => Promise<void>
}>()

/** Survives a look at another tab of the Project. */
const prompt = useState(`chat-prompt-${props.thread.id}`, () => '')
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
const failure = shallowRef<{ title: string; details: string[] }>()

async function handleSubmit() {
  if (sending.value || props.isBusy || !prompt.value.trim()) return
  if (settings.missing.value) {
    failure.value = { title: settings.missing.value, details: [] }
    return
  }
  sending.value = true
  failure.value = undefined
  try {
    await props.send({ prompt: prompt.value, ...settings.request() })
    settings.handleSent()
    prompt.value = ''
  } catch (error) {
    failure.value = { title: describeError(error, chatErrors), details: detailsOf(error) }
  } finally {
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
      placeholder="Ask the agent to read code, explore the product or write tests"
      variant="outline"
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
          :environments="environments ?? []"
          :auth-profiles="authProfiles"
        />
        <UButton
          type="submit"
          icon="i-lucide-send"
          :loading="sending"
          :disabled="isBusy || !prompt.trim()"
          class="self-end"
        >
          <span class="@sm:@max-2xl:sr-only">Send</span>
        </UButton>
      </template>
    </UChatPrompt>
  </div>
</template>
