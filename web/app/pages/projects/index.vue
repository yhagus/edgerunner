<script setup lang="ts">
import type { DropdownMenuItem, TableColumn } from '@nuxt/ui'
import type { Schemas } from '~/api/api-client'
import { unwrap } from '~/api/api-client'

type Project = Schemas['ProjectView']

definePageMeta({
  permission: 'projects:read',
  navigation: { section: 'workspace', label: 'Projects', icon: 'i-lucide-folder', order: 10 },
})

const api = useApi()
const toast = useToast()
const { can } = usePermissions()

const {
  data: projects,
  error,
  status,
  refresh,
} = useAsyncData('projects', () => unwrap(api.GET('/api/v1/projects')), { default: () => [] })

const wideOnly = { class: { th: 'hidden md:table-cell', td: 'hidden md:table-cell' } }
const columns: TableColumn<Project>[] = [
  { accessorKey: 'name', header: 'Name', meta: { class: { td: 'w-full whitespace-normal' } } },
  { accessorKey: 'createdAt', header: 'Created', meta: wideOnly },
  { id: 'actions', header: () => h('span', { class: 'sr-only' }, 'Actions') },
]

const formOpen = ref(false)
const editedProject = ref<Project>()
const deletionOpen = ref(false)
const deletedProject = ref<Project>()

function handleCreate() {
  editedProject.value = undefined
  formOpen.value = true
}

function handleEdit(project: Project) {
  editedProject.value = project
  formOpen.value = true
}

function handleDelete(project: Project) {
  deletedProject.value = project
  deletionOpen.value = true
}

async function deleteProject() {
  if (!deletedProject.value) return
  const { id, name } = deletedProject.value
  await api.DELETE('/api/v1/projects/{id}', { params: { path: { id } } })
  await refresh()
  toast.add({ title: `Deleted ${name}`, color: 'success' })
}

function rowActions(project: Project): DropdownMenuItem[] {
  const actions: DropdownMenuItem[] = []
  if (can('projects:update')) {
    actions.push({ label: 'Edit', icon: 'i-lucide-pencil', onSelect: () => handleEdit(project) })
  }
  if (can('projects:delete')) {
    actions.push({
      label: 'Delete',
      icon: 'i-lucide-trash-2',
      color: 'error',
      onSelect: () => handleDelete(project),
    })
  }
  return actions
}
</script>

<template>
  <AppPage title="Projects">
    <template #actions>
      <UButton
        v-if="can('projects:create')"
        label="Create Project"
        icon="i-lucide-plus"
        @click="handleCreate"
      />
    </template>

    <RequestError
      v-if="error"
      title="The Projects could not load"
      :error="error"
      @retry="refresh()"
    />
    <UTable
      v-else
      :data="projects"
      :columns="columns"
      :loading="status === 'pending'"
      :get-row-id="(project) => project.id"
      caption="Projects"
      class="rounded-md border border-default"
    >
      <template #loading>Loading Projects…</template>
      <template #empty>
        <UEmpty
          variant="naked"
          icon="i-lucide-folder"
          title="No Projects yet"
          description="A Project holds the Tracked Repositories and QA Assets of one product under test."
        />
      </template>
      <template #name-cell="{ row: { original: project } }">
        <p class="flex flex-wrap items-baseline gap-x-2">
          <ULink
            :to="`/projects/${project.id}`"
            class="font-medium wrap-anywhere text-highlighted hover:underline"
          >
            {{ project.name }}
          </ULink>
          <span class="font-mono text-xs break-all text-muted">{{ project.slug }}</span>
        </p>
        <p v-if="project.description" class="line-clamp-2 max-w-prose text-muted">
          {{ project.description }}
        </p>
      </template>
      <template #createdAt-cell="{ row: { original: project } }">
        <NuxtTime :datetime="project.createdAt" date-style="medium" />
      </template>
      <template #actions-cell="{ row: { original: project } }">
        <div class="flex justify-end">
          <UDropdownMenu
            v-if="rowActions(project).length > 0"
            :items="rowActions(project)"
            :content="{ align: 'end' }"
          >
            <UButton
              icon="i-lucide-ellipsis"
              color="neutral"
              variant="ghost"
              :aria-label="`Actions for ${project.name}`"
            />
          </UDropdownMenu>
        </div>
      </template>
    </UTable>

    <ProjectForm v-model:open="formOpen" :project="editedProject" @saved="refresh()" />
    <ConfirmModal
      v-model:open="deletionOpen"
      :title="`Delete ${deletedProject?.name}?`"
      description="Its Tracked Repositories with their synced branches, its Target Environments with their Environment Secrets and Browser Auth States, its Chat Threads with all prompts and answers, its Test Runs with their results and Test Artifacts, its Run Presets, its Scheduled Runs with their webhooks, its QA Findings, and all of its QA Assets with their commit history are deleted with it. The Chat Threads, Test Runs, Run Presets, Scheduled Runs, QA Findings and QA Assets exist only here, and secret values and browser sessions cannot be shown to copy them, so nobody can bring them back. The remote Git repositories stay as they are."
      confirm-label="Delete Project"
      :action="deleteProject"
    />
  </AppPage>
</template>
