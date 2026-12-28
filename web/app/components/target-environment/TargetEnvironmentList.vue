<script setup lang="ts">
/** The Target Environments of a Project, to open, create, edit and delete. */
defineProps<{ environments: TargetEnvironment[] }>()
const emit = defineEmits<{
  create: []
  edit: [environment: TargetEnvironment]
  delete: [environment: TargetEnvironment]
}>()

const { can, askOwner } = useProjectPermissions()

const emptyText = computed(() => {
  const advice = can('target_environments:create')
    ? 'Add where this product is published, such as dev and stg.'
    : askOwner('add where this product is published')
  return `${advice} Tests always run against a live deployment.`
})
</script>

<template>
  <div class="space-y-4">
    <div class="flex items-end justify-between gap-4 max-sm:flex-col max-sm:items-start">
      <p class="max-w-prose text-sm text-muted">
        Published deployments that tests run against, each with its branches and secrets.
      </p>
      <UButton
        v-if="can('target_environments:create')"
        class="shrink-0"
        label="Create Target Environment"
        icon="i-lucide-plus"
        @click="emit('create')"
      />
    </div>

    <UEmpty
      v-if="environments.length === 0"
      variant="outline"
      icon="i-lucide-server"
      title="No Target Environments yet"
      :description="emptyText"
    />
    <ul v-else role="list" class="divide-y divide-default rounded-md border border-default">
      <TargetEnvironmentItem
        v-for="environment in environments"
        :key="environment.id"
        :environment="environment"
        @edit="emit('edit', environment)"
        @delete="emit('delete', environment)"
      />
    </ul>
  </div>
</template>
