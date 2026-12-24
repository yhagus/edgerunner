<script setup lang="ts">
/** The Test Artifacts of one kind, as links to their viewer. */
const props = defineProps<{ group: TestArtifactGroup; projectId: string; runId: string }>()

const headingId = useId()

/** A run can leave a thousand files. */
const shownAtFirst = 20
const showsAll = ref(false)
const shown = computed(() =>
  showsAll.value ? props.group.artifacts : props.group.artifacts.slice(0, shownAtFirst),
)
</script>

<template>
  <section :aria-labelledby="headingId" class="space-y-2">
    <h3 :id="headingId" class="flex items-center gap-2 text-sm font-medium text-highlighted">
      <UIcon :name="group.icon" class="size-4 text-muted" />
      {{ group.label }}
    </h3>
    <ul
      role="list"
      :aria-labelledby="headingId"
      class="divide-y divide-default rounded-md border border-default"
    >
      <li v-for="artifact in shown" :key="artifact.id" class="flex items-center gap-3 px-3 py-1">
        <ULink
          :to="testArtifactLink(projectId, runId, artifact.id)"
          class="min-w-0 flex-1 text-sm break-all text-highlighted hover:underline"
        >
          {{ testArtifactTitle(artifact) }}
        </ULink>
        <span class="shrink-0 text-xs text-muted tabular-nums">{{ byteSize(artifact.size) }}</span>
        <TestArtifactDownload :artifact="artifact" compact />
      </li>
    </ul>
    <UButton
      v-if="shown.length < group.artifacts.length"
      :label="`Show all ${group.artifacts.length}`"
      color="neutral"
      variant="ghost"
      @click="showsAll = true"
    />
  </section>
</template>
