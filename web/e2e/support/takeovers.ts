import { expect } from '@playwright/test'
import type { APIRequestContext, Page } from '@playwright/test'
import type { components } from '../../app/api/schema.gen'
import type { Account } from './accounts'
import { livePreview } from './live-preview'
import { shareProject } from './projects'
import { createTestRunStage, testEnded, testStarted, testsFound } from './test-runs'

type Schemas = components['schemas']

interface ControllableRunOptions {
  /** Who launches the run, and so the only one who can control it. */
  launcherApi?: APIRequestContext
  /** Members of the Project besides those that `createProject` adds. */
  members?: Account[]
  /** What saving its session captures, by default one cookie and one entry in the storage. */
  authState?: Record<string, unknown>
}

/**
 * Launches a run in a visible browser. It is red and busy with an action until the
 * signal `acted`, then blue until `over`. It belongs to the administrator unless
 * the options say otherwise.
 */
export async function launchControllableRun(
  adminApi: APIRequestContext,
  runnerDirectory: string,
  { launcherApi = adminApi, members = [], authState }: ControllableRunOptions = {},
) {
  const stage = await createTestRunStage(adminApi, runnerDirectory)
  await shareProject(adminApi, stage.project.id, ...members)
  const signingIn = { title: 'signs in' }
  const steps = [
    testsFound(1),
    testStarted(signingIn),
    { screen: { color: '#ff0000' } },
    stage.waitFor('acted'),
    { screen: { color: '#0000ff' } },
    stage.waitFor('over'),
    testEnded(signingIn, 'passed'),
  ]
  await stage.script(steps, authState && { authState })
  return { ...stage, run: await stage.launch({ mode: 'ui_live' }, launcherApi) }
}

/** Takes control on a page that shows the live preview of a Test Run. */
export async function takeControl(page: Page) {
  const preview = livePreview(page)
  await preview.getByRole('button', { name: 'Take control' }).click()
  await expect(preview).toContainText('You have control.')
}

/** Saves the session of the browser of a live Test Run through the API. */
export async function saveAuthState(
  api: APIRequestContext,
  run: Pick<Schemas['TestRunView'], 'id' | 'projectId'>,
  label: string,
): Promise<Schemas['BrowserAuthStateView']> {
  const path = `/api/v1/projects/${run.projectId}/test-runs/${run.id}/auth-states`
  let saved: Schemas['BrowserAuthStateView'] | undefined
  // The browser of a run that was just launched needs a moment.
  await expect(async () => {
    const answer = await api.post(path, { data: { label } })
    expect(answer.status(), await answer.text()).toBe(201)
    saved = await answer.json()
  }).toPass()
  if (!saved) throw new Error('no Browser Auth State was saved')
  return saved
}
