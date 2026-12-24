// The configuration of every run. It takes the one in the QA Assets, if there
// is any, and settles what the platform depends on: where files go, who
// reports, and whether there is a browser.
import fs from 'node:fs';
import path from 'node:path';
import type { PlaywrightTestConfig } from '@playwright/test';

const ASSETS = '/qa';
// The control plane stores what is in here, see
// edgerunner/internal/biz/test_run_artifacts.go.
const ARTIFACTS = '/artifacts';
// The Project of API-only Test Specs in the starter configuration.
const API_PROJECT = 'api';

const mode = process.env.RUNNER_MODE;
const live = mode === 'ui_live';

const own = await loadOwn();
// Playwright resolves paths against the folder of this file, but their author
// meant that of the QA Assets.
const inAssets = <T extends string | undefined>(value: T) => (value === undefined ? undefined : path.resolve(ASSETS, value));
const allInAssets = (value: string | string[] | undefined) => (Array.isArray(value) ? value.map((v) => path.resolve(ASSETS, v)) : inAssets(value));

let projects = own.projects?.map(({ outputDir: _, ...project }) => ({
  ...project,
  ...definedOnly({ testDir: inAssets(project.testDir), snapshotDir: inAssets(project.snapshotDir) }),
  use: { ...project.use, headless: !live },
}));
if (mode === 'api_only' && projects?.some((project) => project.name === API_PROJECT)) {
  projects = projects.filter((project) => project.name === API_PROJECT);
}

export default {
  ...own,
  ...definedOnly({
    projects,
    snapshotDir: inAssets(own.snapshotDir),
    tsconfig: inAssets(own.tsconfig),
    globalSetup: allInAssets(own.globalSetup),
    globalTeardown: allInAssets(own.globalTeardown),
    // One screen shows one test at a time.
    workers: live ? 1 : own.workers,
  }),
  testDir: path.resolve(ASSETS, own.testDir ?? '.'),
  outputDir: `${ARTIFACTS}/test-results`,
  reporter: [
    ['/opt/runner/playwright/reporter.cjs'],
    ['json', { outputFile: `${ARTIFACTS}/report.json` }],
    ['html', { open: 'never', outputFolder: `${ARTIFACTS}/report` }],
  ],
  use: { trace: 'on', screenshot: 'on', video: 'on', ...own.use, headless: !live },
} satisfies PlaywrightTestConfig;

async function loadOwn(): Promise<PlaywrightTestConfig> {
  const file = ['ts', 'js', 'mts', 'mjs', 'cts', 'cjs'].map((type) => `${ASSETS}/playwright.config.${type}`).find((name) => fs.existsSync(name));
  if (!file) return {};
  const loaded = await import(file);
  // A CommonJS module arrives wrapped once more.
  return loaded.default?.default ?? loaded.default ?? {};
}

// An undefined value would hide the setting it overrides.
function definedOnly<T extends object>(values: T): Partial<T> {
  return Object.fromEntries(Object.entries(values).filter(([, value]) => value !== undefined)) as Partial<T>;
}
