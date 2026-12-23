<script setup lang="ts">
import { unwrap } from '~/api/api-client'

const api = useApi()
const id = String(useRoute().params.skillId)

const {
  data: skill,
  error,
  refresh,
} = useAsyncData(`skill-${id}`, () =>
  unwrap(api.GET('/api/v1/agent-profile/skills/{id}', { params: { path: { id } } })),
)
</script>

<template>
  <AgentProfileSkillEditor v-if="skill" :skill="skill" />
  <RequestError
    v-else-if="error"
    title="The Skill could not load"
    :error="error"
    @retry="refresh()"
  />
  <div v-else role="status" aria-label="Loading the Skill" class="space-y-3">
    <USkeleton class="h-8 w-full max-w-xs" />
    <USkeleton class="h-64 w-full" />
  </div>
</template>
