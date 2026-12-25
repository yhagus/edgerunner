import { randomUUID } from 'node:crypto'
import { expect } from '@playwright/test'
import type { APIRequestContext } from '@playwright/test'
import type { components } from '../../app/api/schema.gen'
import { sharedPlatform } from './platform'
import { run } from './run'

type Schemas = components['schemas']

/** Creates a Run Preset through the API, with a unique name unless one is given. */
export async function createRunPreset(
  api: APIRequestContext,
  environment: Schemas['TargetEnvironmentView'],
  preset: Schemas['RunPresetServiceCreateRunPresetBody'] = {},
): Promise<Schemas['RunPresetView']> {
  const data = {
    name: `Preset ${randomUUID().slice(0, 8)}`,
    targetEnvironmentId: environment.id,
    mode: 'ui_headless',
    ...preset,
  }
  const path = `/api/v1/projects/${environment.projectId}/run-presets`
  const created = await api.post(path, { data })
  expect(created.status(), await created.text()).toBe(201)
  return created.json()
}

/**
 * Creates a Scheduled Run through the API. It is due once a year, so that only
 * `makeScheduledRunDue` makes it run.
 */
export async function createScheduledRun(
  api: APIRequestContext,
  preset: Schemas['RunPresetView'],
  schedule: Schemas['ScheduledRunServiceCreateScheduledRunBody'] = {},
): Promise<Schemas['ScheduledRunView']> {
  const data = {
    name: `Schedule ${randomUUID().slice(0, 8)}`,
    runPresetId: preset.id,
    cron: '0 0 29 2 *',
    timeZone: 'Asia/Jakarta',
    ...schedule,
  }
  const path = `/api/v1/projects/${preset.projectId}/scheduled-runs`
  const created = await api.post(path, { data })
  expect(created.status(), await created.text()).toBe(201)
  return created.json()
}

/**
 * Makes the next time of a Scheduled Run pass, as the tests of the server do.
 * The workers look for due ones every ten seconds, so give the test
 * `dispatchTimeout`. `database` is `stack.database`.
 */
export async function makeScheduledRunDue(database: string, id: string) {
  const { postgresId, settings } = sharedPlatform()
  const statement = `UPDATE scheduled_runs SET next_run_at = now() WHERE id = '${id}'`
  const psql = ['exec', postgresId, 'psql', '-U', settings.DB_USER ?? '', '-d', database]
  const output = await run('docker', [...psql, '-v', 'ON_ERROR_STOP=1', '-c', statement])
  expect(output).toBe('UPDATE 1')
}

/** Long enough for the workers to look for due Scheduled Runs, and for a page to ask again. */
export const dispatchTimeout = 30_000
