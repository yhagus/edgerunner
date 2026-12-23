<script setup lang="ts">
import * as v from 'valibot'
import type { FormSubmitEvent } from '@nuxt/ui'
import type { Schemas } from '~/api/api-client'
import { unwrap } from '~/api/api-client'
import { describeError, formErrors } from '~/api/api-error'

/** Writes a new Skill, or edits `skill` when there is one. */
const props = defineProps<{ skill?: Schemas['SkillView'] }>()

// The API's limits, see api/agentprofile/v1/agent_profile.proto.
const skillNameLength = 64
const maxContentBytes = 65_536

const skillErrors = {
  SKILL_NAME_TAKEN: 'You already have a Skill with this name.',
  AGENT_PROFILE_LIMIT_REACHED: 'You have the most Skills possible. Delete one you no longer use.',
}
const skillsPath = '/account/agent-profile/skills'
const contentTemplate = '---\ndescription: \n---\n\n'

const schema = v.object({
  name: slugSchema(skillNameLength),
  content: v.pipe(v.string(), v.nonEmpty('Write what the agent should do')),
})
type SkillInput = v.InferOutput<typeof schema>

const api = useApi()
const toast = useToast()
const { can } = usePermissions()
const mayEdit = can('agent_profiles:update')

const saved = ref<SkillInput>({
  name: props.skill?.name ?? '',
  content: props.skill?.content ?? contentTemplate,
})
const draft = reactive({ ...saved.value })
const hasChanges = computed(
  () => draft.name !== saved.value.name || draft.content !== saved.value.content,
)
const saving = ref(false)
const failure = ref<string>()
const contentError = ref<string>()
const form = useTemplateRef('form')

function handleInvalid({ errors }: { errors: { name?: string; message: string }[] }) {
  contentError.value = errors.find((error) => error.name === 'content')?.message
}

async function handleSubmit({ data }: FormSubmitEvent<SkillInput>) {
  if (saving.value) return
  saving.value = true
  failure.value = undefined
  contentError.value = undefined
  try {
    await save(data)
  } catch (error) {
    const errors = formErrors(error)
    form.value?.setErrors(errors)
    contentError.value = errors.find(({ name }) => name === 'content')?.message
    failure.value = describeError(error, skillErrors)
    return
  } finally {
    saving.value = false
  }
  saved.value = data
  draft.name = data.name
  toast.add({ title: `Saved ${data.name}`, color: 'success' })
  await reloadAgentProfile()
  if (!props.skill) await navigateTo(skillsPath)
}

function save(body: SkillInput) {
  if (!props.skill) return unwrap(api.POST('/api/v1/agent-profile/skills', { body }))
  const params = { path: { id: props.skill.id } }
  return unwrap(api.PATCH('/api/v1/agent-profile/skills/{id}', { params, body }))
}

defineShortcuts({ meta_s: { usingInput: true, handler: () => form.value?.submit() } })
</script>

<template>
  <UForm
    ref="form"
    :schema="schema"
    :state="draft"
    class="flex flex-1 flex-col gap-4"
    @submit="handleSubmit"
    @error="handleInvalid"
  >
    <div class="flex items-center gap-2">
      <UButton
        :to="skillsPath"
        icon="i-lucide-arrow-left"
        color="neutral"
        variant="ghost"
        aria-label="All Skills"
      />
      <h2 class="min-w-0 flex-1 truncate font-semibold text-highlighted">
        {{ skill ? saved.name : 'New Skill' }}
      </h2>
      <UButton
        v-if="mayEdit"
        type="submit"
        :label="skill ? 'Save' : 'Create Skill'"
        :disabled="!hasChanges"
        :loading="saving"
      />
    </div>
    <UAlert v-if="failure" role="alert" color="error" variant="subtle" :title="failure" />
    <UFormField
      label="Name"
      name="name"
      help="Lower-case letters, digits and hyphens. It is also the Skill's command."
    >
      <UInput
        v-model="draft.name"
        placeholder="bug-triage"
        autocomplete="off"
        spellcheck="false"
        :disabled="!mayEdit"
        class="w-full sm:max-w-xs"
      />
    </UFormField>
    <MarkdownEditor
      v-model="draft.content"
      label="SKILL.md"
      :max-bytes="maxContentBytes"
      :error="contentError"
      :readonly="!mayEdit"
    >
      <template #help>
        The description between the <code class="font-mono text-xs">---</code> lines tells the agent
        when to use this Skill.
      </template>
    </MarkdownEditor>
    <UnsavedChangesGuard :has-changes="hasChanges" />
  </UForm>
</template>
