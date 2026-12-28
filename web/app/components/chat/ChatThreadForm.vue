<script setup lang="ts">
import * as v from 'valibot'
import type { FormSubmitEvent } from '@nuxt/ui'
import { describeError } from '~/api/api-error'

/** Starts a Chat Thread. */
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ created: [thread: ChatThread] }>()

const { createThread, projectId } = useChatThreads()
const { environments, error: environmentsError } = useTargetEnvironments()
const { can, askOwner } = useProjectPermissions()

const mayCreateEnvironment = computed(() => can('target_environments:create'))
const noEnvironmentText = computed(() => {
  const purpose = 'It tells the agent which deployment and which branches to look at.'
  return mayCreateEnvironment.value ? purpose : `${purpose} ${askOwner('add one')}`
})

const schema = v.object({
  title: chatTitleSchema,
  targetEnvironmentId: v.pipe(v.string(), v.nonEmpty('Choose a Target Environment')),
})
type ThreadInput = v.InferOutput<typeof schema>

const draft = reactive<ThreadInput>({ title: '', targetEnvironmentId: '' })
const { dialog, failure, saving, submit } = useSaveForm({ open })

const environmentItems = computed(() =>
  (environments.value ?? []).map(({ id, name }) => ({ value: id, label: name })),
)

watch([open, environments], ([isOpen], [wasOpen]) => {
  if (!isOpen) return
  if (!wasOpen) {
    draft.title = ''
  }
  const choices = environments.value ?? []
  if (choices.some(({ id }) => id === draft.targetEnvironmentId)) return
  const suggested = choices.find(({ isDefault }) => isDefault) ?? choices[0]
  draft.targetEnvironmentId = suggested?.id ?? ''
})

async function handleSubmit({ data }: FormSubmitEvent<ThreadInput>) {
  await submit(async () => {
    const thread = await createThread(data)
    open.value = false
    emit('created', thread)
  })
}
</script>

<template>
  <UModal
    v-model:open="open"
    v-bind="dialog"
    title="New Chat Thread"
    description="Only you can open it. QA Assets and Test Runs that come from it are shared with the Project."
    :ui="{ content: 'max-w-md', footer: 'justify-end' }"
  >
    <template #body>
      <UForm
        id="chat-thread-form"
        ref="form"
        :schema="schema"
        :state="draft"
        class="space-y-4"
        @submit="handleSubmit"
      >
        <UAlert v-if="failure" role="alert" color="error" variant="subtle" :title="failure" />
        <UAlert
          v-if="environments?.length === 0"
          color="warning"
          variant="subtle"
          title="This Project has no Target Environment yet"
          :description="noEnvironmentText"
          :actions="
            mayCreateEnvironment
              ? [
                  {
                    label: 'Open Environments',
                    color: 'neutral',
                    variant: 'outline',
                    to: `/projects/${projectId}/environments`,
                  },
                ]
              : []
          "
        />
        <UAlert
          v-else-if="environmentsError"
          role="alert"
          color="error"
          variant="subtle"
          title="The Target Environments could not load"
          :description="describeError(environmentsError)"
        />
        <UFormField
          label="Title"
          name="title"
          hint="Optional"
          help="Without one, the first line of the first prompt becomes the title."
        >
          <UInput v-model="draft.title" autocomplete="off" class="w-full" />
        </UFormField>
        <UFormField
          label="Target Environment"
          name="targetEnvironmentId"
          help="The agent uses the default branches for this environment. You can change them in chat settings."
        >
          <USelect
            v-model="draft.targetEnvironmentId"
            :items="environmentItems"
            placeholder="Choose one"
            class="w-full"
          />
        </UFormField>
      </UForm>
    </template>
    <template #footer>
      <UButton
        label="Cancel"
        color="neutral"
        variant="outline"
        :disabled="saving"
        @click="open = false"
      />
      <UButton type="submit" form="chat-thread-form" label="Create" :loading="saving" />
    </template>
  </UModal>
</template>
