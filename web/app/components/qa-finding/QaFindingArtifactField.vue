<script setup lang="ts">
import { describeError } from '~/api/api-error'

/** Chooses Test Artifacts of the linked Test Run. Key it by Test Run. */
const props = defineProps<{ testRun: QaFindingTestRun }>()
const artifacts = defineModel<QaFindingArtifact[]>({ required: true })

/** The API's limit, see api/project/v1/qa_finding.proto. */
const maxArtifacts = 50

const { listArtifacts } = useTestRuns()
const { data: stored, error } = useAsyncData(`qa-finding-artifacts-${props.testRun.id}`, async () =>
  props.testRun.available
    ? (await listArtifacts(props.testRun.id)).filter((artifact) => !isPrivateArtifact(artifact))
    : [],
)

const chosenIds = computed(() => artifacts.value.map(({ id }) => id))
const items = computed(() =>
  groupTestArtifacts(stored.value ?? []).flatMap(({ icon, artifacts: grouped }) =>
    grouped.map((artifact) => ({
      value: artifact.id,
      label: testArtifactTitle(artifact),
      icon,
      disabled: artifacts.value.length >= maxArtifacts && !chosenIds.value.includes(artifact.id),
    })),
  ),
)

function handleChoice(ids: string[]) {
  const kept = artifacts.value.filter(({ id }) => ids.includes(id))
  const added = (stored.value ?? []).filter(
    ({ id }) => ids.includes(id) && !chosenIds.value.includes(id),
  )
  artifacts.value = [...kept, ...added.map(linkedArtifact)]
}

function remove(id: string) {
  artifacts.value = artifacts.value.filter((artifact) => artifact.id !== id)
}
</script>

<template>
  <div class="space-y-2">
    <UFormField label="Test Artifacts" name="artifactIds">
      <USelectMenu
        v-if="items.length > 0"
        :model-value="chosenIds"
        multiple
        :items="items"
        value-key="value"
        icon="i-lucide-package"
        :search-input="{ placeholder: 'Find a Test Artifact' }"
        virtualize
        class="w-full sm:w-96"
        @update:model-value="handleChoice"
      >
        {{ artifacts.length > 0 ? `${artifacts.length} chosen` : 'Choose Test Artifacts' }}
      </USelectMenu>
      <p v-else-if="error" role="alert" class="text-sm text-error">
        The Test Artifacts could not load. {{ describeError(error) }}
      </p>
      <p v-else-if="stored" class="text-sm text-muted">
        This Test Run has no stored Test Artifact.
      </p>
    </UFormField>
    <ul
      v-if="artifacts.length > 0"
      role="list"
      aria-label="Chosen Test Artifacts"
      class="divide-y divide-default rounded-md border border-default"
    >
      <li
        v-for="(artifact, index) in artifacts"
        :key="artifact.id"
        class="flex items-center gap-2 py-0.5 ps-3 pe-1"
      >
        <UFormField :name="`artifactIds.${index}`" class="min-w-0 flex-1 text-sm">
          <span class="break-all">{{ artifact.name }}</span>
          <span v-if="!artifact.available" class="text-muted"> (expired)</span>
        </UFormField>
        <UButton
          icon="i-lucide-x"
          color="neutral"
          variant="ghost"
          :aria-label="`Remove ${artifact.name}`"
          @click="remove(artifact.id)"
        />
      </li>
    </ul>
  </div>
</template>
