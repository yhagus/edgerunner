<script setup lang="ts">
/** What a Test Run was launched with, as recorded at that moment. */
const props = defineProps<{ run: TestRun }>()

const { can } = useProjectPermissions()

const facts = computed(() => {
  const { environment, files, tags, retries, mode, slowMotionMs, capture } = props.run
  const { authState, durationMs, pausedMs } = props.run
  return [
    { term: 'Mode', text: testRunMode(mode).label },
    ...(slowMotionMs > 0
      ? [{ term: 'Slow motion', text: `${slowMotionMs} ms before each action` }]
      : []),
    ...(authState
      ? [
          {
            term: 'Signed in with',
            text: authState.id ? authState.label : `${authState.label} (deleted)`,
          },
        ]
      : []),
    { term: 'Web base URL', text: environment.webBaseUrl },
    { term: 'API base URL', text: environment.apiBaseUrl },
    { term: 'Test Specs', text: files.join('\n') || 'All' },
    { term: 'Tags', text: tags.join(', ') || 'Any' },
    { term: 'Retries', text: String(retries) },
    { term: 'Recordings', text: captureText(capture) },
    ...(durationMs > 0 ? [{ term: 'Duration', text: durationText(durationMs) }] : []),
    ...(pausedMs > 0
      ? [{ term: 'Paused while somebody had control', text: durationText(pausedMs) }]
      : []),
  ]
})

/** What launched it, by the name that outlives a deletion. */
const origins = computed(() => {
  const { projectId, runPresetId, runPresetName, scheduledRunId, scheduledRunName } = props.run
  return [
    {
      term: 'Run Preset',
      name: runPresetName,
      link: runPresetId && testRunsLink(projectId, { runPresetId }),
    },
    {
      term: 'Scheduled Run',
      name: scheduledRunName,
      link: scheduledRunId && testRunsLink(projectId, { scheduledRunId }),
    },
  ].filter(({ name }) => name)
})
</script>

<template>
  <aside aria-label="Details" class="space-y-5 rounded-md border border-default p-4 text-sm">
    <dl class="space-y-3">
      <div v-for="{ term, name, link } in origins" :key="term">
        <dt class="text-xs text-muted">{{ term }}</dt>
        <dd class="wrap-anywhere">
          <ULink
            v-if="link"
            :to="link"
            :title="`All Test Runs of ${name}`"
            class="text-highlighted hover:underline"
          >
            {{ name }}
          </ULink>
          <template v-else>{{ name }} <span class="text-muted">(deleted)</span></template>
        </dd>
      </div>
      <div>
        <dt class="text-xs text-muted">Target Environment</dt>
        <dd class="wrap-anywhere">
          <ULink
            v-if="run.environment.id && can('target_environments:read')"
            :to="`/projects/${run.projectId}/environments/${run.environment.id}`"
            class="text-highlighted hover:underline"
          >
            {{ run.environment.name }}
          </ULink>
          <template v-else>
            {{ run.environment.name }}
            <span v-if="!run.environment.id" class="text-muted">(deleted)</span>
          </template>
        </dd>
      </div>
      <div v-for="{ term, text } in facts" :key="term">
        <dt class="text-xs text-muted">{{ term }}</dt>
        <dd class="break-words whitespace-pre-line">{{ text }}</dd>
      </div>
      <div v-if="run.assetsCommit">
        <dt class="text-xs text-muted">Commit of the QA Assets</dt>
        <dd>
          <ULink
            v-if="can('qa_assets:read')"
            :to="qaAssetLink(run.projectId, { ref: run.assetsCommit })"
            class="font-mono text-xs text-highlighted hover:underline"
            >{{ shortSha(run.assetsCommit) }}</ULink
          >
          <code v-else class="text-xs">{{ shortSha(run.assetsCommit) }}</code>
        </dd>
      </div>
      <div v-if="run.chatThreadId">
        <dt class="text-xs text-muted">Launched by the agent</dt>
        <dd><ChatThreadReference :thread-id="run.chatThreadId" /></dd>
      </div>
    </dl>
    <TestRunRefs :run="run" />
  </aside>
</template>
