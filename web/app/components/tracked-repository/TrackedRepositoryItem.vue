<script setup lang="ts">
import type { DropdownMenuItem } from '@nuxt/ui'
import { describeError } from '~/api/api-error'

/** One Tracked Repository in the list of its Project, with its sync state. */
const props = defineProps<{
  repository: TrackedRepository
  /** Name of its Git Credential, for users who may see it. */
  gitCredentialName?: string
}>()
const emit = defineEmits<{ syncRequested: []; edit: []; delete: [] }>()

const api = useApi()
const toast = useToast()
const { can, askOwner } = useProjectPermissions()
const headingId = useId()

const syncProblem = computed(
  () => props.repository.syncError && describeSyncError(props.repository.syncError),
)

const syncAdvice = computed(() =>
  can('tracked_repositories:update') ? syncProblem.value?.advice : askOwner('look into it'),
)

const hasDetails = computed(() => {
  const { lastSyncedAt, gitCredentialId, sshHostKeyFingerprint } = props.repository
  return Boolean(lastSyncedAt || gitCredentialId || sshHostKeyFingerprint)
})

const requestingSync = ref(false)

async function handleSync() {
  const { id, projectId, name } = props.repository
  requestingSync.value = true
  try {
    await api.POST('/api/v1/projects/{projectId}/tracked-repositories/{id}/sync', {
      params: { path: { projectId, id } },
      body: {},
    })
  } catch (error) {
    toast.add({
      title: `${name} could not sync`,
      description: describeError(error),
      color: 'error',
    })
  } finally {
    requestingSync.value = false
  }
  emit('syncRequested')
}

const actions = computed(() => {
  const items: DropdownMenuItem[] = []
  if (can('tracked_repositories:update')) {
    items.push({ label: 'Edit', icon: 'i-lucide-pencil', onSelect: () => emit('edit') })
  }
  if (can('tracked_repositories:delete')) {
    items.push({
      label: 'Delete',
      icon: 'i-lucide-trash-2',
      color: 'error',
      onSelect: () => emit('delete'),
    })
  }
  return items
})
</script>

<template>
  <li :aria-labelledby="headingId" class="space-y-3 p-4">
    <div class="flex items-start justify-between gap-4">
      <div class="min-w-0 space-y-1">
        <div class="flex flex-wrap items-center gap-x-2 gap-y-1">
          <h2 :id="headingId" class="font-medium wrap-anywhere text-highlighted">
            {{ repository.name }}
          </h2>
          <TrackedRepositorySyncStatus :sync-status="repository.syncStatus" />
        </div>
        <p class="font-mono text-xs break-all text-muted">{{ repository.remoteUrl }}</p>
      </div>
      <div class="flex shrink-0 items-center gap-1">
        <UButton
          v-if="can('tracked_repositories:sync')"
          label="Sync now"
          :aria-label="`Sync ${repository.name} now`"
          icon="i-lucide-refresh-cw"
          color="neutral"
          variant="outline"
          :disabled="isSyncing(repository)"
          :loading="requestingSync"
          :ui="{ label: 'max-sm:hidden' }"
          @click="handleSync"
        />
        <UDropdownMenu v-if="actions.length > 0" :items="actions" :content="{ align: 'end' }">
          <UButton
            icon="i-lucide-ellipsis"
            color="neutral"
            variant="ghost"
            :aria-label="`Actions for ${repository.name}`"
          />
        </UDropdownMenu>
      </div>
    </div>

    <UAlert
      v-if="syncProblem"
      color="error"
      variant="subtle"
      icon="i-lucide-circle-alert"
      :title="syncProblem.title"
      :description="syncAdvice"
      :ui="{ description: 'max-w-prose' }"
    />

    <dl v-if="hasDetails" class="flex flex-wrap gap-x-8 gap-y-2 text-sm">
      <template v-if="repository.lastSyncedAt">
        <div>
          <dt class="text-xs text-muted">Last synced</dt>
          <dd><NuxtTime :datetime="repository.lastSyncedAt" relative numeric="auto" title /></dd>
        </div>
        <div>
          <dt class="text-xs text-muted">Commit</dt>
          <dd class="font-mono text-xs leading-5" :title="repository.lastSyncedCommit">
            {{ shortSha(repository.lastSyncedCommit) }}
          </dd>
        </div>
        <div>
          <dt class="text-xs text-muted">Default branch</dt>
          <dd class="font-mono text-xs leading-5 break-all">{{ repository.defaultBranch }}</dd>
        </div>
      </template>
      <div v-if="repository.gitCredentialId">
        <dt class="text-xs text-muted">Git Credential</dt>
        <dd class="wrap-anywhere">{{ gitCredentialName ?? 'In use' }}</dd>
      </div>
      <div v-if="repository.sshHostKeyFingerprint" class="min-w-0">
        <dt class="text-xs text-muted">Trusted SSH host key</dt>
        <dd class="font-mono text-xs leading-5 break-all">
          {{ repository.sshHostKeyFingerprint }}
        </dd>
        <dd class="text-xs text-muted">Compare it with the fingerprint your Git host publishes.</dd>
      </div>
    </dl>
  </li>
</template>
