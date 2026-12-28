import { useTimeoutPoll } from '@vueuse/core'
import { apiErrorOf } from '~/api/api-error'

/** Slow enough for a whole team behind one address to stay below the API's request limit. */
const pollIntervalMilliseconds = 5_000

/**
 * One Test Run of the open Project, kept up to date by its live events until
 * it is over. The API's record counts: events only fill the time until it is
 * read again.
 */
export function useTestRun(runId: string) {
  const { cancelRun, createEventLink, projectId, readRun } = useTestRuns()

  const readLatest = keepLastAnswer(readRun)
  const {
    data: record,
    error,
    refresh,
  } = useAsyncData(`test-run-${projectId}-${runId}`, () => readLatest(runId))

  // An administrator who is removed goes on reading the run, so nothing is refused.
  const refreshProject = useProjectRefresh()
  watch(
    () => record.value?.canControl,
    (canControl, couldControl) => {
      if (couldControl && canControl === false) void refreshProject()
    },
  )

  const progress = shallowRef(noTestRunProgress)
  /** Changes whenever the results of the tests may have. */
  const resultsVersion = ref(0)

  const { status: streamStatus, start } = useLiveStream({
    createLink: () => createEventLink(runId),
    eventTypes: testRunEventTypes,
    finalEventTypes: finalTestRunEventTypes,
    onEvent: handleEvent,
    onReset() {
      progress.value = noteMissedEvents(progress.value)
      resultsVersion.value += 1
      void refresh()
    },
  })
  // A run that is over has no events that its record does not have.
  watch(
    record,
    (run) => {
      if (run && isActiveTestRun(run)) start()
    },
    { immediate: true },
  )

  // Without a stream, or when the end could not be read at once.
  const { pause, resume } = useTimeoutPoll(refresh, pollIntervalMilliseconds, { immediate: false })
  const needsPolling = computed(
    () =>
      record.value !== undefined &&
      isActiveTestRun(record.value) &&
      (streamStatus.value === 'ended' || streamStatus.value === 'refused'),
  )
  watch(needsPolling, (isNeeded) => (isNeeded ? resume() : pause()))

  function handleEvent(type: string, data: unknown) {
    const event = testRunEventOf(type, data)
    if (!event) return
    progress.value = applyTestRunEvent(progress.value, event)
    if (event.type === 'test_started' || event.type === 'test_finished') resultsVersion.value += 1
    if (event.type !== 'run_finished') return
    resultsVersion.value += 1
    void refresh()
  }

  const run = computed((): TestRun | undefined => {
    if (!record.value || !isActiveTestRun(record.value)) return record.value
    const { startedAt, counts, preview, waitingForRunnerSince } = progress.value
    return {
      ...record.value,
      ...(waitingForRunnerSince && { waitingForRunnerSince }),
      ...(startedAt && { status: 'running', startedAt }),
      // The stream begins with the past, which the record is ahead of.
      preview: laterPreviewState(record.value.preview, preview),
      ...(counts && endedTests(counts) >= endedTests(record.value.counts) && { counts }),
    }
  })

  async function cancel() {
    try {
      record.value = await cancelRun(runId)
    } catch (failure) {
      if (apiErrorOf(failure)?.code === 'TEST_RUN_FINISHED') await refresh()
      throw failure
    }
  }

  return {
    run,
    progress: computed(() => progress.value),
    resultsVersion: computed(() => resultsVersion.value),
    streamStatus,
    error,
    refresh,
    cancel,
  }
}
