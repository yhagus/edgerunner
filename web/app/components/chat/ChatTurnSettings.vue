<script setup lang="ts">
import type { SelectItem } from '@nuxt/ui'

/**
 * Chooses what the next prompt runs with, and how fast the agent's browser works.
 * All fits in one row, unless that is very narrow: a second one would move the
 * prompt while the user types and the agent opens its browser. Beside that browser
 * the icons make room for the names.
 */
const props = defineProps<{
  environments: TargetEnvironment[]
  /** Undefined while they load. */
  authProfiles: AuthProfileChoice[] | undefined
}>()
const environmentId = defineModel<string>('environmentId', { required: true })
const overrides = defineModel<Record<string, string>>('overrides', { required: true })
const authProfileId = defineModel<string | undefined>('authProfileId', { required: true })
const model = defineModel<string | undefined>('model', { required: true })
const isSlowMotion = defineModel<boolean>('slowMotion', { required: true })

const selectUi = {
  base: '@sm:@max-2xl:ps-1.5 @sm:@max-2xl:pe-6',
  leading: '@sm:@max-2xl:hidden',
  trailing: '@sm:@max-2xl:pe-1',
  content: 'min-w-48',
}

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
  <div class="flex min-w-0 flex-1 flex-wrap items-center gap-1 @sm:flex-nowrap [&>button]:min-w-0">
    <USelect
      v-model="environmentId"
      :items="environmentItems"
      icon="i-lucide-server"
      variant="ghost"
      placeholder="Target Environment"
      aria-label="Target Environment"
      class="max-w-44 shrink-0 @sm:max-w-24 @2xl:max-w-44"
      :ui="selectUi"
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
        :ui="selectUi"
      />
      <USelect
        v-if="modelItems.length > 0"
        v-model="model"
        :items="modelItems"
        icon="i-lucide-cpu"
        variant="ghost"
        aria-label="Model"
        class="max-w-52"
        :ui="selectUi"
      />
    </template>
    <UButton
      icon="i-lucide-turtle"
      :color="isSlowMotion ? 'primary' : 'neutral'"
      :variant="isSlowMotion ? 'soft' : 'ghost'"
      :aria-pressed="isSlowMotion"
      title="Slow motion: the agent's browser waits half a second before each action, so that you can follow it."
      class="shrink-0"
      @click="isSlowMotion = !isSlowMotion"
    >
      <span class="@sm:@max-2xl:sr-only">Slow<span class="@max-sm:sr-only"> motion</span></span>
    </UButton>
  </div>
</template>
