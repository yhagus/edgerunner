<script setup lang="ts">
import type { SelectItem } from '@nuxt/ui'

/** Chooses the Target Environment, branches, Auth Profile and model of the next prompt. */
const props = defineProps<{
  environments: TargetEnvironment[]
  /** Undefined while they load. */
  authProfiles: AuthProfileChoice[] | undefined
}>()
const environmentId = defineModel<string>('environmentId', { required: true })
const overrides = defineModel<Record<string, string>>('overrides', { required: true })
const authProfileId = defineModel<string | undefined>('authProfileId', { required: true })
const model = defineModel<string | undefined>('model', { required: true })

const environmentItems = computed(() =>
  props.environments.map(({ id, name }) => ({ value: id, label: name })),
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

const modelItems = computed(
  () => props.authProfiles?.find(({ id }) => id === authProfileId.value)?.allowedModels ?? [],
)
</script>

<template>
  <div class="flex min-w-0 flex-1 flex-wrap items-center gap-1">
    <USelect
      v-model="environmentId"
      :items="environmentItems"
      icon="i-lucide-server"
      variant="ghost"
      placeholder="Target Environment"
      aria-label="Target Environment"
      class="max-w-44"
      :ui="{ content: 'min-w-48' }"
    />
    <ChatBranchOverrides
      v-if="environmentId"
      :key="environmentId"
      v-model="overrides"
      :environment-id="environmentId"
    />
    <UButton
      v-if="authProfiles?.length === 0"
      to="/account/auth-profiles"
      label="Create an Auth Profile"
      icon="i-lucide-key-round"
      color="warning"
      variant="ghost"
    />
    <template v-else>
      <USelect
        v-model="authProfileId"
        :items="authProfileItems"
        icon="i-lucide-key-round"
        variant="ghost"
        placeholder="Auth Profile"
        aria-label="Auth Profile"
        class="max-w-44"
        :ui="{ content: 'min-w-48' }"
      />
      <USelect
        v-if="modelItems.length > 0"
        v-model="model"
        :items="modelItems"
        icon="i-lucide-cpu"
        variant="ghost"
        aria-label="Model"
        class="max-w-52"
        :ui="{ content: 'min-w-48' }"
      />
    </template>
  </div>
</template>
