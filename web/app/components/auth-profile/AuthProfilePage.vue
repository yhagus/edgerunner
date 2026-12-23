<script setup lang="ts">
import type { DropdownMenuItem, TableColumn } from '@nuxt/ui'
import type { Schemas } from '~/api/api-client'
import { unwrap } from '~/api/api-client'
import type { AuthProfileScope } from '~/utils/auth-profile'

type AuthProfile = Schemas['AuthProfileView']

/** Lists the Auth Profiles of one scope and lets the user manage them. */
const props = defineProps<{ scope: AuthProfileScope }>()

const textsByScope = {
  shared: {
    title: 'Shared Auth Profiles',
    description:
      'LLM gateways that the whole team can use. Everyone sees the endpoint and models, and nobody sees the token.',
    empty: 'No shared Auth Profiles yet',
    deletion: 'The whole team loses access to it, and its token is deleted. This cannot be undone.',
  },
  personal: {
    title: 'Personal Auth Profiles',
    description:
      'Your own LLM gateways, in addition to the shared ones. Only you can see and use them.',
    empty: 'You have no personal Auth Profiles yet',
    deletion: 'Its token is deleted too. This cannot be undone.',
  },
}
const texts = computed(() => textsByScope[props.scope])

const api = useApi()
const toast = useToast()
const { can } = usePermissions()
const mayCreate = computed(() => can(`${props.scope}_auth_profiles:create`))
const mayUpdate = computed(() => can(`${props.scope}_auth_profiles:update`))
const mayDelete = computed(() => can(`${props.scope}_auth_profiles:delete`))

const { data, error, status, refresh } = useAsyncData(
  () => `${props.scope}-auth-profiles`,
  () => unwrap(api.GET(`/api/v1/auth-profiles/${props.scope}`)),
  { default: () => [] },
)

const wideOnly = { class: { th: 'hidden lg:table-cell', td: 'hidden lg:table-cell' } }
const columns: TableColumn<AuthProfile>[] = [
  { accessorKey: 'name', header: 'Name', meta: { class: { td: 'whitespace-normal' } } },
  {
    accessorKey: 'allowedModels',
    header: 'Allowed models',
    meta: {
      class: { th: wideOnly.class.th, td: `${wideOnly.class.td} whitespace-normal` },
    },
  },
  { accessorKey: 'updatedAt', header: 'Updated', meta: wideOnly },
  { id: 'actions', header: () => h('span', { class: 'sr-only' }, 'Actions') },
]

const formOpen = ref(false)
const editedAuthProfile = ref<AuthProfile>()
const deletionOpen = ref(false)
const deletedAuthProfile = ref<AuthProfile>()

function handleCreate() {
  editedAuthProfile.value = undefined
  formOpen.value = true
}

function handleEdit(authProfile: AuthProfile) {
  editedAuthProfile.value = authProfile
  formOpen.value = true
}

function handleDelete(authProfile: AuthProfile) {
  deletedAuthProfile.value = authProfile
  deletionOpen.value = true
}

async function deleteAuthProfile() {
  if (!deletedAuthProfile.value) return
  const { id, name } = deletedAuthProfile.value
  await api.DELETE(`/api/v1/auth-profiles/${props.scope}/{id}`, { params: { path: { id } } })
  await refresh()
  toast.add({ title: `Deleted ${name}`, color: 'success' })
}

function rowActions(authProfile: AuthProfile): DropdownMenuItem[] {
  const actions: DropdownMenuItem[] = []
  if (mayUpdate.value) {
    actions.push({
      label: 'Edit',
      icon: 'i-lucide-pencil',
      onSelect: () => handleEdit(authProfile),
    })
  }
  if (mayDelete.value) {
    actions.push({
      label: 'Delete',
      icon: 'i-lucide-trash-2',
      color: 'error',
      onSelect: () => handleDelete(authProfile),
    })
  }
  return actions
}
</script>

<template>
  <AppPage :title="texts.title">
    <template #actions>
      <UButton
        v-if="mayCreate"
        label="Create Auth Profile"
        icon="i-lucide-plus"
        @click="handleCreate"
      />
    </template>

    <p class="max-w-prose text-sm text-muted">{{ texts.description }}</p>

    <RequestError
      v-if="error"
      title="The Auth Profiles could not load"
      :error="error"
      @retry="refresh()"
    />
    <UTable
      v-else
      :data="data"
      :columns="columns"
      :loading="status === 'pending'"
      :get-row-id="(authProfile) => authProfile.id"
      :caption="texts.title"
      class="rounded-md border border-default"
    >
      <template #loading>Loading Auth Profiles…</template>
      <template #empty>
        <UEmpty variant="naked" icon="i-lucide-key-round" :title="texts.empty" />
      </template>
      <template #name-cell="{ row: { original: authProfile } }">
        <p class="font-medium wrap-anywhere text-highlighted">{{ authProfile.name }}</p>
        <p class="font-mono text-xs break-all text-muted">{{ authProfile.baseUrl }}</p>
        <AuthProfileModels :auth-profile="authProfile" class="mt-1.5 lg:hidden" />
      </template>
      <template #allowedModels-cell="{ row: { original: authProfile } }">
        <AuthProfileModels :auth-profile="authProfile" />
      </template>
      <template #updatedAt-cell="{ row: { original: authProfile } }">
        <NuxtTime :datetime="authProfile.updatedAt" date-style="medium" />
      </template>
      <template #actions-cell="{ row: { original: authProfile } }">
        <div class="flex justify-end">
          <UDropdownMenu
            v-if="rowActions(authProfile).length > 0"
            :items="rowActions(authProfile)"
            :content="{ align: 'end' }"
          >
            <UButton
              icon="i-lucide-ellipsis"
              color="neutral"
              variant="ghost"
              :aria-label="`Actions for ${authProfile.name}`"
            />
          </UDropdownMenu>
        </div>
      </template>
    </UTable>

    <AuthProfileForm
      v-model:open="formOpen"
      :scope="scope"
      :auth-profile="editedAuthProfile"
      @saved="refresh()"
    />
    <ConfirmModal
      v-model:open="deletionOpen"
      :title="`Delete ${deletedAuthProfile?.name}?`"
      :description="texts.deletion"
      confirm-label="Delete"
      :action="deleteAuthProfile"
    />
  </AppPage>
</template>
