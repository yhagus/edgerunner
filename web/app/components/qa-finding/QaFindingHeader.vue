<script setup lang="ts">
/** Names a QA Finding and who wrote it, and lets the user export, edit or delete it. */
const props = defineProps<{ finding: QaFinding }>()

const toast = useToast()
const { can } = useProjectPermissions()
const { deleteFinding, projectId } = useQaFindings()

const deletionOpen = ref(false)

async function handleDelete() {
  await deleteFinding(props.finding.id)
  toast.add({ title: 'Deleted the QA Finding', color: 'success' })
  await navigateTo(qaFindingsLink(projectId))
}
</script>

<template>
  <header class="flex flex-wrap items-start justify-between gap-3">
    <div class="min-w-0 space-y-1">
      <h2 class="text-lg font-semibold wrap-anywhere text-highlighted">{{ finding.title }}</h2>
      <p class="flex flex-wrap items-center gap-2 text-sm text-muted">
        <QaFindingBadge :severity="finding.severity" />
        <QaFindingBadge :status="finding.status" />
        <span>
          Created <NuxtTime :datetime="finding.createdAt" relative numeric="auto" title />
          {{ qaFindingAuthor(finding) }}
          <QaAssetChatThread v-if="finding.chatThreadId" :thread-id="finding.chatThreadId" />
          <template v-else-if="finding.origin === 'agent'">in a deleted Chat Thread</template>
        </span>
      </p>
    </div>
    <div class="flex flex-wrap gap-2">
      <QaFindingExport :finding-id="finding.id" />
      <UButton
        v-if="can('qa_findings:update')"
        label="Edit"
        icon="i-lucide-pencil"
        color="neutral"
        variant="outline"
        :to="`${qaFindingLink(projectId, finding.id)}/edit`"
      />
      <UButton
        v-if="can('qa_findings:delete')"
        label="Delete"
        icon="i-lucide-trash-2"
        color="error"
        variant="outline"
        @click="deletionOpen = true"
      />
    </div>
    <ConfirmModal
      v-model:open="deletionOpen"
      title="Delete this QA Finding?"
      description="Its description, steps and copies of the code are deleted for everyone. To keep them, set the status to Dismissed instead. The Test Run and its Test Artifacts stay."
      confirm-label="Delete QA Finding"
      :action="handleDelete"
    />
  </header>
</template>
