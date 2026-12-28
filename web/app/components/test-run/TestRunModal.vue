<script setup lang="ts">
const props = defineProps<{
  run: TestRun
  result?: TestRunResult
  video?: TestArtifact
  watching?: boolean
}>()
const open = ref(false)
const screen = useTemplateRef('screen')
const title = computed(
  () =>
    props.result?.title ??
    (props.run.mode === 'exploratory' ? 'Browser exploration' : testRunSelection(props.run)),
)
const failure = computed(() => plainText(props.result?.error ?? '').trim())
</script>

<template>
  <Teleport v-if="video && (watching || screen)" :to="screen ?? 'body'" :disabled="!screen">
    <div class="w-full space-y-2">
      <TestArtifactSecretsNotice />
      <TestArtifactVideo
        :key="video.id"
        :artifact="video"
        :class="screen ? 'h-[55dvh] [&_video]:size-full' : 'max-h-[40dvh]'"
      />
    </div>
  </Teleport>
  <UModal
    v-model:open="open"
    :title="title"
    :description="`${testRunMode(run.mode).label} on ${run.environment.name}`"
    :ui="{
      content: 'sm:max-w-[min(94vw,90rem)]',
      title: 'wrap-anywhere',
      description: 'wrap-anywhere',
    }"
  >
    <UButton
      label="Details"
      icon="i-lucide-maximize-2"
      color="neutral"
      variant="outline"
      size="sm"
    />
    <template #body>
      <div class="grid items-start gap-5 lg:grid-cols-[minmax(0,1fr)_18rem]">
        <div class="min-w-0 space-y-4">
          <div class="flex flex-wrap items-center gap-3 text-sm">
            <template v-if="result">
              <UBadge
                v-bind="
                  testResultStatuses[
                    isTestResultStatus(result.status) ? result.status : 'interrupted'
                  ]
                "
                variant="subtle"
              />
              <span v-if="result.durationMs > 0">{{ durationText(result.durationMs) }}</span>
              <span
                >{{ result.attempts }} {{ result.attempts === 1 ? 'attempt' : 'attempts' }}</span
              >
            </template>
            <template v-else>
              <TestRunStatusBadge :run="run" />
              <TestRunSummary :counts="run.counts" />
              <UButton
                class="ms-auto"
                label="Open run"
                trailing-icon="i-lucide-arrow-up-right"
                size="sm"
                color="neutral"
                variant="ghost"
                :to="testRunLink(run.projectId, run.id)"
              />
            </template>
          </div>
          <template v-if="result">
            <p class="font-mono text-sm break-all">
              {{ result.file }}{{ result.line > 0 ? ':' + result.line : '' }}
            </p>
            <pre
              v-if="failure"
              tabindex="0"
              class="overflow-auto rounded-md bg-elevated p-3 font-mono text-sm whitespace-pre-wrap"
              >{{ failure }}</pre>
          </template>
          <template v-else>
            <div v-if="video" ref="screen" />
            <TestRunFailure v-if="run.failure" :run="run" :failure="run.failure" />
            <TestRunResults
              v-if="run.mode !== 'exploratory'"
              :run="run"
              :version="endedTests(run.counts)"
            />
            <TestRunArtifacts v-if="!isActiveTestRun(run)" :run="run" />
          </template>
        </div>
        <TestRunDetails :run="run" />
      </div>
    </template>
  </UModal>
</template>
