<script setup lang="ts">
import { unwrap } from '~/api/api-client'
import { describeError, formErrors } from '~/api/api-error'

/** The Branch Mappings of a Target Environment, one per Tracked Repository. */
const props = defineProps<{ environment: TargetEnvironment }>()

const api = useApi()
const toast = useToast()
const headingId = useId()
// Opening another Target Environment creates this component anew.
const { projectId, id: environmentId } = props.environment

const {
  data: mappings,
  error,
  refresh,
} = useAsyncData(`branch-mappings-${environmentId}`, () =>
  unwrap(
    api.GET('/api/v1/projects/{projectId}/target-environments/{environmentId}/branch-mappings', {
      params: { path: { projectId, environmentId } },
    }),
  ),
)

const savingRepositoryId = ref<string>()

/** Maps the branch, or follows the default branch when there is none. */
async function saveMapping({ repositoryId, repositoryName }: BranchMapping, branch?: string) {
  const path =
    '/api/v1/projects/{projectId}/target-environments/{environmentId}/branch-mappings/{repositoryId}'
  const params = { path: { projectId, environmentId, repositoryId } }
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
      <h3 :id="headingId" class="font-semibold text-highlighted">Branch Mappings</h3>
      <p class="max-w-prose text-sm text-muted">
        The branch of each Tracked Repository that is deployed here. The agent reads that code
        unless a Chat Thread or Test Run names another branch.
      </p>
    </div>

    <RequestError
      v-if="error"
      title="The Branch Mappings could not load"
      :error="error"
      @retry="refresh()"
    />
    <div v-else-if="!mappings" role="status" aria-label="Loading Branch Mappings">
      <USkeleton class="h-24 w-full" />
    </div>
    <UEmpty
      v-else-if="mappings.length === 0"
      variant="outline"
      icon="i-lucide-git-branch"
      title="This Project has no Tracked Repositories"
      description="Register one, then choose which of its branches is deployed here."
      :actions="[
        {
          label: 'Tracked Repositories',
          color: 'neutral',
          variant: 'outline',
          to: `/projects/${projectId}/tracked-repositories`,
        },
      ]"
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
