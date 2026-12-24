<script setup lang="ts">
import * as v from 'valibot'
import type { FormSubmitEvent } from '@nuxt/ui'
import { describeError, formErrors } from '~/api/api-error'

/** Starts a Chat Thread. */
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ created: [thread: ChatThread] }>()

const { createThread, projectId } = useChatThreads()
const { environments, error: environmentsError } = useTargetEnvironments()

const schema = v.object({
  title: chatTitleSchema,
  targetEnvironmentId: v.pipe(v.string(), v.nonEmpty('Choose a Target Environment')),
})
type ThreadInput = v.InferOutput<typeof schema>

const draft = reactive<ThreadInput>({ title: '', targetEnvironmentId: '' })
const saving = ref(false)
const failure = ref<string>()
const form = useTemplateRef('form')

const environmentItems = computed(() =>
  (environments.value ?? []).map(({ id, name }) => ({ value: id, label: name })),
)

watch([open, environments], ([isOpen], [wasOpen]) => {
  if (!isOpen) return
  if (!wasOpen) {
    failure.value = undefined
    draft.title = ''
  }
  const choices = environments.value ?? []
  if (choices.some(({ id }) => id === draft.targetEnvironmentId)) return
  const suggested = choices.find(({ isDefault }) => isDefault) ?? choices[0]
  draft.targetEnvironmentId = suggested?.id ?? ''
})

async function handleSubmit({ data }: FormSubmitEvent<ThreadInput>) {
  failure.value = undefined
  saving.value = true
  try {
    const thread = await createThread(data)
    open.value = false
    emit('created', thread)
  } catch (error) {
    form.value?.setErrors(formErrors(error))
    failure.value = describeError(error)
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <UModal
    v-model:open="open"
    title="New Chat Thread"
    description="Everyone who may open this Project can read it. Your teammates can go on with it."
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
          description="It tells the agent which deployment and which branches to look at."
          :actions="[
            {
              label: 'Open Environments',
              color: 'neutral',
              variant: 'outline',
              to: `/projects/${projectId}/environments`,
            },
          ]"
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
          help="Its Branch Mappings decide which code the agent reads. You can change it with every prompt."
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
      <UButton label="Cancel" color="neutral" variant="outline" @click="open = false" />
      <UButton type="submit" form="chat-thread-form" label="Create" :loading="saving" />
    </template>
  </UModal>
</template>
