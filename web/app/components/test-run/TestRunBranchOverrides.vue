<script setup lang="ts">
/**
 * Shows which ref of each Tracked Repository a Test Run records, and overrides
 * them for this run. Key it by environment.
 */
const props = defineProps<{ environmentId: string }>()
/** Can start with the overrides of an earlier Test Run. */
const overrides = defineModel<BranchOverrides>({ required: true })

const headingId = useId()
const branches = useBranchMappings(props.environmentId)

const missingRepositoriesText = ref<string>()
watch(
  branches.mappings,
  (mappings) => {
    if (!mappings) return
    const known = overridesOf(mappings, overrides.value)
    const missing = Object.keys(overrides.value).length - Object.keys(known).length
    if (missing === 0) return
    overrides.value = known
    missingRepositoriesText.value =
      missing === 1
        ? 'A Tracked Repository is no longer in this Project, so its ref is left out.'
        : `${missing} Tracked Repositories are no longer in this Project, so their refs are left out.`
  },
  { immediate: true },
)

const inheritedRefs = Object.entries(overrides.value).map(([repositoryId, name]) => ({
  repositoryId,
  name,
  hasRef: useRepositoryExplorer(repositoryId).hasRef,
}))
/** Refs of the earlier Test Run that were deleted since. */
const { data: goneRefs } = useAsyncData(`gone-refs-${useId()}`, async () => {
  const refs = await Promise.all(
    inheritedRefs.map(async ({ repositoryId, name, hasRef }) => ({
      repositoryId,
      name,
      // The launch works without knowing.
      exists: await hasRef(name).catch(() => true),
    })),
  )
  return refs.filter(({ exists }) => !exists)
})

function noteOf({ repositoryId, branch, status, source }: BranchMapping) {
  const override = overrides.value[repositoryId]
  if (override && isGone(repositoryId, override)) {
    const text = `${refLabel(override)} no longer exists. Without another ref, no commit is recorded`
    return { text, isWarning: true }
  }
  if (override) {
    return { text: `Instead of ${branch || 'the default branch'}, for this Test Run only` }
  }
  if (status === 'not_synced') return { text: 'Not synced yet, so it is recorded without a commit' }
  if (status === 'missing') {
    return { text: 'The mapped branch is missing, so it is recorded without a commit' }
  }
  return { text: isMapped({ source }) ? 'From the Branch Mapping' : 'The default branch' }
}

function isGone(repositoryId: string, name: string): boolean {
  return Boolean(
    goneRefs.value?.some((gone) => gone.repositoryId === repositoryId && gone.name === name),
  )
}
</script>

<template>
  <section :aria-labelledby="headingId" class="space-y-2">
    <div>
      <h3 :id="headingId" class="text-sm font-medium">Code under test</h3>
      <p class="max-w-prose text-sm text-muted">
        Recorded with the result, so that you know which code was tested. This does not deploy
        anything: the tests run against whatever the Target Environment has.
      </p>
    </div>
    <p v-if="missingRepositoriesText" role="status" class="flex items-start gap-1.5 text-sm">
      <UIcon name="i-lucide-triangle-alert" class="mt-0.5 shrink-0 text-warning" />
      {{ missingRepositoriesText }}
    </p>
    <BranchMappingOverrides
      v-model="overrides"
      :branches="branches"
      noun="Ref"
      label="Code under test"
      empty-text="This Project has no Tracked Repository."
    >
      <template #note="{ mapping }">
        <UIcon
          v-if="noteOf(mapping).isWarning"
          name="i-lucide-triangle-alert"
          class="align-text-bottom text-warning"
        />
        {{ noteOf(mapping).text }}
      </template>
    </BranchMappingOverrides>
  </section>
</template>
