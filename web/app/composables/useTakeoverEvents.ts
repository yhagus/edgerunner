/**
 * What the events of a Test Run tell about control of its browser, for a page
 * that does not follow the run itself. Undefined while that is not known.
 */
export function useTakeoverEvents(runId: string) {
  const { createEventLink } = useTestRuns()
  const latest = shallowRef<Takeover>()
  const { start } = useLiveStream({
    createLink: () => createEventLink(runId),
    eventTypes: ['takeover', ...finalTestRunEventTypes],
    finalEventTypes: finalTestRunEventTypes,
    onEvent(type, data) {
      const event = testRunEventOf(type, data)
      if (event?.type === 'takeover') latest.value = event
    },
    onReset: () => (latest.value = undefined),
  })
  start()
  return latest
}
