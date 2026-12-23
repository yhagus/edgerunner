<script setup lang="ts">
import type { DropdownMenuItem, TableColumn } from '@nuxt/ui'
import { refDebounced } from '@vueuse/core'
import type { Schemas } from '~/api/api-client'
import { unwrap } from '~/api/api-client'
import { describeError } from '~/api/api-error'

type User = Schemas['UserView']

definePageMeta({
  permission: 'users:read',
  navigation: { section: 'administration', label: 'Users', icon: 'i-lucide-users', order: 10 },
})

const pageSize = 20
const searchDelayMilliseconds = 250

const api = useApi()
const route = useRoute()
const router = useRouter()
const toast = useToast()
const { can } = usePermissions()
const { profile } = useSession()

// The URL holds the search and page, so that a reload or link restores them.
const search = computed(() => String(route.query.search ?? ''))
const page = computed(() => Math.max(1, Math.trunc(Number(route.query.page)) || 1))

const searchInput = ref(search.value)
const typedSearch = refDebounced(searchInput, searchDelayMilliseconds)
watch(typedSearch, (value) => {
  if (value !== search.value) void router.replace({ query: { search: value || undefined } })
})
watch(search, (value) => (searchInput.value = value))

const { data, error, status, refresh } = useAsyncData(
  'users',
  () => {
    const query = { page: page.value, limit: pageSize, search: search.value || undefined }
    return unwrap(api.GET('/api/v1/users', { params: { query } }))
  },
  { watch: [search, page] },
)

const wideOnly = { class: { th: 'hidden md:table-cell', td: 'hidden md:table-cell' } }
const columns: TableColumn<User>[] = [
  { accessorKey: 'name', header: 'Name', meta: { class: { td: 'whitespace-normal' } } },
  { accessorKey: 'roles', header: 'Roles', meta: wideOnly },
  { accessorKey: 'active', header: 'Status' },
  { accessorKey: 'createdAt', header: 'Created', meta: wideOnly },
  { id: 'actions', header: () => h('span', { class: 'sr-only' }, 'Actions') },
]

const formOpen = ref(false)
const editedUser = ref<User>()
const deactivationOpen = ref(false)
const deactivatedUser = ref<User>()

function handleCreate() {
  editedUser.value = undefined
  formOpen.value = true
}

function handleEdit(user: User) {
  editedUser.value = user
  formOpen.value = true
}

function handleDeactivate(user: User) {
  deactivatedUser.value = user
  deactivationOpen.value = true
}

async function deactivate() {
  if (!deactivatedUser.value) return
  const { id, name } = deactivatedUser.value
  await api.POST('/api/v1/users/{id}/deactivate', { params: { path: { id } }, body: {} })
  await refresh()
  toast.add({ title: `Deactivated ${name}`, color: 'success' })
}

async function handleReactivate({ id, name }: User) {
  try {
    await api.POST('/api/v1/users/{id}/reactivate', { params: { path: { id } }, body: {} })
    toast.add({ title: `Reactivated ${name}`, color: 'success' })
  } catch (reactivateError) {
    toast.add({
      title: `${name} is still deactivated`,
      description: describeError(reactivateError),
      color: 'error',
    })
  }
  await refresh()
}

function rowActions(user: User): DropdownMenuItem[] {
  const isSelf = user.id === profile.value?.id
  const edit = { label: 'Edit', icon: 'i-lucide-pencil', onSelect: () => handleEdit(user) }
  if (isSelf) return [edit]
  if (!user.active) {
    const reactivate = {
      label: 'Reactivate',
      icon: 'i-lucide-user-check',
      onSelect: () => handleReactivate(user),
    }
    return [edit, reactivate]
  }
  const deactivateItem: DropdownMenuItem = {
    label: 'Deactivate',
    icon: 'i-lucide-user-x',
    color: 'error',
    onSelect: () => handleDeactivate(user),
  }
  return [edit, deactivateItem]
}
</script>

<template>
  <AppPage title="Users">
    <template #actions>
      <UButton
        v-if="can('users:create')"
        label="Create user"
        icon="i-lucide-plus"
        @click="handleCreate"
      />
    </template>

    <UInput
      v-model="searchInput"
      type="search"
      icon="i-lucide-search"
      placeholder="Search by name or email"
      aria-label="Search users"
      class="w-full sm:max-w-xs"
    />

    <RequestError v-if="error" title="The users could not load" :error="error" @retry="refresh()" />
    <template v-else>
      <UTable
        :data="data?.items ?? []"
        :columns="columns"
        :loading="status === 'pending'"
        sticky="header"
        :get-row-id="(user) => user.id"
        caption="Users"
        class="rounded-md border border-default"
      >
        <template #loading>Loading users…</template>
        <template #empty>
          <UEmpty
            variant="naked"
            icon="i-lucide-users"
            :title="search ? `No user matches “${search}”` : 'No users'"
            :actions="
              search
                ? [
                    {
                      label: 'Clear search',
                      color: 'neutral',
                      variant: 'outline',
                      onClick: () => (searchInput = ''),
                    },
                  ]
                : []
            "
          />
        </template>
        <template #name-cell="{ row: { original: user } }">
          <p class="font-medium text-highlighted">
            {{ user.name }}
            <span v-if="user.id === profile?.id" class="font-normal text-muted">(you)</span>
          </p>
          <p class="break-all text-muted">{{ user.email }}</p>
          <UserRoles :roles="user.roles" class="mt-1.5 md:hidden" />
        </template>
        <template #roles-cell="{ row: { original: user } }">
          <UserRoles :roles="user.roles" />
        </template>
        <template #active-cell="{ row: { original: user } }">
          <UBadge v-if="user.active" label="Active" color="success" variant="subtle" />
          <UBadge v-else label="Deactivated" color="neutral" variant="outline" />
        </template>
        <template #createdAt-cell="{ row: { original: user } }">
          <NuxtTime :datetime="user.createdAt" date-style="medium" />
        </template>
        <template #actions-cell="{ row: { original: user } }">
          <div class="flex justify-end">
            <UDropdownMenu
              v-if="can('users:update')"
              :items="rowActions(user)"
              :content="{ align: 'end' }"
            >
              <UButton
                icon="i-lucide-ellipsis"
                color="neutral"
                variant="ghost"
                :aria-label="`Actions for ${user.name}`"
              />
            </UDropdownMenu>
          </div>
        </template>
      </UTable>

      <div v-if="data && data.total > pageSize" class="flex items-center justify-between gap-4">
        <p class="text-sm text-muted">{{ data.total }} users</p>
        <UPagination
          :page="page"
          :total="data.total"
          :items-per-page="pageSize"
          :to="(target) => ({ query: { ...route.query, page: target } })"
        />
      </div>
    </template>

    <UserForm v-model:open="formOpen" :user="editedUser" @saved="refresh()" />
    <ConfirmModal
      v-model:open="deactivationOpen"
      :title="`Deactivate ${deactivatedUser?.name}?`"
      description="They are signed out everywhere at once and cannot sign in again until an administrator reactivates the account."
      confirm-label="Deactivate"
      :action="deactivate"
    />
  </AppPage>
</template>
