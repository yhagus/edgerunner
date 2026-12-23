<script setup lang="ts">
import { unwrap } from '~/api/api-client'

/**
 * The frame of an open Project. Each page in `pages/projects/[projectId]/`
 * that declares `navigation: { section: 'project', ... }` is a tab in it and
 * gets the Project from `useProject()`.
 */
definePageMeta({ permission: 'projects:read' })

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
</script>

<template>
  <AppPage :title="project?.name ?? 'Project'">
    <template v-if="project" #toolbar>
      <ProjectTabs />
    </template>

    <NuxtPage v-if="project" />
    <RequestError
      v-else-if="error"
      title="The Project could not load"
      :error="error"
      @retry="refresh()"
    />
    <div v-else role="status" aria-label="Loading the Project" class="space-y-3">
      <USkeleton class="h-5 w-full max-w-lg" />
      <USkeleton class="h-40 w-full" />
    </div>
  </AppPage>
</template>
