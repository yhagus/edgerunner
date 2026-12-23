<script setup lang="ts">
import type { DropdownMenuItem, TableColumn } from '@nuxt/ui'
import type { Schemas } from '~/api/api-client'
import { unwrap } from '~/api/api-client'
import { describeError } from '~/api/api-error'

type CatalogEntry = Schemas['McpCatalogEntryView']

definePageMeta({
  // Everyone who can read the catalog finds it in their Agent Profile.
  permission: 'mcp_catalog:update',
  navigation: {
    section: 'administration',
    label: 'MCP Catalog',
    icon: 'i-lucide-plug',
    order: 40,
  },
})

const api = useApi()
const toast = useToast()
const { can } = usePermissions()

const {
  data: entries,
  error,
  status,
  refresh,
} = useAsyncData('mcp-catalog', () => unwrap(api.GET('/api/v1/mcp-catalog')), {
  default: () => [],
})

const wideOnly = { class: { th: 'hidden md:table-cell', td: 'hidden md:table-cell' } }
const columns: TableColumn<CatalogEntry>[] = [
  { accessorKey: 'name', header: 'Name', meta: { class: { td: 'whitespace-normal' } } },
  { accessorKey: 'command', header: 'Command', meta: wideOnly },
  { accessorKey: 'parameters', header: 'Parameters', meta: wideOnly },
  { accessorKey: 'enabled', header: 'Status' },
  { id: 'actions', header: () => h('span', { class: 'sr-only' }, 'Actions') },
]

const formOpen = ref(false)
const editedEntry = ref<CatalogEntry>()
const deletionOpen = ref(false)
const deletedEntry = ref<CatalogEntry>()

function handleAdd() {
  editedEntry.value = undefined
  formOpen.value = true
}

function handleEdit(entry: CatalogEntry) {
  editedEntry.value = entry
  formOpen.value = true
}

function handleDelete(entry: CatalogEntry) {
  deletedEntry.value = entry
  deletionOpen.value = true
}

async function handleToggle({ id, name, enabled }: CatalogEntry) {
  try {
    await api.PATCH('/api/v1/mcp-catalog/{id}', {
      params: { path: { id } },
      body: { enabled: !enabled },
    })
    toast.add({ title: enabled ? `Disabled ${name}` : `Enabled ${name}`, color: 'success' })
  } catch (toggleError) {
    toast.add({
      title: enabled ? `${name} is still enabled` : `${name} is still disabled`,
      description: describeError(toggleError),
      color: 'error',
    })
  }
  await refresh()
}

async function deleteEntry() {
  if (!deletedEntry.value) return
  const { id, name } = deletedEntry.value
  await api.DELETE('/api/v1/mcp-catalog/{id}', { params: { path: { id } } })
  await refresh()
  toast.add({ title: `Deleted ${name}`, color: 'success' })
}

function rowActions(entry: CatalogEntry): DropdownMenuItem[] {
  const actions: DropdownMenuItem[] = [
    { label: 'Edit', icon: 'i-lucide-pencil', onSelect: () => handleEdit(entry) },
    {
      label: entry.enabled ? 'Disable' : 'Enable',
      icon: entry.enabled ? 'i-lucide-power-off' : 'i-lucide-power',
      onSelect: () => handleToggle(entry),
    },
  ]
  if (can('mcp_catalog:delete')) {
    actions.push({
      label: 'Delete',
      icon: 'i-lucide-trash-2',
      color: 'error',
      onSelect: () => handleDelete(entry),
    })
  }
  return actions
}

function parameterSummary({ parameters }: CatalogEntry): string {
  if (parameters.length === 0) return 'None'
  const requiredCount = parameters.filter((parameter) => parameter.required).length
  return requiredCount > 0
    ? `${parameters.length} (${requiredCount} required)`
    : `${parameters.length}`
}
</script>

<template>
  <AppPage title="MCP Catalog">
    <template #actions>
      <UButton
        v-if="can('mcp_catalog:create')"
        label="Add entry"
        icon="i-lucide-plus"
        @click="handleAdd"
      />
    </template>

    <p class="max-w-prose text-sm text-muted">
      Local MCP servers installed in the runner image. Users enable them in their Agent Profile and
      cannot run any other local command.
    </p>

    <RequestError
      v-if="error"
      title="The MCP Catalog could not load"
      :error="error"
      @retry="refresh()"
    />
    <UTable
      v-else
      :data="entries"
      :columns="columns"
      :loading="status === 'pending'"
      sticky="header"
      :get-row-id="(entry) => entry.id"
      caption="MCP Catalog"
      class="rounded-md border border-default"
    >
      <template #loading>Loading the MCP Catalog…</template>
      <template #empty>
        <UEmpty
          variant="naked"
          icon="i-lucide-plug"
          title="The MCP Catalog is empty"
          description="Add a server that is installed in the runner image, so that users can enable it."
        />
      </template>
      <template #name-cell="{ row: { original: entry } }">
        <p class="font-medium break-words text-highlighted">{{ entry.name }}</p>
        <p v-if="entry.description" class="line-clamp-2 max-w-prose text-muted">
          {{ entry.description }}
        </p>
      </template>
      <template #command-cell="{ row: { original: entry } }">
        <code class="font-mono text-xs">{{ entry.command }}</code>
      </template>
      <template #parameters-cell="{ row: { original: entry } }">
        {{ parameterSummary(entry) }}
      </template>
      <template #enabled-cell="{ row: { original: entry } }">
        <UBadge v-if="entry.enabled" label="Enabled" color="success" variant="subtle" />
        <UBadge v-else label="Disabled" color="neutral" variant="outline" />
      </template>
      <template #actions-cell="{ row: { original: entry } }">
        <div class="flex justify-end">
          <UDropdownMenu :items="rowActions(entry)" :content="{ align: 'end' }">
            <UButton
              icon="i-lucide-ellipsis"
              color="neutral"
              variant="ghost"
              :aria-label="`Actions for ${entry.name}`"
            />
          </UDropdownMenu>
        </div>
      </template>
    </UTable>

    <McpCatalogForm v-model:open="formOpen" :entry="editedEntry" @saved="refresh()" />
    <ConfirmModal
      v-model:open="deletionOpen"
      :title="`Delete ${deletedEntry?.name}?`"
      description="It disappears from every Agent Profile that selected it, together with the values they entered. Disable the entry instead to keep them."
      confirm-label="Delete"
      :action="deleteEntry"
    />
  </AppPage>
</template>
