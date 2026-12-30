<script setup lang="ts">
/** Authorizes the caller's automatic checks of criteria in a Target Environment. */
const props = defineProps<{
  reviewId: string
  choices: RuleChoice[]
  preselected: string[]
}>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ changed: [] }>()

const toast = useToast()
const { createRule } = useChangeImpact()
const { environments, error: environmentsError } = useTargetEnvironments()

const environmentId = ref<string>()
const selected = ref([...props.preselected])
function toggle(criterionId: string, isSelected: boolean) {
  selected.value = isSelected
    ? [...selected.value, criterionId]
    : selected.value.filter((id) => id !== criterionId)
}

const { failure, saving, submit, dialog } = useSaveForm({
  open,
  errorMessages: checkRuleErrorMessages,
})

async function handleAuthorize() {
  await submit(async () => {
    try {
      await createRule(props.reviewId, {
        environmentId: environmentId.value,
        criterionIds: selected.value,
      })
    } finally {
      emit('changed')
    }
    toast.add({ title: 'Authorized automatic checks', color: 'success' })
    open.value = false
  })
}
</script>

<template>
  <UModal
    v-model:open="open"
    v-bind="dialog"
    title="Authorize automatic checks"
    description="The covering Test Specs may run without asking you each time. A run records no result."
  >
    <template #body>
      <div class="space-y-4">
        <UAlert v-if="failure" role="alert" color="error" variant="subtle" :title="failure" />
        <UAlert
          v-if="environmentsError"
          role="alert"
          color="error"
          variant="subtle"
          title="The Target Environments could not load"
        />
        <UFormField label="Target Environment">
          <USelect
            v-model="environmentId"
            :items="environments?.map(({ id, name }) => ({ label: name, value: id }))"
            placeholder="Choose an environment"
            class="w-full"
          />
        </UFormField>
        <fieldset class="space-y-2">
          <legend class="text-sm font-medium">Criteria</legend>
          <UCheckbox
            v-for="choice in choices"
            :key="choice.criterionId"
            :model-value="selected.includes(choice.criterionId)"
            :label="choice.text"
            :description="choice.reference"
            class="wrap-anywhere"
            @update:model-value="(value) => toggle(choice.criterionId, value === true)"
          />
        </fieldset>
        <UButton
          label="Authorize"
          :loading="saving"
          :disabled="!environmentId || selected.length === 0 || selected.length > maxCheckCriteria"
          @click="handleAuthorize"
        />
      </div>
    </template>
  </UModal>
</template>
