// The configuration of every run. It takes the one in the QA Assets, if there
// is any, and settles what the platform depends on: where files go, who
// reports, and whether there is a browser.
import fs from 'node:fs';
import path from 'node:path';
import type { LaunchOptions, PlaywrightTestConfig } from '@playwright/test';

const ASSETS = '/qa';
// The control plane stores what is in here, see
// edgerunner/internal/biz/test_run_artifacts.go.
const ARTIFACTS = '/artifacts';
// The Project of API-only Test Specs in the starter configuration.
const API_PROJECT = 'api';

const mode = process.env.RUNNER_MODE;
const exploratory = mode === 'exploratory';
// Whether there is a screen to watch the browser on.
const live = mode === 'ui_live' || exploratory;
const slowMotion = Number(process.env.RUNNER_SLOW_MOTION) || 0;
// The Browser Auth State that whoever launched the run chose. It replaces that
// of the QA Assets, but a Test Spec can still ask for another one.
const signedIn = process.env.RUNNER_AUTH_STATE ? { storageState: process.env.RUNNER_AUTH_STATE } : {};
// What the run records, whatever the QA Assets say. They decide where a
// variable is not set.
const capture = definedOnly({
  trace: process.env.RUNNER_TRACE,
  video: process.env.RUNNER_VIDEO,
  screenshot: process.env.RUNNER_SCREENSHOT,
}) as PlaywrightTestConfig['use'];

const own = await loadOwn();
// Playwright resolves paths against the folder of this file, but their author
// meant that of the QA Assets.
const inAssets = <T extends string | undefined>(value: T) => (value === undefined ? undefined : path.resolve(ASSETS, value));
const allInAssets = (value: string | string[] | undefined) => (Array.isArray(value) ? value.map((v) => path.resolve(ASSETS, v)) : inAssets(value));

let projects = own.projects?.map(({ outputDir: _, ...project }) => ({
  ...project,
  ...definedOnly({ testDir: inAssets(project.testDir), snapshotDir: inAssets(project.snapshotDir) }),
  use: { ...project.use, ...capture, ...signedIn, ...shown({ ...own.use?.launchOptions, ...project.use?.launchOptions }) },
}));
if (mode === 'api_only' && projects?.some((project) => project.name === API_PROJECT)) {
  projects = projects.filter((project) => project.name === API_PROJECT);
}

const output = {
  outputDir: `${ARTIFACTS}/test-results`,
  reporter: [
    ['/opt/runner/playwright/reporter.cjs'],
    ['json', { outputFile: `${ARTIFACTS}/report.json` }],
    ['html', { open: 'never', outputFolder: `${ARTIFACTS}/report` }],
  ],
} satisfies PlaywrightTestConfig;

const deterministic = {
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
  ...output,
  use: { trace: 'on', screenshot: 'on', video: 'on', ...own.use, ...capture, ...signedIn, ...shown(own.use?.launchOptions) },
} satisfies PlaywrightTestConfig;

// An agent drives the browser through explore/session.spec.ts. Of the QA
// Assets only the browser settings count, such as credentials for a proxy: no
// Test Spec runs, and no setup.
const browserProject = own.projects?.find((project) => project.name !== API_PROJECT);
const exploration = {
  testDir: '/opt/runner/playwright/explore',
  timeout: 0,
  workers: 1,
  ...output,
  use: {
    ...own.use,
    ...browserProject?.use,
    trace: 'on',
    screenshot: 'on',
    video: 'on',
    ...shown({ ...own.use?.launchOptions, ...browserProject?.use?.launchOptions }),
  },
} satisfies PlaywrightTestConfig;

export default exploratory ? exploration : deterministic;

// Says whether the browser has a window, and how fast it goes in one.
function shown(launchOptions: LaunchOptions = {}): PlaywrightTestConfig['use'] {
  if (!live) return { headless: true };
  return {
    headless: false,
    launchOptions: {
      ...launchOptions,
      slowMo: Math.max(launchOptions.slowMo ?? 0, slowMotion),
      // The screen is just large enough for a window in its corner.
      args: ['--window-position=0,0', ...(launchOptions.args ?? [])],
    },
  };
}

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
