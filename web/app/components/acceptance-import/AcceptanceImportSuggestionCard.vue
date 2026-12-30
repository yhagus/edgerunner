<script setup lang="ts">
/** One pending suggestion, with where it comes from and what needs a look. */
const input = defineModel<SuggestionInput>({ required: true })
const props = defineProps<{
  suggestion: AcceptanceSuggestion
  /** Where the suggestion is in the state of the form, which places its errors. */
  name: string
  disabled: boolean
}>()
defineEmits<{ reject: [] }>()

const priorityItems = Object.entries(businessPriorities).map(([value, { label, icon }]) => ({
  value,
  label,
  icon,
}))

const heading = computed(() => props.suggestion.title || props.suggestion.description)
const missingText = computed(() =>
  props.suggestion.missingFields.map((field) => missingFieldLabels[field] ?? field).join(', '),
)

function change(changes: Partial<SuggestionInput>) {
  input.value = { ...input.value, ...changes }
}
</script>

<template>
  <article :aria-label="heading" class="space-y-3 rounded-md border border-default p-3">
    <header class="flex flex-wrap items-start justify-between gap-2">
      <UCheckbox
        :model-value="input.isSelected"
        :label="`Select ${input.kind}`"
        @update:model-value="(isSelected) => change({ isSelected: isSelected === true })"
      />
      <div class="flex flex-wrap items-center gap-2">
        <UBadge
          v-if="suggestion.basis === 'inferred'"
          color="warning"
          variant="subtle"
          label="Inferred from product behaviour"
        />
        <UBadge v-else color="success" variant="subtle" label="Documented" />
        <UButton
          label="Reject"
          icon="i-lucide-x"
          color="neutral"
          variant="ghost"
          :disabled="disabled"
          @click="$emit('reject')"
        />
      </div>
    </header>
    <p class="text-sm wrap-anywhere text-muted">Source: {{ suggestion.source || 'not given' }}</p>
    <p v-if="missingText" class="text-sm text-warning">Missing: {{ missingText }}</p>
    <p v-if="suggestion.duplicateReference" class="text-sm text-warning">
      {{ duplicateReferenceTexts[suggestion.duplicateReference] }}
    </p>

    <UFormField v-if="input.kind === 'exclusion'" label="Left out" :name="`${name}.description`">
      <UTextarea
        :model-value="input.description"
        autoresize
        :rows="2"
        :maxrows="8"
        class="w-full"
        @update:model-value="(description) => change({ description: String(description) })"
      />
    </UFormField>
    <template v-else>
      <div class="grid gap-3 sm:grid-cols-3">
        <UFormField label="Business Area" :name="`${name}.businessArea`">
          <UInput
            :model-value="input.businessArea"
            autocomplete="off"
            class="w-full"
            @update:model-value="(businessArea) => change({ businessArea: String(businessArea) })"
          />
        </UFormField>
        <UFormField
          label="Reference"
          :name="`${name}.reference`"
          hint="Optional"
          help="Left empty, one is generated."
        >
          <UInput
            :model-value="input.reference"
            autocomplete="off"
            class="w-full"
            @update:model-value="(reference) => change({ reference: String(reference) })"
          />
        </UFormField>
        <UFormField label="Business Priority" :name="`${name}.priority`">
          <USelect
            :model-value="input.priority || undefined"
            :items="priorityItems"
            placeholder="Choose one"
            class="w-full"
            @update:model-value="(priority) => change({ priority: String(priority) })"
          />
        </UFormField>
      </div>
      <UFormField label="Title" :name="`${name}.title`">
        <UInput
          :model-value="input.title"
          autocomplete="off"
          class="w-full"
          @update:model-value="(title) => change({ title: String(title) })"
        />
      </UFormField>
      <UFormField label="Description" :name="`${name}.description`" hint="Optional">
        <UTextarea
          :model-value="input.description"
          autoresize
          :rows="2"
          :maxrows="12"
          class="w-full"
          @update:model-value="(description) => change({ description: String(description) })"
        />
      </UFormField>
      <BusinessRequirementCriteriaFields
        :model-value="input.criteria"
        :name="`${name}.criteria`"
        @update:model-value="(criteria) => change({ criteria })"
      />
    </template>
  </article>
</template>
