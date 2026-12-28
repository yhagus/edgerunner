<script setup lang="ts">
import { unwrap } from '~/api/api-client'

const props = defineProps<{
  projectId: string
  sourceId: string
  source: 'run' | 'finding'
  revision: string
}>()
const api = useApi()
const { data, error, refresh } = useAsyncData(
  `sharing-eligibility-${props.source}-${props.sourceId}`,
  () =>
    props.source === 'run'
      ? unwrap(
          api.GET('/api/v1/projects/{projectId}/test-runs/{id}/sharing-eligibility', {
            params: { path: { projectId: props.projectId, id: props.sourceId } },
          }),
        )
      : unwrap(
          api.GET('/api/v1/projects/{projectId}/qa-findings/{id}/sharing-eligibility', {
            params: { path: { projectId: props.projectId, id: props.sourceId } },
          }),
        ),
  { watch: [() => props.revision] },
)
const messages: Record<string, string> = {
  sharing_disabled: 'Public sharing is disabled for this Project.',
  not_project_member: 'Only Project Members can share results.',
  publisher_not_permitted: 'Your role or the Project policy does not allow you to share results.',
  related_resource_forbidden:
    'You need access to the related resources before sharing this result.',
  run_unfinished: 'This Test Run must finish before it can be shared.',
  finding_draft: 'Review this draft QA Finding before sharing it.',
}
</script>

<template>
  <div class="rounded-md border border-default p-3 text-sm" aria-label="Sharing eligibility">
    <strong>Sharing</strong>
    <p v-if="error">
      Sharing eligibility could not be checked.
      <button class="underline" @click="refresh()">Retry</button>
    </p>
    <p v-else-if="!data">Checking sharing eligibility…</p>
    <TestRunPublicationDraft
      v-else-if="data.eligible && source === 'run'"
      :project-id="projectId"
      :source-id="sourceId"
    />
    <p v-else-if="data.eligible">Eligible to share. Recipient access is not available yet.</p>
    <p v-else>{{ messages[data.reason] || 'This result cannot be shared.' }}</p>
  </div>
</template>
