import { mkdtemp, rm } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test as base } from '@playwright/test'
import type { APIRequestContext, Page } from '@playwright/test'
import { logIn, roleAccounts } from './accounts'
import type { Account, SystemRole } from './accounts'
import { startControlPlane } from './control-plane'
import type { ControlPlane, Settings } from './control-plane'
import { startDashboardServer } from './dashboard-server'
import type { DashboardServer } from './dashboard-server'
import { workerDatabase } from './database'
import { createGitRemote } from './git-remote'
import type { GitRemote } from './git-remote'
import { sharedPlatform, templateDatabase } from './platform'
import { run } from './run'

interface WorkerFixtures {
  /**
   * Settings of the Go server on top of the defaults, for a whole spec file:
   *
   *     test.use({ serverSettings: { SELF_REGISTRATION_ENABLED: 'true' } })
   */
  serverSettings: Settings
  /** The worker's own server and dashboard, on a database of their own. */
  stack: {
    url: string
    controlPlane: ControlPlane
    dashboard: DashboardServer
    /** Directory for files of the server and the tests, removed with the worker. */
    storage: string
    /** Where the fake runners look for scripts, see `scriptRunner`. */
    runnerDirectory: string
    /** The name of the database, for `makeScheduledRunDue`. */
    database: string
  }
}

interface TestFixtures {
  /**
   * Opens a signed-in dashboard in a browser context of its own, so that one
   * test can have several users or devices. Each call is a new Login Session:
   * never share a stored one, because replaying its refresh cookie revokes it.
   */
  signIn: (as: SystemRole | Account, path?: string) => Promise<Page>
  /** Calls the API as somebody, to arrange what they did. */
  apiAs: (account: Account) => Promise<APIRequestContext>
  /** Calls the API as the administrator, to arrange data. */
  adminApi: APIRequestContext
  /** Calls the API as `roleAccounts.qa_engineer`, to arrange what is private to them. */
  engineerApi: APIRequestContext
  /** Creates a Git remote with several branches, see `createGitRemote`. */
  newGitRemote: () => Promise<GitRemote>
  /** Attaches the server's logs to a failed test. */
  serverLogs: void
}

/**
 * The specs of one worker share a database. Give what a test creates a unique
 * name, and do not count records that other tests may add.
 */
export const test = base.extend<TestFixtures, WorkerFixtures>({
  serverSettings: [{}, { option: true, scope: 'worker' }],

  stack: [
    async ({ serverSettings }, use, { workerIndex }) => {
      const { binaryDirectory, postgresId, settings } = sharedPlatform()
      const database = workerDatabase()
      const inPostgres = (command: string, ...args: string[]) =>
        run('docker', ['exec', postgresId, command, '-U', settings.DB_USER ?? '', ...args])
      await inPostgres('createdb', '--template', templateDatabase, database)
      const storage = await mkdtemp(join(tmpdir(), 'edgerunner-e2e-storage-'))
      const runnerDirectory = join(storage, 'runner')

      let apiAddress = ''
      const dashboard = await startDashboardServer(() => apiAddress)
      const controlPlane = await startControlPlane(binaryDirectory, {
        ...settings,
        DB_NAME: database,
        REDIS_DB: String(workerIndex + 1),
        WORKSPACE_ROOT: join(storage, 'workspaces'),
        GIT_MIRROR_ROOT: join(storage, 'mirrors'),
        QA_ASSET_ROOT: join(storage, 'qa-assets'),
        ARTIFACT_ROOT: join(storage, 'artifacts'),
        RUNNER_EXECUTOR: 'fake',
        RUNNER_FAKE_DIR: runnerDirectory,
        // A run keeps its runner for some seconds after a test that ended with control of it.
        RUNNER_MAX_CONCURRENT: '8',
        GIT_ALLOW_LOCAL_REMOTES: 'true',
        WEBHOOK_ALLOW_LOCAL_RECEIVERS: 'true',
        WEB_APP_URL: dashboard.url,
        CORS_ORIGINS: dashboard.url,
        ...serverSettings,
      })
      apiAddress = controlPlane.address

      await use({ url: dashboard.url, controlPlane, dashboard, storage, runnerDirectory, database })

      await dashboard.close()
      await controlPlane.stop()
      await inPostgres('dropdb', '--force', database)
      await rm(storage, { recursive: true, force: true })
    },
    { scope: 'worker' },
  ],

  baseURL: async ({ stack }, use) => use(stack.url),

  signIn: async ({ browser, contextOptions, stack }, use) => {
    const contexts: Awaited<ReturnType<typeof browser.newContext>>[] = []
    await use(async (as, path = '/') => {
      const context = await browser.newContext({ ...contextOptions, baseURL: stack.url })
      contexts.push(context)
      await logIn(context.request, typeof as === 'string' ? roleAccounts[as] : as)
      const page = await context.newPage()
      await page.goto(path)
      // Leaving while the page still refreshes its token makes the next load
      // wait, see app/api/access-tokens.ts.
      await page.getByText('Loading Edgerunner').waitFor({ state: 'hidden' })
      return page
    })
    await Promise.all(contexts.map((context) => context.close()))
  },

  apiAs: async ({ playwright, stack }, use) => {
    const contexts: APIRequestContext[] = []
    await use(async (account) => {
      const signedOut = await playwright.request.newContext({ baseURL: stack.url })
      const { accessToken } = await logIn(signedOut, account)
      const signedIn = await playwright.request.newContext({
        baseURL: stack.url,
        extraHTTPHeaders: { Authorization: `Bearer ${accessToken}` },
      })
      contexts.push(signedOut, signedIn)
      return signedIn
    })
    await Promise.all(contexts.map((context) => context.dispose()))
  },

  adminApi: async ({ apiAs }, use) => use(await apiAs(roleAccounts.admin)),

  engineerApi: async ({ apiAs }, use) => use(await apiAs(roleAccounts.qa_engineer)),

  newGitRemote: async ({ stack }, use) => use(() => createGitRemote(stack.storage)),

  serverLogs: [
    async ({ stack }, use, testInfo) => {
      const start = stack.controlPlane.logs().length
      await use()
      if (testInfo.status === testInfo.expectedStatus) return
      const body = stack.controlPlane.logs().slice(start)
      await testInfo.attach('server.log', { body, contentType: 'text/plain' })
    },
    { auto: true },
  ],
})

export { expect } from '@playwright/test'
