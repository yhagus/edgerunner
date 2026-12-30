<script setup lang="ts">
import { formErrors } from '~/api/api-error'

/** Proposes additions, revisions and removals to the Agreed Scope of a review. */
const props = defineProps<{ review: AcceptanceReview; superseded?: ScopeChange }>()

/** The most that the API lists at once. */
const listLimit = 100

const toast = useToast()
const { projectId, proposeScopeChange } = useScopeChanges()
const { listRequirements } = useBusinessRequirements()

const initial = inputOfProposal(props.review, today(), props.superseded)
const input = ref(inputOfProposal(props.review, today(), props.superseded))
const saved = ref(false)
const hasChanges = computed(
  () => !saved.value && JSON.stringify(input.value) !== JSON.stringify(initial),
)
const hasDifference = computed(() => {
  const { additions, removals, revisions } = proposalBody(input.value, props.review)
  return Boolean(additions?.length || removals?.length || revisions?.length)
})

const actionItems = [
  { value: 'keep', label: 'Keep' },
  { value: 'revise', label: 'Revise' },
  { value: 'remove', label: 'Remove' },
]

const search = ref('')
const searchText = useSearchText(
  () => search.value,
  (text) => (search.value = text ?? ''),
)
const {
  data: library,
  error: libraryError,
  refresh: reloadLibrary,
} = useAsyncData(
  `scope-change-library-${projectId}-${props.review.id}`,
  () => listRequirements({ search: search.value || undefined, page: 1, limit: listLimit }),
  { watch: [search] },
)
const inScope = new Set(props.review.scope.requirements.map((one) => one.requirementId))
const addable = computed(() => library.value?.items.filter(({ id }) => !inScope.has(id)))

function toggleAddition(requirementId: string, isChosen: boolean) {
  input.value.additions = isChosen
    ? [...input.value.additions, requirementId]
    : input.value.additions.filter((id) => id !== requirementId)
}

const { failure, form, saving, submit } = useSaveForm({
  errorMessages: scopeChangeErrorMessages,
  fieldErrors: (error) =>
    formErrors(error).map(({ name, message }) => ({
      name: proposalErrorName(name, input.value, props.review),
      message,
    })),
})

async function handleSubmit() {
  await submit(async () => {
    await proposeScopeChange(
      props.review.id,
      proposalBody(input.value, props.review, props.superseded?.id),
    )
    toast.add({ title: 'Proposed the Scope Change', color: 'success' })
    saved.value = true
    // Lets UnsavedChangesGuard see that nothing is left to lose.
    await nextTick()
    await navigateTo({
      path: reviewLink(projectId, props.review.id),
      query: { tab: 'changes' },
    })
  })
}
</script>

<template>
  <UForm
    ref="form"
    :schema="proposalSchema"
    :state="input"
    :validate-on="['change', 'input']"
    class="space-y-6"
    @submit="handleSubmit"
  >
    <UAlert v-if="failure" role="alert" color="error" variant="subtle" :title="failure" />
    <UFormField label="Reason" name="reason">
      <UTextarea v-model="input.reason" autoresize :rows="2" :maxrows="10" class="w-full" />
    </UFormField>
    <UFormField
      label="Business representative"
      name="representative"
      help="Who decides. They need no account."
    >
      <UInput v-model="input.representative" autocomplete="off" class="w-full" />
    </UFormField>
    <UFormField label="Responsible people" name="responsiblePeople" help="One name per line.">
      <UTextarea
        v-model="input.responsiblePeople"
        autoresize
        :rows="2"
        :maxrows="10"
        class="w-full"
      />
    </UFormField>
    <UFormField label="Raised on" name="raisedOn">
      <UInput v-model="input.raisedOn" type="date" :max="today()" class="w-44" />
    </UFormField>

    <fieldset
      v-for="(choice, index) in input.requirements"
      :key="choice.wording.requirementId"
      :aria-label="choice.wording.reference"
      class="space-y-4 rounded-md border border-default p-4"
    >
      <div class="flex flex-wrap items-center justify-between gap-2">
        <p class="min-w-0 wrap-anywhere">
          <span class="font-mono text-sm text-muted">{{ choice.wording.reference }}</span>
          {{ review.scope.requirements[index]?.title }}
        </p>
        <USelect
          v-model="choice.action"
          :items="actionItems"
          :aria-label="`Change to ${choice.wording.reference}`"
          class="w-32"
        />
      </div>
      <AcceptanceReviewRequirementFields
        v-if="choice.action === 'revise'"
        v-model="choice.wording"
        :name="`requirements.${index}.wording`"
      />
    </fieldset>

    <fieldset class="space-y-3">
      <legend class="text-sm font-medium">Additions from the library</legend>
      <UInput
        v-model="searchText"
        type="search"
        icon="i-lucide-search"
        placeholder="Find a reference or title"
        aria-label="Reference or title"
        class="w-72"
      />
      <RequestError
        v-if="libraryError"
        title="The library could not load"
        :error="libraryError"
        @retry="reloadLibrary()"
      />
      <p v-else-if="!addable" role="status">Loading requirements…</p>
      <p v-else-if="addable.length === 0" class="text-sm text-muted">
        No requirements outside the scope found.
      </p>
      <div v-else class="max-h-80 space-y-2 overflow-y-auto">
        <UCheckbox
          v-for="requirement in addable"
          :key="requirement.id"
          :label="`${requirement.reference} ${requirement.title}`"
          :model-value="input.additions.includes(requirement.id)"
          @update:model-value="(value) => toggleAddition(requirement.id, value === true)"
        />
      </div>
      <p v-if="library && library.total > library.items.length" class="text-sm text-muted">
        Showing {{ library.items.length }} of {{ library.total }}. Search to narrow them.
      </p>
    </fieldset>

    <div class="space-y-2">
      <p v-if="!hasDifference" class="text-sm text-muted">
        Add, remove or revise at least one requirement.
      </p>
      <UButton type="submit" label="Propose change" :loading="saving" :disabled="!hasDifference" />
    </div>
    <UnsavedChangesGuard :has-changes="hasChanges" />
  </UForm>
</template>
