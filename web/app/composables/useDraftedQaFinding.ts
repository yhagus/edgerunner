/** Loads what a link to the form of a new QA Finding names, see `newQaFindingLink`. */
export function useDraftedQaFinding(draft: QaFindingDraft) {
  const { can } = useProjectPermissions()
  const { projectId, listArtifacts, readRun } = useTestRuns()
  const { code, testRunId, artifactIds = [] } = draft
  const readCode = code && can('tracked_repositories:read') ? useLinkedCode(code) : undefined

  async function readEvidence(runId: string): Promise<Partial<QaFindingInput>> {
    const [run, artifacts] = await Promise.all([
      readRun(runId),
      artifactIds.length > 0 ? listArtifacts(runId) : [],
    ])
    return {
      ...linkedTestRun(run),
      artifacts: artifacts.filter(({ id }) => artifactIds.includes(id)).map(linkedArtifact),
    }
  }

  return useAsyncData(
    `qa-finding-draft-${projectId}-${useId()}`,
    async (): Promise<QaFindingInput> => {
      const [reference, evidence] = await Promise.all([
        readCode?.(),
        testRunId && can('test_runs:read') ? readEvidence(testRunId) : {},
      ])
      return {
        ...emptyQaFinding(),
        ...evidence,
        codeReferences: reference ? [reference] : [],
      }
    },
  )
}

/** Returns a function that turns a place in the Repository Explorer into a code reference. */
function useLinkedCode({ repositoryId, commit, ref, path, lines }: DraftedCode) {
  const { branchOf, readRepository } = useRepositoryExplorer(repositoryId)

  return async (): Promise<LinkedCode> => {
    const repository = await readRepository()
    return {
      repositoryId,
      repositoryName: repository.name,
      branch: (await branchOf(ref ?? repository.defaultBranch)) ?? '',
      commit,
      path,
      startLine: lines.start,
      endLine: lines.end,
      available: true,
    }
  }
}
