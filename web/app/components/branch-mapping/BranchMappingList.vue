<script setup lang="ts">
import { describeError, formErrors } from '~/api/api-error'

/** The Branch Mappings of a Target Environment, one per Tracked Repository. */
const props = defineProps<{ environment: TargetEnvironment }>()

const api = useApi()
const toast = useToast()
const { can, askOwner } = useProjectPermissions()
const headingId = useId()
// Opening another Target Environment creates this component anew.
const { projectId, id: targetEnvironmentId } = props.environment

const { mappings, error, refresh } = useBranchMappings(targetEnvironmentId)

const mayAddRepository = computed(() => can('tracked_repositories:create'))
const emptyText = computed(() =>
  mayAddRepository.value
    ? 'Add a repository to choose its default branch for this environment.'
    : askOwner('add a repository'),
)

const savingRepositoryId = ref<string>()

/** Maps the branch, or follows the default branch when there is none. */
async function saveMapping({ repositoryId, repositoryName }: BranchMapping, branch?: string) {
  const path =
    '/api/v1/projects/{projectId}/target-environments/{targetEnvironmentId}/branch-mappings/{repositoryId}'
  const params = { path: { projectId, targetEnvironmentId, repositoryId } }
  savingRepositoryId.value = repositoryId
  try {
    if (branch === undefined) await api.DELETE(path, { params })
    else await api.PUT(path, { params, body: { branch } })
    await refresh()
    toast.add({
      title: branch
        ? `${repositoryName} is mapped to ${branch}`
        : `${repositoryName} follows its default branch`,
      color: 'success',
    })
  } catch (failure) {
    toast.add({
      title: `The branch of ${repositoryName} did not change`,
      description: formErrors(failure)[0]?.message ?? describeError(failure),
      color: 'error',
    })
  } finally {
    savingRepositoryId.value = undefined
  }
}
</script>

<template>
  <section :aria-labelledby="headingId" class="space-y-3">
    <div class="space-y-1">
      <h3 :id="headingId" class="font-semibold text-highlighted">Default branches</h3>
      <p class="max-w-prose text-sm text-muted">
        Chats and test runs use these branches for {{ environment.name }} unless you choose another
        branch.
        <template v-if="can('target_environments:update')">
          Changes save automatically and do not deploy code.
        </template>
      </p>
    </div>

    <RequestError
      v-if="error"
      title="Default branches could not load"
      :error="error"
      @retry="refresh()"
    />
    <div v-else-if="!mappings" role="status" aria-label="Loading default branches">
      <USkeleton class="h-24 w-full" />
    </div>
    <UEmpty
      v-else-if="mappings.length === 0"
      variant="outline"
      icon="i-lucide-git-branch"
      title="This Project has no Tracked Repositories"
      :description="emptyText"
      :actions="
        mayAddRepository
          ? [
              {
                label: 'Remote Repository',
                color: 'neutral',
                variant: 'outline',
                to: `/projects/${projectId}/tracked-repositories`,
              },
            ]
          : []
      "
    />
    <ul
      v-else
      role="list"
      :aria-labelledby="headingId"
      class="divide-y divide-default rounded-md border border-default"
    >
      <BranchMappingItem
        v-for="mapping in mappings"
        :key="mapping.repositoryId"
        :project-id="projectId"
        :mapping="mapping"
        :saving="savingRepositoryId === mapping.repositoryId"
        @choose="(branch) => saveMapping(mapping, branch)"
        @follow-default="saveMapping(mapping)"
      />
    </ul>
  </section>
</template>
