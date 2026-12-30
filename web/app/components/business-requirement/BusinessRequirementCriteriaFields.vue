<script setup lang="ts">
/** Edits the Acceptance Criteria of a requirement, in order. */
const criteria = defineModel<AcceptanceCriterion[]>({ required: true })
const props = withDefaults(
  defineProps<{
    /** Where the criteria are in the state of the form, which places their errors. */
    name?: string
  }>(),
  { name: 'criteria' },
)

/** The API's limit, see api/project/v1/business_requirement.proto. */
const maxCriteria = 50

const fields = useTemplateRef('fields')

async function handleAdd() {
  criteria.value = [...criteria.value, { id: '', text: '', mandatory: true, wordingRevision: 0 }]
  await nextTick()
  const inputs = fields.value?.querySelectorAll('textarea')
  inputs?.item(inputs.length - 1).focus()
}

function change(index: number, changes: Partial<AcceptanceCriterion>) {
  criteria.value = criteria.value.map((criterion, place) =>
    place === index ? { ...criterion, ...changes } : criterion,
  )
}

function moveUp(index: number) {
  const moved = criteria.value.slice(index, index + 1)
  criteria.value = criteria.value.toSpliced(index, 1).toSpliced(index - 1, 0, ...moved)
}

function remove(index: number) {
  criteria.value = criteria.value.toSpliced(index, 1)
}
</script>

<template>
  <fieldset ref="fields" class="space-y-3">
    <legend class="text-sm font-medium">Acceptance Criteria</legend>
    <p class="text-sm text-muted">
      Conditions anybody can observe. The requirement is met only when every mandatory one is.
    </p>
    <!-- New criteria have no ID yet, so their place is what tells them apart. -->
    <div
      v-for="(criterion, index) in criteria"
      :key="index"
      role="group"
      :aria-label="`Criterion ${index + 1}`"
      class="flex items-start gap-2"
    >
      <span aria-hidden="true" class="w-5 pt-1.5 text-end text-sm text-muted tabular-nums">
        {{ index + 1 }}.
      </span>
      <div class="min-w-0 flex-1 space-y-1">
        <UFormField :name="`${props.name}.${index}.text`">
          <UTextarea
            :model-value="criterion.text"
            :aria-label="`Criterion ${index + 1}`"
            autoresize
            :rows="1"
            :maxrows="8"
            class="w-full"
            @update:model-value="(text) => change(index, { text })"
          />
        </UFormField>
        <UCheckbox
          :model-value="criterion.mandatory"
          label="Mandatory"
          @update:model-value="(mandatory) => change(index, { mandatory: mandatory === true })"
        />
      </div>
      <UButton
        icon="i-lucide-arrow-up"
        color="neutral"
        variant="ghost"
        :disabled="index === 0"
        :aria-label="`Move criterion ${index + 1} up`"
        @click="moveUp(index)"
      />
      <UButton
        icon="i-lucide-x"
        color="neutral"
        variant="ghost"
        :aria-label="`Remove criterion ${index + 1}`"
        @click="remove(index)"
      />
    </div>
    <UFormField :name="props.name">
      <UButton
        label="Add criterion"
        icon="i-lucide-plus"
        color="neutral"
        variant="outline"
        :disabled="criteria.length >= maxCriteria"
        @click="handleAdd"
      />
    </UFormField>
  </fieldset>
</template>
