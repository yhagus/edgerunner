<script setup lang="ts">
import * as v from 'valibot'
import type { FormSubmitEvent } from '@nuxt/ui'
import { unwrap } from '~/api/api-client'
import { describeError, formErrors } from '~/api/api-error'

/** Registers a Tracked Repository, or edits `repository` when there is one. */
const props = defineProps<{
  projectId: string
  repository?: TrackedRepository
  gitCredentials: GitCredential[]
}>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ saved: [] }>()

/** The API's limit, see api/project/v1/tracked_repository.proto. */
const remoteUrlLength = 2048
/** A select cannot have an empty value, which is what the API takes for none. */
const noCredential = 'none'

// The API decides which remotes it can fetch and words the refusal.
const schema = v.object({
  name: nameSchema,
  remoteUrl: v.pipe(
    v.string(),
    v.trim(),
    v.nonEmpty('Enter the remote URL'),
    v.maxLength(remoteUrlLength, `Use at most ${remoteUrlLength} characters`),
  ),
  gitCredentialId: v.string(),
})
type RepositoryInput = v.InferOutput<typeof schema>

const api = useApi()
const toast = useToast()

const draft = reactive<RepositoryInput>({ name: '', remoteUrl: '', gitCredentialId: noCredential })
const saving = ref(false)
const failure = ref<string>()
const form = useTemplateRef('form')

const credentialOptions = computed(() => {
  const options = props.gitCredentials.map((credential) => ({
    value: credential.id,
    label: credential.name,
    description: describeGitCredential(credential),
  }))
  const currentId = props.repository?.gitCredentialId
  // Saving must not detach a credential that this user may not see.
  if (currentId && !options.some(({ value }) => value === currentId)) {
    options.unshift({ value: currentId, label: 'The current one', description: 'Hidden from you' })
  }
  return [
    { value: noCredential, label: 'None', description: 'For a public repository' },
    ...options,
  ]
})

watch(open, (isOpen) => {
  if (!isOpen) return
  failure.value = undefined
  Object.assign(draft, {
    name: props.repository?.name ?? '',
    remoteUrl: props.repository?.remoteUrl ?? '',
    gitCredentialId: props.repository?.gitCredentialId || noCredential,
  })
})

async function handleSubmit({ data }: FormSubmitEvent<RepositoryInput>) {
  failure.value = undefined
  saving.value = true
  try {
    const { name } = await save(data)
    toast.add({
      title: props.repository ? `Saved ${name}` : `Registered ${name}`,
      color: 'success',
    })
  } catch (error) {
    form.value?.setErrors(formErrors(error))
    failure.value = describeError(error, {
      TRACKED_REPOSITORY_NAME_TAKEN: 'Another Tracked Repository of this Project has this name.',
    })
    return
  } finally {
    saving.value = false
  }
  open.value = false
  emit('saved')
}

function save({ name, remoteUrl, gitCredentialId }: RepositoryInput) {
  const { projectId, repository } = props
  const body = {
    name,
    remoteUrl,
    gitCredentialId: gitCredentialId === noCredential ? '' : gitCredentialId,
  }
  if (!repository) {
    const params = { path: { projectId } }
    return unwrap(api.POST('/api/v1/projects/{projectId}/tracked-repositories', { params, body }))
  }
  const params = { path: { projectId, id: repository.id } }
  return unwrap(
    api.PATCH('/api/v1/projects/{projectId}/tracked-repositories/{id}', { params, body }),
  )
}
</script>

<template>
  <USlideover
    v-model:open="open"
    :title="repository ? `Edit ${repository.name}` : 'Register Tracked Repository'"
    description="The platform only reads from the remote and never pushes to it."
    :ui="{ footer: 'justify-end' }"
  >
    <template #body>
      <UForm
        id="tracked-repository-form"
        ref="form"
        :schema="schema"
        :state="draft"
        class="space-y-4"
        @submit="handleSubmit"
      >
        <UAlert v-if="failure" role="alert" color="error" variant="subtle" :title="failure" />
        <UFormField label="Name" name="name">
          <UInput
            v-model="draft.name"
            autocomplete="off"
            placeholder="Web frontend"
            class="w-full"
          />
        </UFormField>
        <UFormField
          label="Remote URL"
          name="remoteUrl"
          :help="
            repository
              ? 'Another URL starts over with a first sync.'
              : 'An https:// address, or an SSH one such as git@github.com:acme/web.git.'
          "
        >
          <UInput
            v-model="draft.remoteUrl"
            autocomplete="off"
            spellcheck="false"
            placeholder="https://github.com/acme/web.git"
            class="w-full"
            :ui="{ base: 'font-mono' }"
          />
        </UFormField>
        <UFormField
          label="Git Credential"
          name="gitCredentialId"
          help="A token only works for its own host. SSH remotes always need a key."
        >
          <USelect v-model="draft.gitCredentialId" :items="credentialOptions" class="w-full" />
        </UFormField>
      </UForm>
    </template>
    <template #footer>
      <UButton label="Cancel" color="neutral" variant="outline" @click="open = false" />
      <UButton
        type="submit"
        form="tracked-repository-form"
        :label="repository ? 'Save' : 'Register'"
        :loading="saving"
      />
    </template>
  </USlideover>
</template>
