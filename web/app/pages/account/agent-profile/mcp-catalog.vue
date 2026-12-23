<script setup lang="ts">
import type { Schemas } from '~/api/api-client'

type CatalogServer = Schemas['CatalogServerView']

defineProps<{ profile: Schemas['AgentProfileView'] }>()

const api = useApi()
const toast = useToast()
const { can } = usePermissions()
const mayEdit = can('agent_profiles:update')

const { togglingId, toggle } = useEnabledToggle(
  (id, enabled) =>
    api.PATCH('/api/v1/agent-profile/catalog-servers/{id}', {
      params: { path: { id } },
      body: { enabled },
    }),
  mcpServerErrors,
)

const formOpen = ref(false)
const editedServer = ref<CatalogServer>()
const switchesOn = ref(false)
const removalOpen = ref(false)
const removedServer = ref<CatalogServer>()

function handleSetUp(server: CatalogServer) {
  editedServer.value = server
  switchesOn.value = false
  formOpen.value = true
}

function handleToggle(server: CatalogServer) {
  // The API refuses to switch on a server that lacks values, so ask for them.
  if (!server.enabled && server.missingParameters.length > 0) {
    editedServer.value = server
    switchesOn.value = true
    formOpen.value = true
    return
  }
  void toggle(server)
}

function handleRemove(server: CatalogServer) {
  removedServer.value = server
  removalOpen.value = true
}

async function removeSelection() {
  if (!removedServer.value) return
  const { id, name } = removedServer.value
  const params = { path: { id } }
  await api.DELETE('/api/v1/agent-profile/catalog-servers/{id}', { params })
  await reloadAgentProfile()
  toast.add({ title: `Removed ${name} from your profile`, color: 'success' })
}

function isRemovable({ available, parameters }: CatalogServer): boolean {
  return !available || parameters.some((parameter) => parameter.hasValue)
}
</script>

<template>
  <div class="space-y-4">
    <p class="max-w-prose text-sm text-muted">
      Local MCP servers that your administrators approved. The ones you switch on run with every
      prompt you send, next to the built-in Platform MCP tools, which are always on.
    </p>

    <UEmpty
      v-if="profile.catalogServers.length === 0"
      variant="outline"
      icon="i-lucide-plug"
      title="No server is available"
      description="Ask an administrator to add the server you need."
    />
    <ul
      v-else
      aria-label="MCP Catalog"
      class="divide-y divide-default rounded-md border border-default"
    >
      <li
        v-for="server in profile.catalogServers"
        :key="server.id"
        class="flex items-start justify-between gap-4 p-4"
      >
        <div class="min-w-0 space-y-1.5 text-sm">
          <div class="flex flex-wrap items-center gap-2">
            <h2 class="font-medium break-words text-highlighted">{{ server.name }}</h2>
            <UBadge v-if="!server.enabled" label="Off" color="neutral" variant="outline" />
            <UBadge
              v-else-if="reasonsNotToRun(server).length > 0"
              label="Does not run"
              icon="i-lucide-triangle-alert"
              color="warning"
              variant="subtle"
              :ui="{ label: 'text-highlighted' }"
            />
            <UBadge v-else label="Runs" color="success" variant="subtle" />
          </div>
          <p v-if="server.description" class="max-w-prose text-muted">{{ server.description }}</p>
          <p v-for="reason in reasonsNotToRun(server)" :key="reason" class="text-default">
            {{ reason }}
          </p>
        </div>
        <div v-if="mayEdit" class="flex shrink-0 items-center gap-1">
          <UButton
            v-if="isRemovable(server)"
            icon="i-lucide-trash-2"
            color="neutral"
            variant="ghost"
            :aria-label="`Remove ${server.name} from your profile`"
            @click="handleRemove(server)"
          />
          <UButton
            v-if="server.parameters.length > 0"
            icon="i-lucide-settings-2"
            color="neutral"
            variant="ghost"
            :aria-label="`Set up ${server.name}`"
            @click="handleSetUp(server)"
          />
          <USwitch
            :model-value="server.enabled"
            :disabled="!server.available && !server.enabled"
            :loading="togglingId === server.id"
            :aria-label="`Use ${server.name}`"
            class="ms-2"
            @update:model-value="handleToggle(server)"
          />
        </div>
      </li>
    </ul>

    <AgentProfileCatalogServerForm
      v-model:open="formOpen"
      :server="editedServer"
      :switch-on="switchesOn"
    />
    <ConfirmModal
      v-model:open="removalOpen"
      :title="`Remove ${removedServer?.name} from your profile?`"
      :description="
        removedServer?.available
          ? 'It is switched off and the values you entered are deleted.'
          : 'The values you entered are deleted. You can select it again only after an administrator enables it.'
      "
      confirm-label="Remove"
      :action="removeSelection"
    />
  </div>
</template>
