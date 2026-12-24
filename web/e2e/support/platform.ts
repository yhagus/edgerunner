import type { Settings } from './control-plane'

/** The database that every worker clones: migrated, seeded, one account per role. */
export const templateDatabase = 'e2e_template'
/** Workers each take one logical Redis database, by index. */
export const redisDatabases = 256

/** What the workers of one run share. */
export interface Platform {
  binaryDirectory: string
  postgresId: string
  /** What the Playwright run in e2e/sample-run left, see `recordSampleRun`. */
  sampleRunDirectory: string
  settings: Settings
}

const environmentVariable = 'QA_WEB_AGENT_E2E_PLATFORM'

/** Hands the platform to the workers, which inherit the environment. */
export function publishPlatform(platform: Platform) {
  process.env[environmentVariable] = JSON.stringify(platform)
}

export function sharedPlatform(): Platform {
  const platform = process.env[environmentVariable]
  if (!platform) throw new Error('global-setup.ts has not run')
  return JSON.parse(platform)
}
