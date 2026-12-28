<script setup lang="ts">
import type { TableColumn } from '@nuxt/ui'
import { unwrap } from '~/api/api-client'

/** The key names of a Target Environment's secrets. Their values are write-only. */
const props = defineProps<{ environment: TargetEnvironment }>()

const api = useApi()
const toast = useToast()
const { can, askOwner } = useProjectPermissions()
const headingId = useId()
// Opening another Target Environment creates this component anew.
const { projectId, id: targetEnvironmentId } = props.environment

const {
  data: secrets,
  error,
  refresh,
} = useAsyncData(`environment-secrets-${targetEnvironmentId}`, () =>
  unwrap(
    api.GET('/api/v1/projects/{projectId}/target-environments/{targetEnvironmentId}/secrets', {
      params: { path: { projectId, targetEnvironmentId } },
    }),
  ),
)

const columns = computed((): TableColumn<EnvironmentSecret>[] => [
  { accessorKey: 'key', header: 'Key name', meta: { class: { td: 'w-full whitespace-normal' } } },
  { accessorKey: 'updatedAt', header: 'Value last set' },
  ...(can('environment_secrets:update') || can('environment_secrets:delete')
    ? [{ id: 'actions', header: () => h('span', { class: 'sr-only' }, 'Actions') }]
    : []),
])

const emptyText = computed(() =>
  can('environment_secrets:create')
    ? 'Add what tests need to sign in here, such as QA_USER and QA_PASSWORD.'
    : askOwner('add what tests need to sign in here'),
)

const formOpen = ref(false)
const rotatedSecret = ref<EnvironmentSecret>()
const deletionOpen = ref(false)
const deletedSecret = ref<EnvironmentSecret>()

function openForm(secret?: EnvironmentSecret) {
  rotatedSecret.value = secret
  formOpen.value = true
}

function handleDelete(secret: EnvironmentSecret) {
  deletedSecret.value = secret
  deletionOpen.value = true
}

async function deleteSecret() {
  if (!deletedSecret.value) return
  const { key } = deletedSecret.value
  await api.DELETE(
    '/api/v1/projects/{projectId}/target-environments/{targetEnvironmentId}/secrets/{key}',
    { params: { path: { projectId, targetEnvironmentId, key } } },
  )
  await refresh()
  toast.add({ title: `Deleted ${key}`, color: 'success' })
}
</script>

<template>
  <section :aria-labelledby="headingId" class="space-y-3">
    <div class="flex items-end justify-between gap-4">
      <div class="space-y-1">
        <h3 :id="headingId" class="font-semibold text-highlighted">Environment Secrets</h3>
        <p class="max-w-prose text-sm text-muted">
          Test accounts and API keys that tests read as environment variables. The agent sees only
          the key names, and nobody can see a value again once it is saved.
        </p>
      </div>
      <UButton
        v-if="can('environment_secrets:create')"
        class="shrink-0"
        label="Add"
        aria-label="Add Environment Secret"
        icon="i-lucide-plus"
        @click="openForm()"
      />
    </div>

    <RequestError
      v-if="error"
      title="The Environment Secrets could not load"
      :error="error"
      @retry="refresh()"
    />
    <div v-else-if="!secrets" role="status" aria-label="Loading Environment Secrets">
      <USkeleton class="h-24 w-full" />
    </div>
    <UTable
      v-else
      :data="secrets"
      :columns="columns"
      :get-row-id="(secret) => secret.key"
      caption="Environment Secrets"
      class="rounded-md border border-default"
    >
      <template #empty>
        <UEmpty
          variant="naked"
          icon="i-lucide-key-round"
          title="No Environment Secrets yet"
          :description="emptyText"
        />
      </template>
      <template #key-cell="{ row: { original: secret } }">
        <span class="font-mono text-xs break-all text-highlighted">{{ secret.key }}</span>
      </template>
      <template #updatedAt-cell="{ row: { original: secret } }">
        <NuxtTime :datetime="secret.updatedAt" relative numeric="auto" title />
      </template>
      <template #actions-cell="{ row: { original: secret } }">
        <div class="flex justify-end gap-1">
          <UButton
            v-if="can('environment_secrets:update')"
            label="Rotate"
            :aria-label="`Rotate ${secret.key}`"
            icon="i-lucide-rotate-cw"
            color="neutral"
            variant="ghost"
            :ui="{ label: 'max-sm:hidden' }"
            @click="openForm(secret)"
          />
          <UButton
            v-if="can('environment_secrets:delete')"
            icon="i-lucide-trash-2"
            color="neutral"
            variant="ghost"
            :aria-label="`Delete ${secret.key}`"
            @click="handleDelete(secret)"
          />
        </div>
      </template>
    </UTable>

    <EnvironmentSecretForm
      v-model:open="formOpen"
      :environment="environment"
      :secret="rotatedSecret"
      @saved="refresh()"
    />
    <ConfirmModal
      v-model:open="deletionOpen"
      :title="`Delete ${deletedSecret?.key}?`"
      :description="`Tests that read it fail against ${environment.name} from then on. Its value cannot be brought back.`"
      confirm-label="Delete"
      :action="deleteSecret"
    />
  </section>
</template>
