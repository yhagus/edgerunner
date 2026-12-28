import { randomUUID } from 'node:crypto'
import { cp } from 'node:fs/promises'
import { expect } from '@playwright/test'
import type { APIRequestContext } from '@playwright/test'
import type { components } from '../../app/api/schema.gen'
import { sharedPlatform } from './platform'
import { createProject } from './projects'
import { runnerRequests, scriptRunner, signalRunner } from './runner'
import type { RunnerScript } from './runner'
import { createTargetEnvironment } from './target-environments'

type Schemas = components['schemas']
type Outcome = 'passed' | 'failed' | 'skipped' | 'flaky'

/** One step of a scripted Playwright run, see Step in internal/runner/fake/script.go. */
type Step = Record<string, unknown>

/** Playwright found this many tests. */
export function testsFound(total: number): Step {
  return { progress: { kind: 'begin', total } }
}

interface FakeTest {
  title: string
  file?: string
  line?: number
  /** Counts from 0. */
  attempt?: number
}

function described({ title, file = 'tests/browser/cart.spec.ts', line = 3 }: FakeTest) {
  return { id: `id of ${title}`, title, file, line }
}

export function testStarted(test: FakeTest): Step {
  return { progress: { kind: 'test', attempt: test.attempt ?? 0, ...described(test) } }
}

/** The last attempt at a test ended. */
export function testEnded(test: FakeTest & { error?: string }, status: Outcome): Step {
  const { attempt = 0, error } = test
  const outcome = { status, final: true, durationMs: 1200, attempt, error }
  return { progress: { kind: 'test_end', ...described(test), ...outcome } }
}

/**
 * Creates a Project with a Target Environment. The tag selects the script of
 * its Test Runs, so a run without it passes one test.
 */
export async function createTestRunStage(adminApi: APIRequestContext, runnerDirectory: string) {
  const project = await createProject(adminApi)
  const environment = await createTargetEnvironment(adminApi, project.id, {
    name: 'stg',
    isDefault: true,
  })
  const tag = `@run-${randomUUID().slice(0, 8)}`
  const apiPath = `/api/v1/projects/${project.id}/test-runs`

  return {
    project,
    environment,
    tag,
    path: `/projects/${project.id}/test-runs`,
    /** Says what the runs with the tag do. */
    script: (playwright: Step[], more: Pick<RunnerScript, 'authState' | 'sessionUnknown'> = {}) =>
      scriptRunner(runnerDirectory, { match: tag, playwright, ...more }),
    signal: (name: string) => signalRunner(runnerDirectory, `${tag.slice(1)}-${name}`),
    /** A step that waits for `signal(name)`. */
    waitFor: (name: string): Step => ({ waitFor: `${tag.slice(1)}-${name}` }),

    /**
     * Launches a run with the tag. Only the user of `launcherApi` can control it,
     * by default the administrator.
     */
    async launch(
      body: Schemas['TestRunServiceCreateTestRunBody'] = {},
      launcherApi: APIRequestContext = adminApi,
    ) {
      const data = {
        targetEnvironmentId: environment.id,
        mode: 'ui_headless',
        tags: [tag],
        ...body,
      }
      const created = await launcherApi.post(apiPath, { data })
      expect(created.status(), await created.text()).toBe(201)
      const run: Schemas['TestRunView'] = await created.json()
      return { ...run, path: `/projects/${project.id}/test-runs/${run.id}` }
    },
    async waitUntilOver(id: string) {
      const read = async () => (await (await adminApi.get(`${apiPath}/${id}`)).json()).status
      await expect.poll(read).not.toMatch(/queued|running/)
    },
    async artifacts(id: string): Promise<Schemas['TestArtifactView'][]> {
      return (await adminApi.get(`${apiPath}/${id}/artifacts`)).json()
    },
    /**
     * Puts the files of the sample run where Playwright leaves its own. A
     * script can write only text, so it has to wait for a signal meanwhile.
     */
    async leaveSampleFiles() {
      await cp(sharedPlatform().sampleRunDirectory, await artifactsDirectory(), { recursive: true })
    },
  }

  /** The folder that the container of the run has at /artifacts. */
  async function artifactsDirectory(): Promise<string> {
    let source: string | undefined
    await expect(async () => {
      const [request] = await runnerRequests(runnerDirectory, tag)
      source = request?.mounts.find(({ target }) => target === '/artifacts')?.source
      expect(source).toBeTruthy()
    }).toPass({ intervals: [100] })
    return source ?? ''
  }
}

/** Runs the sample test, whose real report, trace, video and screenshot the run then has. */
export async function createSampleTestRun(adminApi: APIRequestContext, runnerDirectory: string) {
  const stage = await createTestRunStage(adminApi, runnerDirectory)
  const sample = { title: 'adds up the cart', file: 'tests/browser/cart.spec.ts', line: 16 }
  await stage.script([
    testsFound(1),
    testStarted(sample),
    { stdout: 'Running 1 test using 1 worker' },
    stage.waitFor('files'),
    testEnded({ ...sample, error: 'Error: expect(locator).toHaveText(expected) failed' }, 'failed'),
  ])
  const run = await stage.launch()
  await stage.leaveSampleFiles()
  await stage.signal('files')
  await stage.waitUntilOver(run.id)
  const artifacts = await stage.artifacts(run.id)
  return {
    ...stage,
    run,
    /** The page of the Test Artifact that `matches`. */
    artifactPath(matches: (artifact: Schemas['TestArtifactView']) => boolean): string {
      const artifact = artifacts.find(matches)
      expect(artifact, JSON.stringify(artifacts)).toBeDefined()
      return `${run.path}/artifacts/${artifact?.id}`
    },
  }
}
