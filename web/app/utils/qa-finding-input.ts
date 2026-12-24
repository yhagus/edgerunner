import type { Schemas } from '~/api/api-client'
import type {
  QaFinding,
  QaFindingArtifact,
  QaFindingCodeReference,
  QaFindingTestRun,
} from './qa-finding'
import type { TestArtifact } from './test-artifact'
import type { TestRun } from './test-run'

export type LinkedCode = Omit<QaFindingCodeReference, 'excerpt' | 'excerptTruncated'>

/** What the form of a QA Finding edits. */
export interface QaFindingInput {
  title: string
  /** Empty until the user chooses one. */
  severity: string
  status: string
  description: string
  steps: string[]
  /** Has an empty ID after the Target Environment was deleted. */
  environment?: { id: string; name: string }
  testRun?: QaFindingTestRun
  artifacts: QaFindingArtifact[]
  codeReferences: LinkedCode[]
}

export function emptyQaFinding(): QaFindingInput {
  return {
    title: '',
    severity: '',
    status: 'open',
    description: '',
    steps: [],
    artifacts: [],
    codeReferences: [],
  }
}

export function inputOfQaFinding(finding: QaFinding): QaFindingInput {
  const { title, severity, status, description, steps, artifacts, codeReferences } = finding
  return {
    title,
    severity,
    status,
    description,
    steps: [...steps],
    environment: finding.environment ?? undefined,
    testRun: finding.testRun ?? undefined,
    artifacts,
    codeReferences,
  }
}

/** What linking a Test Run changes. Its Target Environment becomes that of the finding. */
export function linkedTestRun({
  id,
  mode,
  status,
  createdAt,
  environment,
}: TestRun): Pick<QaFindingInput, 'testRun' | 'environment' | 'artifacts'> {
  return {
    testRun: { id, mode, status, createdAt, available: true },
    environment: { id: environment.id, name: environment.name },
    artifacts: [],
  }
}

export function linkedArtifact({ id, kind, name }: TestArtifact): QaFindingArtifact {
  return { id, kind, name, available: true }
}

/** The request that creates a QA Finding. */
export function newQaFindingBody(input: QaFindingInput) {
  const { title, severity, status, description, steps } = input
  return {
    title,
    severity,
    status,
    description,
    steps,
    // A Test Run brings its own.
    targetEnvironmentId: input.testRun ? '' : (input.environment?.id ?? ''),
    testRunId: input.testRun?.id ?? '',
    artifactIds: input.artifacts.map(({ id }) => id),
    codeReferences: input.codeReferences.map(codeReferenceBody),
  } satisfies Schemas['QaFindingServiceCreateQaFindingBody']
}

/**
 * The request that changes a QA Finding. It names only what the user changed:
 * the API checks a link that is new, but keeps one to something that is gone.
 */
export function qaFindingChanges(
  before: QaFindingInput,
  after: QaFindingInput,
): Schemas['QaFindingServiceUpdateQaFindingBody'] {
  const from = newQaFindingBody(before)
  const to = newQaFindingBody(after)
  const isChanged = (name: keyof typeof to) =>
    JSON.stringify(from[name]) !== JSON.stringify(to[name])
  // A deleted environment and none both have no ID to send, but differ.
  const isEnvironmentChanged = !after.testRun && before.environment?.id !== after.environment?.id
  return {
    ...(isChanged('title') && { title: to.title }),
    ...(isChanged('severity') && { severity: to.severity }),
    ...(isChanged('status') && { status: to.status }),
    ...(isChanged('description') && { description: to.description }),
    ...(isChanged('steps') && { steps: to.steps }),
    ...(isEnvironmentChanged && { targetEnvironmentId: to.targetEnvironmentId }),
    ...(isChanged('testRunId') && { testRunId: to.testRunId }),
    ...(isChanged('artifactIds') && { artifactIds: to.artifactIds }),
    ...(isChanged('codeReferences') && { codeReferences: to.codeReferences }),
  }
}

/** The API recognizes a code reference that the finding already has by all of these. */
function codeReferenceBody(reference: LinkedCode) {
  const { repositoryId, branch, commit, path, startLine, endLine } = reference
  return { repositoryId, branch, commit, path, startLine, endLine }
}
