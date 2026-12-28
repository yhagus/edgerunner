<script setup lang="ts">
import type { SelectItem } from '@nuxt/ui'

/**
 * Chooses what the next prompt runs with, and how fast the agent's browser works.
 */
const props = defineProps<{
  environments: TargetEnvironment[] | undefined
  /** Undefined while they load. */
  authProfiles: AuthProfileChoice[] | undefined
}>()
const environmentId = defineModel<string>('environmentId', { required: true })
const overrides = defineModel<Record<string, string>>('overrides', { required: true })
const authProfileId = defineModel<string | undefined>('authProfileId', { required: true })
const model = defineModel<string | undefined>('model', { required: true })
const isSlowMotion = defineModel<boolean>('slowMotion', { required: true })

const project = useProject()
const { can, askOwner } = useProjectPermissions()
const { can: canOutsideProjects } = usePermissions()
const environmentItems = computed(() =>
  (props.environments ?? []).map(({ id, name }) => ({ value: id, label: name })),
)

const authProfileItems = computed(() =>
  [authProfileGroup('personal', 'My own'), authProfileGroup('shared', 'Shared')].filter(
    ({ length }) => length > 0,
  ),
)

function authProfileGroup(scope: AuthProfileScope, label: string): SelectItem[] {
  const profiles = (props.authProfiles ?? []).filter((profile) => profile.scope === scope)
  if (profiles.length === 0) return []
  return [{ type: 'label', label }, ...profiles.map(({ id, name }) => ({ value: id, label: name }))]
}

const selectedEnvironment = computed(() =>
  props.environments?.find(({ id }) => id === environmentId.value),
)
const selectedProfile = computed(() =>
  props.authProfiles?.find(({ id }) => id === authProfileId.value),
)
const modelItems = computed(() => selectedProfile.value?.allowedModels ?? [])
const mayCreateEnvironment = computed(() => can('target_environments:create'))
const settingsLabel = computed(() => {
  if (props.environments?.length === 0) {
    return mayCreateEnvironment.value ? 'Set up environment' : 'No environment'
  }
  if (props.authProfiles && !selectedProfile.value)
    return props.authProfiles.length ? 'Choose profile' : 'Set up profile'
  return 'Settings'
})
const hasOverrides = computed(() => Object.keys(overrides.value).length > 0)
const settingsSummary = computed(() =>
  [
    selectedEnvironment.value?.name,
    selectedProfile.value?.name,
    hasOverrides.value && 'Branch overrides',
    isSlowMotion.value && 'Slow motion',
  ]
    .filter(Boolean)
    .join(' · '),
)
</script>

<template>
  <div class="flex min-w-0 flex-1 items-center justify-between gap-2">
    <UPopover :content="{ side: 'top', align: 'start', sideOffset: 10 }">
      <UButton
        icon="i-lucide-sliders-horizontal"
        :label="settingsLabel"
        :title="settingsSummary || 'Prompt settings'"
        :aria-label="
          settingsLabel === 'Settings' ? 'Prompt settings' : `Prompt settings: ${settingsLabel}`
        "
        :color="isSlowMotion || hasOverrides ? 'primary' : 'neutral'"
        variant="ghost"
        class="shrink-0 rounded-full"
      />
      <template #content>
        <div
          class="max-h-[min(80dvh,24rem)] w-72 max-w-[calc(100vw-2rem)] space-y-3 overflow-y-auto p-3"
        >
          <UFormField label="Target environment">
            <p
              v-if="environments?.length === 0 && !mayCreateEnvironment"
              class="text-sm text-muted"
            >
              This Project has none yet. {{ askOwner('add one') }}
            </p>
            <UButton
              v-else-if="environments?.length === 0"
              :to="`/projects/${project.id}/environments`"
              label="Add environment"
              icon="i-lucide-server"
              color="neutral"
              variant="subtle"
            />
            <USelect
              v-else
              v-model="environmentId"
              :items="environmentItems"
              icon="i-lucide-server"
              aria-label="Target Environment"
              class="w-full"
            />
          </UFormField>
          <UFormField label="Auth profile">
            <UButton
              v-if="authProfiles?.length === 0"
              to="/account/auth-profiles"
              :label="
                canOutsideProjects('personal_auth_profiles:create')
                  ? 'Add auth profile'
                  : 'Auth profiles'
              "
              icon="i-lucide-key-round"
              color="neutral"
              variant="subtle"
            />
            <USelect
              v-else
              v-model="authProfileId"
              :items="authProfileItems"
              icon="i-lucide-key-round"
              placeholder="Choose profile"
              aria-label="Auth Profile"
              class="w-full"
            />
          </UFormField>
          <div v-if="environmentId" class="space-y-2 border-t border-default pt-2">
            <ChatBranchOverrides
              :key="environmentId"
              v-model="overrides"
              :environment-id="environmentId"
            />
            <USwitch
              v-if="authProfiles?.length"
              v-model="isSlowMotion"
              label="Slow motion"
              class="px-2 pb-1"
            />
          </div>
        </div>
      </template>
    </UPopover>
    <USelect
      v-if="modelItems.length"
      v-model="model"
      :items="modelItems"
      variant="ghost"
      aria-label="Model"
      placeholder="Model"
      :title="model"
      class="min-w-0 max-w-60 rounded-full text-muted"
      :ui="{ content: 'min-w-48' }"
    />
  </div>
</template>
