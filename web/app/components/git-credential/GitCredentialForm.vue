<script setup lang="ts">
import type { FormSubmitEvent } from '@nuxt/ui'
import { unwrap } from '~/api/api-client'
import { describeError, formErrors } from '~/api/api-error'

/** Creates a Git Credential, or edits `credential` when there is one. */
const props = defineProps<{ credential?: GitCredential }>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ saved: [] }>()

const kinds: { value: GitCredentialKind; label: string; description: string }[] = [
  { value: 'https_token', label: 'Access token', description: 'For https:// remotes of one host' },
  { value: 'ssh_key', label: 'SSH key', description: 'For SSH remotes' },
]

const api = useApi()
const toast = useToast()

const kind = ref<GitCredentialKind>('https_token')
const draft = reactive<GitCredentialInput>({ name: '', host: '', username: '', secret: '' })
const saving = ref(false)
const failure = ref<string>()
const form = useTemplateRef('form')

const schema = computed(() => gitCredentialSchema(kind.value, !props.credential))
const secretDescription = computed(() =>
  props.credential
    ? 'One is saved and cannot be shown. Leave this empty to keep it, or enter a new one to replace it from the next sync on.'
    : 'It is encrypted when you save, and nobody can see it again.',
)

watch(open, (isOpen) => {
  // Also on closing, so that the page does not hold on to a secret.
  draft.secret = ''
  if (!isOpen) return
  failure.value = undefined
  kind.value = props.credential?.kind === 'ssh_key' ? 'ssh_key' : 'https_token'
  Object.assign(draft, {
    name: props.credential?.name ?? '',
    host: props.credential?.host ?? '',
    username: props.credential?.username ?? '',
  })
})

function handleKindChange() {
  draft.secret = ''
  form.value?.clear()
}

async function handleSubmit({ data }: FormSubmitEvent<GitCredentialInput>) {
  failure.value = undefined
  saving.value = true
  try {
    const { name } = await save(data)
    toast.add({ title: props.credential ? `Saved ${name}` : `Created ${name}`, color: 'success' })
  } catch (error) {
    form.value?.setErrors(formErrors(error))
    failure.value = describeError(error, {
      GIT_CREDENTIAL_NAME_TAKEN: 'Another Git Credential already has this name.',
    })
    return
  } finally {
    saving.value = false
  }
  open.value = false
  emit('saved')
}

function save({ name, host, username, secret }: GitCredentialInput) {
  const tokenFields = kind.value === 'https_token' ? { username } : {}
  if (!props.credential) {
    const address = kind.value === 'https_token' ? { host } : {}
    const body = { name, kind: kind.value, secret, ...address, ...tokenFields }
    return unwrap(api.POST('/api/v1/git-credentials', { body }))
  }
  return unwrap(
    api.PATCH('/api/v1/git-credentials/{id}', {
      params: { path: { id: props.credential.id } },
      body: { name, secret: secret || undefined, ...tokenFields },
    }),
  )
}
</script>

<template>
  <USlideover
    v-model:open="open"
    :title="credential ? `Edit ${credential.name}` : 'Create Git Credential'"
    description="The platform uses it to fetch private Tracked Repositories of any Project."
    :ui="{ footer: 'justify-end' }"
  >
    <template #body>
      <UForm
        id="git-credential-form"
        ref="form"
        :schema="schema"
        :state="draft"
        class="space-y-4"
        @submit="handleSubmit"
      >
        <UAlert v-if="failure" role="alert" color="error" variant="subtle" :title="failure" />
        <p v-if="credential" class="text-sm wrap-anywhere text-muted">
          {{ describeGitCredential(credential) }}. This is final: create another Git Credential for
          something else.
        </p>
        <URadioGroup
          v-else
          v-model="kind"
          legend="Kind"
          :items="kinds"
          @update:model-value="handleKindChange"
        />
        <UFormField label="Name" name="name">
          <UInput
            v-model="draft.name"
            autocomplete="off"
            placeholder="GitHub read-only bot"
            class="w-full"
          />
        </UFormField>
        <UFormField
          v-if="kind === 'https_token' && !credential"
          label="Host"
          name="host"
          help="The token is never sent to another host. The host cannot be changed later."
        >
          <UInput
            v-model="draft.host"
            autocomplete="off"
            spellcheck="false"
            placeholder="github.com"
            class="w-full"
          />
        </UFormField>
        <UFormField
          v-if="kind === 'https_token'"
          label="User"
          name="username"
          hint="Optional"
          help="Most Git hosts accept any user with a token."
        >
          <UInput
            v-model="draft.username"
            autocomplete="off"
            spellcheck="false"
            placeholder="git"
            class="w-full"
          />
        </UFormField>
        <UFormField
          v-if="kind === 'https_token'"
          label="Access token"
          name="secret"
          :description="secretDescription"
        >
          <UInput
            v-model="draft.secret"
            type="password"
            autocomplete="new-password"
            class="w-full"
          />
        </UFormField>
        <UFormField
          v-else
          label="Private key"
          name="secret"
          :description="secretDescription"
          help="In PEM format, without a passphrase."
        >
          <UTextarea
            v-model="draft.secret"
            :rows="8"
            autocomplete="off"
            spellcheck="false"
            placeholder="-----BEGIN OPENSSH PRIVATE KEY-----"
            class="w-full"
            :ui="{ base: 'font-mono text-xs' }"
          />
        </UFormField>
      </UForm>
    </template>
    <template #footer>
      <UButton label="Cancel" color="neutral" variant="outline" @click="open = false" />
      <UButton
        type="submit"
        form="git-credential-form"
        :label="credential ? 'Save' : 'Create'"
        :loading="saving"
      />
    </template>
  </USlideover>
</template>
