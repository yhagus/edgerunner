<script setup lang="ts">
import { describeError } from '~/api/api-error'

/** Chooses where a defect was found. A linked Test Run decides that by itself. */
defineProps<{ isFromTestRun: boolean }>()
/** Has an empty ID after the Target Environment was deleted. */
const environment = defineModel<QaFindingInput['environment']>({ required: true })

/** USelect takes no empty value. */
const noEnvironment = 'none'
const deletedEnvironment = 'deleted'

const { environments, error } = useTargetEnvironments()

const chosen = computed(() =>
  environment.value ? environment.value.id || deletedEnvironment : noEnvironment,
)
const items = computed(() => {
  const existing = (environments.value ?? []).map(({ id, name }) => ({ value: id, label: name }))
  const current = environment.value
  const isListed = existing.some(({ value }) => value === chosen.value)
  return [
    { value: noEnvironment, label: 'Not known' },
    ...(current && !isListed
      ? [{ value: chosen.value, label: current.id ? current.name : `${current.name} (deleted)` }]
      : []),
    ...existing,
  ]
})

function choose(value: string) {
  if (value === chosen.value) return
  const found = environments.value?.find(({ id }) => id === value)
  environment.value = found && { id: found.id, name: found.name }
}
</script>

<template>
  <UFormField
    label="Target Environment"
    name="targetEnvironmentId"
    :help="isFromTestRun ? 'It is the one of the Test Run.' : undefined"
  >
    <USelect
      :model-value="chosen"
      :items="items"
      icon="i-lucide-server"
      :disabled="isFromTestRun"
      class="w-full sm:w-72"
      @update:model-value="choose"
    />
    <p v-if="error" role="alert" class="mt-1 text-sm text-error">
      The Target Environments could not load. {{ describeError(error) }}
    </p>
  </UFormField>
</template>
