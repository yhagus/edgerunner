<script setup lang="ts">
import type { TableColumn } from '@nuxt/ui'
import type { Schemas } from '~/api/api-client'

type RemoteServer = Schemas['RemoteMcpServerView']

defineProps<{ profile: Schemas['AgentProfileView'] }>()

const api = useApi()
const toast = useToast()
const { can } = usePermissions()
const mayEdit = can('agent_profiles:update')

const wideOnly = { class: { th: 'hidden lg:table-cell', td: 'hidden lg:table-cell' } }
const columns: TableColumn<RemoteServer>[] = [
  { accessorKey: 'name', header: 'Server', meta: { class: { td: 'w-full whitespace-normal' } } },
  { accessorKey: 'transport', header: 'Transport', meta: wideOnly },
  { accessorKey: 'enabled', header: 'In use' },
  { id: 'actions', header: () => h('span', { class: 'sr-only' }, 'Actions') },
]

const { togglingId, toggle } = useEnabledToggle((id, enabled) =>
  api.PATCH('/api/v1/agent-profile/remote-mcp-servers/{id}', {
    params: { path: { id } },
    body: { enabled },
  }),
)

const formOpen = ref(false)
const editedServer = ref<RemoteServer>()
const deletionOpen = ref(false)
const deletedServer = ref<RemoteServer>()

function handleAdd() {
  editedServer.value = undefined
  formOpen.value = true
}

function handleEdit(server: RemoteServer) {
  editedServer.value = server
  formOpen.value = true
}

function handleDelete(server: RemoteServer) {
  deletedServer.value = server
  deletionOpen.value = true
}

async function deleteServer() {
  if (!deletedServer.value) return
  const { id, name } = deletedServer.value
  const params = { path: { id } }
  await api.DELETE('/api/v1/agent-profile/remote-mcp-servers/{id}', { params })
  await reloadAgentProfile()
  toast.add({ title: `Deleted ${name}`, color: 'success' })
}
</script>

<template>
  <div class="space-y-4">
    <div class="flex items-end justify-between gap-4">
      <p class="max-w-prose text-sm text-muted">
        MCP servers that the agent reaches over the network with your own access. Nobody else uses
        them.
      </p>
      <UButton
        v-if="mayEdit"
        class="shrink-0"
        label="Add server"
        icon="i-lucide-plus"
        @click="handleAdd"
      />
    </div>

    <UTable
      :data="profile.remoteMcpServers"
      :columns="columns"
      :get-row-id="(server) => server.id"
      caption="Your Remote MCP servers"
      class="rounded-md border border-default"
    >
      <template #empty>
        <UEmpty
          variant="naked"
          icon="i-lucide-cloud"
          title="You have no Remote MCP servers yet"
          description="Connect a service such as your issue tracker to give the agent its tools."
        />
      </template>
      <template #name-cell="{ row: { original: server } }">
        <p class="font-medium text-highlighted">{{ server.name }}</p>
        <p class="break-all text-muted">{{ server.url }}</p>
        <p v-if="server.headerNames.length > 0" class="mt-1 text-xs break-words text-muted">
          <UIcon name="i-lucide-lock" class="align-text-bottom" aria-hidden="true" />
          Saved headers: {{ server.headerNames.join(', ') }}
        </p>
      </template>
      <template #transport-cell="{ row: { original: server } }">
        {{ server.transport === 'sse' ? 'SSE' : 'Streamable HTTP' }}
      </template>
      <template #enabled-cell="{ row: { original: server } }">
        <USwitch
          :model-value="server.enabled"
          :disabled="!mayEdit"
          :loading="togglingId === server.id"
          :aria-label="`Use ${server.name}`"
          @update:model-value="toggle(server)"
        />
      </template>
      <template #actions-cell="{ row: { original: server } }">
        <div v-if="mayEdit" class="flex justify-end">
          <UButton
            icon="i-lucide-pencil"
            color="neutral"
            variant="ghost"
            :aria-label="`Edit ${server.name}`"
            @click="handleEdit(server)"
          />
          <UButton
            icon="i-lucide-trash-2"
            color="neutral"
            variant="ghost"
            :aria-label="`Delete ${server.name}`"
            @click="handleDelete(server)"
          />
        </div>
      </template>
    </UTable>

    <AgentProfileRemoteServerForm v-model:open="formOpen" :server="editedServer" />
    <ConfirmModal
      v-model:open="deletionOpen"
      :title="`Delete ${deletedServer?.name}?`"
      description="Its saved header values are lost. Switch the server off instead to keep them."
      confirm-label="Delete"
      :action="deleteServer"
    />
  </div>
</template>
