/** The Test Artifacts of a Test Run that have not expired. There are none before it is over. */
export function useTestRunArtifacts(run: () => TestRun) {
  const { listArtifacts } = useTestRuns()
  const { id } = run()
  const isOver = computed(() => !isActiveTestRun(run()))
  return useAsyncData(
    `test-run-artifacts-${id}`,
    async () => (isOver.value ? await listArtifacts(id) : []),
    { watch: [isOver] },
  )
}
