<script setup lang="ts">
import type { Schemas } from '~/api/api-client'
import { unwrap } from '~/api/api-client'

definePageMeta({ permission: 'projects:read', projectWorkspace: true })

const api = useApi()
const route = useRoute()
// Another Project renders this page anew, so its ID is fixed.
const id = String(route.params.projectId)

const readLatest = keepLastAnswer((projectId: string) =>
  unwrap(api.GET('/api/v1/projects/{id}', { params: { path: { id: projectId } } })),
)
let latest: Schemas['ProjectView'] | undefined

const {
  data: project,
  error,
  refresh,
} = useAsyncData(`project-${id}`, async () => {
  const answer = await readLatest(id)
  // The same object, so that a reload without news makes nothing below load again.
  if (JSON.stringify(answer) !== JSON.stringify(latest)) latest = answer
  return latest
})
/** Runs again for a call during a request, whose answer may be older than the news. */
const reload = coalesce(() => refresh())
provideProject(project, reload)
useRuntimeHook('project:refusal', (projectId) => {
  if (projectId === id) void reload()
})

/**
 * The workspace sets up the user's chats once. An administrator who becomes the
 * owner gains them, and one who is removed loses them, so the workspace starts anew.
 */
const workspaceKey = computed(() =>
  project.value && hasProjectPermission(project.value, 'chat_threads:read') ? 'chats' : 'no-chats',
)

/** The global middleware knows only the roles of the user, not their access to this Project. */
const mayOpenPage = computed(() =>
  route.matched.every(
    ({ meta: { permission } }) =>
      !permission || !project.value || hasProjectPermission(project.value, permission),
  ),
)
useHead({ title: () => project.value?.name ?? 'Project' })
</script>

<template>
  <ProjectWorkspace v-if="project" :key="workspaceKey">
    <NuxtPage v-if="mayOpenPage" />
    <UEmpty
      v-else
      variant="naked"
      class="flex-1"
      icon="i-lucide-lock"
      title="You do not have access to this page"
      description="Your access to this Project does not include it."
    />
  </ProjectWorkspace>
  <main v-else id="content" tabindex="-1" class="flex-1 space-y-4 p-4 sm:p-6 outline-none">
    <UButton
      to="/projects"
      icon="i-lucide-arrow-left"
      label="Projects"
      color="neutral"
      variant="ghost"
    />
    <RequestError
      v-if="error"
      title="The Project could not load"
      :error="error"
      @retry="reload()"
    />
    <div v-else role="status" aria-label="Loading the Project" class="space-y-3">
      <USkeleton class="h-5 w-full max-w-lg" />
      <USkeleton class="h-40 w-full" />
    </div>
  </main>
</template>
