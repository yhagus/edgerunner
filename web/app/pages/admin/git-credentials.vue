<script setup lang="ts">
import type { DropdownMenuItem, TableColumn } from '@nuxt/ui'

definePageMeta({
  permission: 'git_credentials:read',
  navigation: {
    section: 'administration',
    label: 'Git Credentials',
    icon: 'i-lucide-folder-key',
    order: 50,
  },
})

const deletionErrors = {
  GIT_CREDENTIAL_IN_USE:
    'A Tracked Repository still uses it. Choose another Git Credential there first.',
}

const api = useApi()
const toast = useToast()
const { can } = usePermissions()

const { data: credentials, error, status, refresh } = useGitCredentials()

const wideOnly = { class: { th: 'hidden md:table-cell', td: 'hidden md:table-cell' } }
const columns: TableColumn<GitCredential>[] = [
  { accessorKey: 'name', header: 'Name', meta: { class: { td: 'w-full whitespace-normal' } } },
  { accessorKey: 'updatedAt', header: 'Updated', meta: wideOnly },
  { id: 'actions', header: () => h('span', { class: 'sr-only' }, 'Actions') },
]

const formOpen = ref(false)
const editedCredential = ref<GitCredential>()
const deletionOpen = ref(false)
const deletedCredential = ref<GitCredential>()

function handleCreate() {
  editedCredential.value = undefined
  formOpen.value = true
}

function handleEdit(credential: GitCredential) {
  editedCredential.value = credential
  formOpen.value = true
}

function handleDelete(credential: GitCredential) {
  deletedCredential.value = credential
  deletionOpen.value = true
}

async function deleteCredential() {
  if (!deletedCredential.value) return
  const { id, name } = deletedCredential.value
  await api.DELETE('/api/v1/git-credentials/{id}', { params: { path: { id } } })
  await refresh()
  toast.add({ title: `Deleted ${name}`, color: 'success' })
}

function rowActions(credential: GitCredential): DropdownMenuItem[] {
  const actions: DropdownMenuItem[] = []
  if (can('git_credentials:update')) {
    actions.push({
      label: 'Edit',
      icon: 'i-lucide-pencil',
      onSelect: () => handleEdit(credential),
    })
  }
  if (can('git_credentials:delete')) {
    actions.push({
      label: 'Delete',
      icon: 'i-lucide-trash-2',
      color: 'error',
      onSelect: () => handleDelete(credential),
    })
  }
  return actions
}
</script>

<template>
  <AppPage title="Git Credentials">
    <template #actions>
      <UButton
        v-if="can('git_credentials:create')"
        label="Create"
        aria-label="Create Git Credential"
        icon="i-lucide-plus"
        @click="handleCreate"
      />
    </template>

    <p class="max-w-prose text-sm text-muted">
      Access tokens and SSH keys that private Tracked Repositories are fetched with. The team can
      use them in every Project without seeing the secrets.
    </p>

    <RequestError
      v-if="error"
      title="The Git Credentials could not load"
      :error="error"
      @retry="refresh()"
    />
    <UTable
      v-else
      :data="credentials"
      :columns="columns"
      :loading="status === 'pending'"
      :get-row-id="(credential) => credential.id"
      caption="Git Credentials"
      class="rounded-md border border-default"
    >
      <template #loading>Loading Git Credentials…</template>
      <template #empty>
        <UEmpty
          variant="naked"
          icon="i-lucide-folder-key"
          title="No Git Credentials yet"
          description="Public repositories sync without one."
        />
      </template>
      <template #name-cell="{ row: { original: credential } }">
        <p class="font-medium wrap-anywhere text-highlighted">{{ credential.name }}</p>
        <p class="wrap-anywhere text-muted">{{ describeGitCredential(credential) }}</p>
      </template>
      <template #updatedAt-cell="{ row: { original: credential } }">
        <NuxtTime :datetime="credential.updatedAt" date-style="medium" />
      </template>
      <template #actions-cell="{ row: { original: credential } }">
        <div class="flex justify-end">
          <UDropdownMenu
            v-if="rowActions(credential).length > 0"
            :items="rowActions(credential)"
            :content="{ align: 'end' }"
          >
            <UButton
              icon="i-lucide-ellipsis"
              color="neutral"
              variant="ghost"
              :aria-label="`Actions for ${credential.name}`"
            />
          </UDropdownMenu>
        </div>
      </template>
    </UTable>

    <GitCredentialForm v-model:open="formOpen" :credential="editedCredential" @saved="refresh()" />
    <ConfirmModal
      v-model:open="deletionOpen"
      :title="`Delete ${deletedCredential?.name}?`"
      description="Its secret is deleted for good. To replace an expired one, edit the Git Credential instead."
      confirm-label="Delete"
      :action="deleteCredential"
      :error-messages="deletionErrors"
    />
  </AppPage>
</template>
