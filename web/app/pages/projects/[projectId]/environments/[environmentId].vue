<script setup lang="ts">
/** One Target Environment with its Branch Mappings, Environment Secrets and Browser Auth States. */
defineProps<{ environment: TargetEnvironment }>()
const emit = defineEmits<{ edit: [] }>()

definePageMeta({ permission: 'target_environments:read' })

const { can } = useProjectPermissions()
</script>

<template>
  <div class="space-y-8">
    <header class="space-y-3">
      <UButton
        :to="`/projects/${environment.projectId}/environments`"
        label="All Target Environments"
        icon="i-lucide-arrow-left"
        color="neutral"
        variant="link"
        class="-ml-2.5"
      />
      <div class="flex items-start justify-between gap-4">
        <div class="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1">
          <h2 class="text-lg font-semibold wrap-anywhere text-highlighted">
            {{ environment.name }}
          </h2>
          <UBadge v-if="environment.isDefault" label="Default" color="neutral" variant="subtle" />
        </div>
        <UButton
          v-if="can('target_environments:update')"
          label="Edit"
          icon="i-lucide-pencil"
          color="neutral"
          variant="outline"
          @click="emit('edit')"
        />
      </div>
      <TargetEnvironmentUrls :environment="environment" />
    </header>

    <BranchMappingList :environment="environment" />
    <EnvironmentSecretList v-if="can('environment_secrets:read')" :environment="environment" />
    <BrowserAuthStateList v-if="can('browser_auth_states:read')" :environment="environment" />
  </div>
</template>
