// Copies Playwright's trace viewer from the installed package into
// public/trace-viewer/, where the dashboard serves it to itself.
//
// Traces come from tests, so nothing in them is trusted. The viewer needs a
// service worker and therefore the origin of the dashboard, where a script
// could act as the signed-in user. Playwright lets no script of a trace run.
// This adds a second barrier for the case that one gets through: a policy for
// the pages of the viewer, and a guard in front of its service worker.
import { cp, readFile, readdir, rm, writeFile } from 'node:fs/promises'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { guardTraceViewer } from './trace-viewer-guard'

const playwrightDirectory = dirname(
  fileURLToPath(import.meta.resolve('playwright-core/package.json')),
)
const viewerDirectory = join(playwrightDirectory, 'lib/vite/traceViewer')
const outputDirectory = join(import.meta.dirname, '../public/trace-viewer')

const pagePolicy = [
  "default-src 'none'",
  "script-src 'self'",
  "style-src 'self' 'unsafe-inline'",
  "img-src 'self' data: blob:",
  "font-src 'self' data:",
  "media-src 'self' data: blob:",
  "connect-src 'self' data: blob:",
  "frame-src 'self'",
  "worker-src 'self'",
  "manifest-src 'self'",
  "base-uri 'none'",
  "form-action 'none'",
].join('; ')

await rm(outputDirectory, { recursive: true, force: true })
for (const name of await readdir(viewerDirectory)) {
  // The UI mode belongs to the command line of Playwright.
  if (name.startsWith('uiMode')) continue
  await cp(join(viewerDirectory, name), join(outputDirectory, name), { recursive: true })
}
for (const name of ['LICENSE', 'NOTICE']) {
  await cp(join(playwrightDirectory, name), join(outputDirectory, name))
}

await change('index.html', (page) => withPolicy(withoutInlineScript(page)))
await change('snapshot.html', withPolicy)
await change('sw.bundle.js', (worker) => `(${guardTraceViewer.toString()})(self);\n${worker}`)

async function change(name: string, edit: (content: string) => string) {
  const path = join(outputDirectory, name)
  await writeFile(path, edit(await readFile(path, 'utf8')))
}

/** Puts the policy in front of everything that it must apply to. */
function withPolicy(page: string): string {
  const meta = `<meta http-equiv="Content-Security-Policy" content="${pagePolicy}">`
  return replaceOnce(page, /<html[^>]*>(\s*<head>)?/, (start) => `${start}\n${meta}`)
}

/** Explains why the viewer does not work from a file. The policy would refuse it. */
function withoutInlineScript(page: string): string {
  return replaceOnce(page, /<script>[\s\S]*?<\/script>/, () => '')
}

/** Fails when a new version of Playwright has other pages than this expects. */
function replaceOnce(text: string, pattern: RegExp, replace: (match: string) => string): string {
  const matches = text.match(new RegExp(pattern, 'g')) ?? []
  if (matches.length !== 1) {
    throw new Error(
      `Expected ${pattern} once in the trace viewer, found it ${matches.length} times`,
    )
  }
  return text.replace(pattern, replace)
}
