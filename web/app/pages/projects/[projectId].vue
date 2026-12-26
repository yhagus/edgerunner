<script setup lang="ts">
import { unwrap } from '~/api/api-client'

definePageMeta({ permission: 'projects:read', projectWorkspace: true })

const api = useApi()
// Another Project renders this page anew, so its ID is fixed.
const id = String(useRoute().params.projectId)

const {
  data: project,
  error,
  refresh,
} = useAsyncData(`project-${id}`, () =>
  unwrap(api.GET('/api/v1/projects/{id}', { params: { path: { id } } })),
)
provideProject(project)
useHead({ title: () => project.value?.name ?? 'Project' })
</script>

<template>
  <ProjectWorkspace v-if="project">
    <NuxtPage />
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
      @retry="refresh()"
    />
    <div v-else role="status" aria-label="Loading the Project" class="space-y-3">
      <USkeleton class="h-5 w-full max-w-lg" />
      <USkeleton class="h-40 w-full" />
    </div>
  </main>
</template>
