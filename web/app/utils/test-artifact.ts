import type { Schemas } from '~/api/api-client'

export type TestArtifact = Schemas['TestArtifactView']

/** The Test Artifact with the output of Playwright and the tests. */
export const runLogName = 'run.log'

/** The platform cuts run.log here. A larger text is only offered as a download. */
const maxShownTextBytes = 10 * 1024 * 1024

export type TestArtifactViewer = 'report' | 'trace' | 'video' | 'screenshot' | 'text' | 'none'

/** How the dashboard can show a Test Artifact. Tests write these files, so nothing is trusted. */
export function viewerOf({
  kind,
  contentType,
  size,
}: Pick<TestArtifact, 'kind' | 'contentType' | 'size'>): TestArtifactViewer {
  const [mediaType = ''] = contentType.split(';', 1)
  if (kind === 'report' && mediaType === 'text/html') return 'report'
  if (kind === 'trace') return 'trace'
  if (mediaType.startsWith('video/')) return 'video'
  if (mediaType.startsWith('image/')) return 'screenshot'
  const isText = mediaType.startsWith('text/') || mediaType === 'application/json'
  return isText && size <= maxShownTextBytes ? 'text' : 'none'
}

/** Whether it has pictures, from which the platform cannot remove Environment Secrets. */
export function canShowSecrets(artifact: TestArtifact): boolean {
  return ['report', 'trace', 'video', 'screenshot'].includes(viewerOf(artifact))
}

export interface TestArtifactGroup {
  label: string
  icon: string
  artifacts: TestArtifact[]
}

const groups = [
  { kinds: ['report'], label: 'Reports', icon: 'i-lucide-file-chart-column' },
  { kinds: ['trace'], label: 'Traces', icon: 'i-lucide-route' },
  { kinds: ['video'], label: 'Videos', icon: 'i-lucide-video' },
  { kinds: ['screenshot'], label: 'Screenshots', icon: 'i-lucide-image' },
  { kinds: ['log', 'agent_log'], label: 'Logs', icon: 'i-lucide-scroll-text' },
] as const

/** Sorts Test Artifacts by kind, the most telling ones first. Leaves out empty groups. */
export function groupTestArtifacts(stored: readonly TestArtifact[]): TestArtifactGroup[] {
  const isHtmlReport = (artifact: TestArtifact) => viewerOf(artifact) === 'report'
  const artifacts = stored.toSorted((a, b) => Number(isHtmlReport(b)) - Number(isHtmlReport(a)))
  const known = new Set<string>(groups.flatMap(({ kinds }) => kinds))
  return [
    ...groups.map(({ kinds, label, icon }) => ({
      label,
      icon,
      artifacts: artifacts.filter(({ kind }) => kinds.some((other) => other === kind)),
    })),
    {
      label: 'Other files',
      icon: 'i-lucide-file',
      artifacts: artifacts.filter(({ kind }) => !known.has(kind)),
    },
  ].filter((group) => group.artifacts.length > 0)
}

/**
 * Whether it belongs to a private Chat Thread. The API lists it only to the
 * creator of the thread, and refuses it as evidence in a QA Finding.
 */
export function isPrivateArtifact({ kind }: Pick<TestArtifact, 'kind'>): boolean {
  return kind === 'agent_log'
}

/** Some files have a generic name, so this says what they are. */
export function testArtifactTitle(artifact: TestArtifact): string {
  if (isPrivateArtifact(artifact)) return 'Agent transcript'
  return viewerOf(artifact) === 'report' ? 'Playwright report' : artifact.name
}
