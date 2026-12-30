<script setup lang="ts">
/** Edits the wording, priority and criteria of a requirement in a scope. */
const requirement = defineModel<ScopeRequirement>({ required: true })
defineProps<{
  /** Where the requirement is in the state of the form, which places its errors. */
  name: string
}>()

const priorityItems = Object.entries(businessPriorities).map(([value, { label, icon }]) => ({
  value,
  label,
  icon,
}))

function change(changes: Partial<ScopeRequirement>) {
  requirement.value = { ...requirement.value, ...changes }
}
</script>

<template>
  <div class="space-y-4">
    <UFormField label="Title" :name="`${name}.title`">
      <UInput
        :model-value="requirement.title"
        autocomplete="off"
        class="w-full"
        @update:model-value="(title) => change({ title: String(title) })"
      />
    </UFormField>
    <UFormField label="Description" :name="`${name}.description`" hint="Optional">
      <UTextarea
        :model-value="requirement.description"
        autoresize
        :rows="2"
        :maxrows="12"
        class="w-full"
        @update:model-value="(description) => change({ description: String(description) })"
      />
    </UFormField>
    <UFormField label="Business Priority" :name="`${name}.priority`">
      <USelect
        :model-value="requirement.priority"
        :items="priorityItems"
        class="w-40"
        @update:model-value="(priority) => change({ priority })"
      />
    </UFormField>
    <BusinessRequirementCriteriaFields
      :model-value="requirement.criteria"
      :name="`${name}.criteria`"
      @update:model-value="(criteria) => change({ criteria })"
    />
  </div>
</template>
