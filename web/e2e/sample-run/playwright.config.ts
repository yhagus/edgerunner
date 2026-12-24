import { join } from 'node:path'
import { defineConfig, devices } from '@playwright/test'

const output = process.env.SAMPLE_RUN_DIRECTORY
if (!output) throw new Error('SAMPLE_RUN_DIRECTORY says where to put the files')

/** Leaves the same files in the same places as the runner image does. */
export default defineConfig({
  testMatch: '*.sample.ts',
  outputDir: join(output, 'test-results'),
  reporter: [
    ['html', { outputFolder: join(output, 'report'), open: 'never' }],
    ['json', { outputFile: join(output, 'report.json') }],
  ],
  use: {
    ...devices['Desktop Chrome'],
    viewport: { width: 640, height: 360 },
    screenshot: 'only-on-failure',
    trace: 'on',
    video: { mode: 'on', size: { width: 640, height: 360 } },
  },
})
