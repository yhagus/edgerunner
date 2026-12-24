import { stat } from 'node:fs/promises'
import { join } from 'node:path'
import { run, webDirectory } from './run'

/**
 * Runs the test in e2e/sample-run for a real report, trace, video and
 * screenshot, which are too large to commit. Takes about three seconds.
 */
export async function recordSampleRun(directory: string) {
  const playwright = join(webDirectory, 'node_modules/.bin/playwright')
  const config = join(webDirectory, 'e2e/sample-run/playwright.config.ts')
  let failure: unknown
  try {
    await run(playwright, ['test', '--config', config], {
      cwd: webDirectory,
      env: { ...process.env, SAMPLE_RUN_DIRECTORY: directory },
    })
  } catch (error) {
    failure = error // Its test fails on purpose.
  }
  await stat(join(directory, 'report/index.html')).catch(() => {
    throw new Error('the sample run left no report', { cause: failure })
  })
}
