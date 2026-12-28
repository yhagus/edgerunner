<script setup lang="ts">
/** Loads the Target Environments for a form that needs one, or says what is missing. */
defineSlots<{ default(props: { environments: TargetEnvironment[] }): unknown }>()

const { environments, error } = useTargetEnvironments()
const projectId = useProject().value.id
const { can, askOwner } = useProjectPermissions()

const mayCreate = computed(() => can('target_environments:create'))
const emptyText = computed(() => {
  const advice = mayCreate.value
    ? 'Add where this product is published first.'
    : askOwner('add where this product is published')
  return `Tests always run against a live deployment. ${advice}`
})
</script>

<template>
  <RequestError
    v-if="error"
    title="The Target Environments could not load"
    :error="error"
    @retry="refreshNuxtData(`environment-choices-${projectId}`)"
  />
  <div v-else-if="!environments" role="status" aria-label="Loading the form">
    <USkeleton class="h-64 w-full" />
  </div>
  <UEmpty
    v-else-if="environments.length === 0"
    variant="outline"
    icon="i-lucide-server"
    title="This Project has no Target Environment yet"
    :description="emptyText"
    :actions="
      mayCreate
        ? [
            {
              label: 'Environments',
              color: 'neutral',
              variant: 'outline',
              to: `/projects/${projectId}/environments`,
            },
          ]
        : []
    "
  />
  <slot v-else :environments="environments" />
</template>
