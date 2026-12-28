<script setup lang="ts">
import type { DropdownMenuItem } from '@nuxt/ui'
import type { Schemas } from '~/api/api-client'
import { unwrap } from '~/api/api-client'

type Project = Schemas['ProjectView']

definePageMeta({
  permission: 'projects:read',
  navigation: { section: 'general', label: 'Projects', icon: 'i-lucide-folder', order: 10 },
  middleware: (to) => {
    const { isAdministrator } = usePermissions()
    if (projectScopeOf(to.query) !== 'all' || isAdministrator.value) return
    return abortNavigation(createError({ status: 403, message: 'No access', fatal: true }))
  },
})

const pageSize = 20

const api = useApi()
const route = useRoute()
const router = useRouter()
const toast = useToast()
const { can } = usePermissions()
const { change } = useQueryChanges()

// The URL holds the list, search and page, so that a reload or link restores them.
const scope = computed(() => projectScopeOf(route.query))
const search = computed(() => queryText(route.query.search))
const page = computed(() => queryPage(route.query))

const searchInput = useSearchText(
  () => search.value,
  (text) => void change({ search: text }),
)

const { data, error, status, refresh } = useAsyncData(
  'projects',
  () => {
    const query = { scope: scope.value, search: search.value, page: page.value, limit: pageSize }
    return unwrap(api.GET('/api/v1/projects', { params: { query } }))
  },
  { watch: [scope, search, page] },
)

/** The last page that has Projects, when the shown one lies behind it, as after a deletion. */
const pageToReturnTo = computed(() => {
  if (!data.value || data.value.items.length > 0 || data.value.total === 0) return undefined
  return Math.ceil(data.value.total / pageSize)
})
watch(pageToReturnTo, (lastPage) => {
  if (lastPage) void router.replace({ query: { ...route.query, page: lastPage } })
})
const isLoading = computed(() => status.value === 'pending' || pageToReturnTo.value !== undefined)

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

function projectActions(project: Project): DropdownMenuItem[] {
  const actions: DropdownMenuItem[] = []
  if (hasProjectPermission(project, 'projects:update')) {
    actions.push({ label: 'Edit', icon: 'i-lucide-pencil', onSelect: () => handleEdit(project) })
  }
  if (hasProjectPermission(project, 'projects:delete')) {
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
  <AppPage :title="scope === 'all' ? 'All Projects' : 'Projects'">
    <template #actions>
      <UButton
        v-if="can('projects:create')"
        label="Create Project"
        icon="i-lucide-plus"
        @click="handleCreate"
      />
    </template>
    <template #toolbar>
      <ProjectScopeNavigation :scope="scope" />
    </template>

    <p v-if="scope === 'all'" class="text-sm text-muted">
      The Projects of every user. You can look at those that are not shared with you, but not take
      part in them.
    </p>
    <UInput
      v-model="searchInput"
      type="search"
      icon="i-lucide-search"
      placeholder="Search by name or short name"
      aria-label="Search Projects"
      class="w-full sm:max-w-xs"
    />

    <RequestError
      v-if="error"
      title="The Projects could not load"
      :error="error"
      @retry="refresh()"
    />
    <p v-else-if="isLoading" role="status" class="text-sm text-muted">Loading Projects…</p>
    <ProjectListEmpty
      v-else-if="!data?.items.length"
      :scope="scope"
      :search="search"
      @clear-search="searchInput = ''"
    />
    <ul
      v-else
      aria-label="Projects"
      class="grid grid-cols-[repeat(auto-fill,minmax(min(100%,18rem),1fr))] gap-4"
    >
      <li
        v-for="project in data.items"
        :key="project.id"
        class="group relative flex min-w-0 flex-col gap-3 rounded-xl border border-default p-4 transition-colors hover:border-accented hover:bg-elevated/40"
      >
        <div class="flex items-start gap-3">
          <UIcon name="i-lucide-folder" class="mt-0.5 size-5 shrink-0 text-primary" />
          <div class="min-w-0 flex-1">
            <h2 class="font-semibold wrap-anywhere text-highlighted">
              <NuxtLink
                :to="`/projects/${project.id}`"
                class="outline-none after:absolute after:inset-0 after:rounded-xl focus-visible:after:ring-2 focus-visible:after:ring-primary"
              >
                {{ project.name }}
              </NuxtLink>
            </h2>
            <p class="font-mono text-xs wrap-anywhere text-muted">{{ project.slug }}</p>
          </div>
          <UDropdownMenu
            v-if="projectActions(project).length"
            :items="projectActions(project)"
            :content="{ align: 'end' }"
          >
            <UButton
              class="relative -mt-1 -me-1"
              icon="i-lucide-ellipsis"
              color="neutral"
              variant="ghost"
              :aria-label="`Actions for ${project.name}`"
            />
          </UDropdownMenu>
        </div>
        <p v-if="project.description" class="line-clamp-2 text-sm wrap-anywhere text-default">
          {{ project.description }}
        </p>
        <p v-if="project.access.relationship !== 'owner'" class="text-xs wrap-anywhere text-muted">
          {{ projectOwnerLabel(project) }}
        </p>
        <div class="mt-auto flex items-center justify-between gap-2 pt-2 text-xs text-muted">
          <span>Created <NuxtTime :datetime="project.createdAt" date-style="medium" /></span>
          <UIcon name="i-lucide-arrow-right" class="size-4 group-hover:text-primary" />
        </div>
      </li>
    </ul>

    <div
      v-if="!error && data && data.total > pageSize"
      class="flex items-center justify-between gap-4"
    >
      <p class="text-sm text-muted">{{ data.total }} Projects</p>
      <UPagination
        :page="page"
        :total="data.total"
        :items-per-page="pageSize"
        :to="(target) => ({ query: { ...route.query, page: target } })"
      />
    </div>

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
