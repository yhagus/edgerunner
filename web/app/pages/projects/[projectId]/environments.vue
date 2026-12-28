<script setup lang="ts">
import { unwrap } from '~/api/api-client'

/**
 * Lists the Target Environments of a Project. While one is open, its page in
 * `environments/` takes the place of the list and gets it as a prop.
 */
definePageMeta({
  permission: 'target_environments:read',
  navigation: {
    section: 'project',
    label: 'Target Environments',
    icon: 'i-lucide-server',
    order: 70,
  },
})

const api = useApi()
const toast = useToast()
const route = useRoute()
const projectId = useProject().value.id

const {
  data: environments,
  error,
  refresh,
} = useAsyncData(`target-environments-${projectId}`, () =>
  unwrap(
    api.GET('/api/v1/projects/{projectId}/target-environments', {
      params: { path: { projectId } },
    }),
  ),
)

const openId = computed(() => route.params.environmentId)
const openEnvironment = computed(() => environments.value?.find(({ id }) => id === openId.value))

const formOpen = ref(false)
const editedEnvironment = ref<TargetEnvironment>()
const deletionOpen = ref(false)
const deletedEnvironment = ref<TargetEnvironment>()

function openForm(environment?: TargetEnvironment) {
  editedEnvironment.value = environment
  formOpen.value = true
}

function handleDelete(environment: TargetEnvironment) {
  deletedEnvironment.value = environment
  deletionOpen.value = true
}

async function deleteEnvironment() {
  if (!deletedEnvironment.value) return
  const { id, name } = deletedEnvironment.value
  await api.DELETE('/api/v1/projects/{projectId}/target-environments/{id}', {
    params: { path: { projectId, id } },
  })
  await refresh()
  toast.add({ title: `Deleted ${name}`, color: 'success' })
}
</script>

<template>
  <div>
    <RequestError
      v-if="error"
      title="The Target Environments could not load"
      :error="error"
      @retry="refresh()"
    />
    <div v-else-if="!environments" role="status" aria-label="Loading Target Environments">
      <USkeleton class="h-32 w-full" />
    </div>
    <TargetEnvironmentList
      v-else-if="!openId"
      :environments="environments"
      @create="openForm()"
      @edit="openForm"
      @delete="handleDelete"
    />
    <NuxtPage
      v-else-if="openEnvironment"
      :environment="openEnvironment"
      @edit="openForm(openEnvironment)"
    />
    <UEmpty
      v-else
      variant="naked"
      icon="i-lucide-server-off"
      title="This Target Environment no longer exists"
      :actions="[
        {
          label: 'All Target Environments',
          color: 'neutral',
          variant: 'outline',
          to: `/projects/${projectId}/environments`,
        },
      ]"
    />

    <TargetEnvironmentForm
      v-model:open="formOpen"
      :project-id="projectId"
      :environment="editedEnvironment"
      @saved="refresh()"
    />
    <ConfirmModal
      v-model:open="deletionOpen"
      :title="`Delete ${deletedEnvironment?.name}?`"
      description="Its Branch Mappings, Environment Secrets and Browser Auth States are deleted with it. The secret values and the browser sessions are nowhere else on this platform. Run Presets for it cannot run until they get another Target Environment. The deployment itself stays as it is."
      confirm-label="Delete"
      :action="deleteEnvironment"
    />
  </div>
</template>
