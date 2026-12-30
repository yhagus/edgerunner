<script setup lang="ts">
/** Edits the delivery, wording, criteria, priorities and exclusions of a draft. */
const props = defineProps<{ review: AcceptanceReview }>()

const toast = useToast()
const { projectId, updateReview } = useAcceptanceReviews()

const initial = inputOfReview(props.review)
const input = ref(inputOfReview(props.review))
const saved = ref(false)
const hasChanges = computed(
  () => !saved.value && JSON.stringify(input.value) !== JSON.stringify(initial),
)

const priorityItems = Object.entries(businessPriorities).map(([value, { label, icon }]) => ({
  value,
  label,
  icon,
}))

const { failure, form, saving, submit } = useSaveForm({ errorMessages: reviewErrorMessages })

// Errors name entries by their place, which another one takes over.
watch(
  () => [input.value.requirements.length, input.value.exclusions.length],
  () => form.value?.clear(/^(requirements|exclusions)\b/),
)

function changeRequirement(index: number, changes: Partial<ScopeRequirement>) {
  input.value.requirements = input.value.requirements.map((requirement, place) =>
    place === index ? { ...requirement, ...changes } : requirement,
  )
}

function removeRequirement(requirementId: string) {
  input.value.requirements = input.value.requirements.filter(
    (requirement) => requirement.requirementId !== requirementId,
  )
}

function addExclusion() {
  input.value.exclusions.push({ requirementId: '', reference: '', description: '' })
}

async function handleSubmit() {
  await submit(async () => {
    await updateReview(
      props.review.id,
      draftChanges(initial, input.value, props.review.draftVersion),
    )
    toast.add({ title: 'Saved the draft', color: 'success' })
    saved.value = true
    // Lets UnsavedChangesGuard see that nothing is left to lose.
    await nextTick()
    await navigateTo(reviewLink(projectId, props.review.id))
  })
}
</script>

<template>
  <UForm
    ref="form"
    :schema="draftSchema"
    :state="input"
    :validate-on="['change', 'input']"
    class="space-y-6"
    @submit="handleSubmit"
  >
    <UAlert v-if="failure" role="alert" color="error" variant="subtle" :title="failure" />
    <AcceptanceReviewDeliveryFields
      :model-value="input"
      @update:model-value="(delivery) => Object.assign(input, delivery)"
    />

    <fieldset
      v-for="(requirement, index) in input.requirements"
      :key="requirement.requirementId"
      :aria-label="requirement.reference"
      class="space-y-4 rounded-md border border-default p-4"
    >
      <div class="flex flex-wrap items-center justify-between gap-2">
        <p class="font-mono text-sm text-muted">{{ requirement.reference }}</p>
        <div class="flex gap-2">
          <UButton
            label="Exclude"
            :aria-label="`Exclude ${requirement.reference}`"
            color="neutral"
            variant="outline"
            @click="input = excludeRequirement(input, requirement.requirementId)"
          />
          <UButton
            label="Remove"
            :aria-label="`Remove ${requirement.reference}`"
            color="neutral"
            variant="ghost"
            @click="removeRequirement(requirement.requirementId)"
          />
        </div>
      </div>
      <UFormField label="Title" :name="`requirements.${index}.title`">
        <UInput
          :model-value="requirement.title"
          autocomplete="off"
          class="w-full"
          @update:model-value="(title) => changeRequirement(index, { title: String(title) })"
        />
      </UFormField>
      <UFormField label="Description" :name="`requirements.${index}.description`" hint="Optional">
        <UTextarea
          :model-value="requirement.description"
          autoresize
          :rows="2"
          :maxrows="12"
          class="w-full"
          @update:model-value="
            (description) => changeRequirement(index, { description: String(description) })
          "
        />
      </UFormField>
      <UFormField label="Business Priority" :name="`requirements.${index}.priority`">
        <USelect
          :model-value="requirement.priority"
          :items="priorityItems"
          class="w-40"
          @update:model-value="(priority) => changeRequirement(index, { priority })"
        />
      </UFormField>
      <BusinessRequirementCriteriaFields
        :model-value="requirement.criteria"
        :name="`requirements.${index}.criteria`"
        @update:model-value="(criteria) => changeRequirement(index, { criteria })"
      />
    </fieldset>

    <fieldset class="space-y-3">
      <legend class="text-sm font-medium">Exclusions</legend>
      <p class="text-sm text-muted">What this review deliberately does not check.</p>
      <div
        v-for="(exclusion, index) in input.exclusions"
        :key="index"
        class="flex items-start gap-2"
      >
        <span v-if="exclusion.reference" class="pt-1.5 font-mono text-sm text-muted">
          {{ exclusion.reference }}
        </span>
        <UFormField :name="`exclusions.${index}.description`" class="min-w-0 flex-1">
          <UTextarea
            v-model="exclusion.description"
            :aria-label="`Exclusion ${index + 1}`"
            autoresize
            :rows="1"
            :maxrows="8"
            placeholder="What is left out, and why"
            class="w-full"
          />
        </UFormField>
        <UButton
          icon="i-lucide-x"
          color="neutral"
          variant="ghost"
          :aria-label="`Delete exclusion ${index + 1}`"
          @click="input.exclusions.splice(index, 1)"
        />
      </div>
      <UButton
        label="Add exclusion"
        icon="i-lucide-plus"
        color="neutral"
        variant="outline"
        @click="addExclusion"
      />
    </fieldset>

    <UButton type="submit" label="Save draft" :loading="saving" />
    <UnsavedChangesGuard :has-changes="hasChanges" />
  </UForm>
</template>
