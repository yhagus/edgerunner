# Edgerunner dashboard

Nuxt single-page app (`ssr: false`) for the API in the parent directory.
[Development in Docker](../docs/README.md#development-in-docker) starts both.

To run the dashboard on the host, stop its container with
`docker compose stop web`. You need
[Bun](https://bun.sh) and Node.js 22 (22.22.3+), 24 (24.15+) or 26+.

```sh
bun install
bun run dev     # http://localhost:3000, with the API at http://localhost:8000
```

Open the dashboard at `localhost` so the origin matches `CORS_ORIGINS` and
the browser keeps the refresh cookie on the same site as the API.

| Command                | Does                                                            |
| ---------------------- | --------------------------------------------------------------- |
| `bun run check`        | Lint, format check, type check and unit tests, at the same time |
| `bun run format`       | Format with oxfmt                                               |
| `bun run test:e2e`     | Browser tests against a real server; needs Docker and Go        |
| `bun run build`        | Build the static site into `.output/public`                     |
| `bun run api:types`    | Regenerate `app/api/schema.gen.ts` from the API's specification |
| `bun run trace-viewer` | Copy Playwright's trace viewer into `public/trace-viewer`       |

Install the browser of the E2E tests once with `bunx playwright install chromium`.

`schema.gen.ts` is not committed. `dev`, `build`, `check` and `bun install`
regenerate it, so it cannot drift or cause merge conflicts.

## Deployment

Serve `.output/public` and answer unknown paths with `200.html`. The dashboard
calls the API under `/api` on its own origin; pass that path to the server. To
use another origin of the same site, build with `NUXT_PUBLIC_API_BASE_URL` and
add the dashboard to the API's `CORS_ORIGINS`. Serve it over HTTP/2: every open
Chat Thread keeps a connection, and with HTTP/1.1 browsers open only six per
host. A proxy must not buffer answers of the type `text/event-stream`, and has to
pass on WebSocket upgrades, which the live preview of a browser needs.

Use HTTPS too: browsers refuse the service worker that the trace viewer needs on
every plain HTTP address but `localhost`.

## Test Artifacts and the trace viewer

Tests write the Test Artifacts, so nothing in them is trusted. Reports run in a
sandboxed frame without an origin. Playwright's trace viewer needs a service
worker, so it shares the origin of the dashboard, where a script could act as
the signed-in user. `scripts/copy-trace-viewer.ts` copies the viewer from the
installed `playwright-core` and adds two barriers to Playwright's own:

- a `Content-Security-Policy` in its pages allows only the scripts of the viewer
  and no forms;
- a guard in its service worker (`scripts/trace-viewer-guard.ts`) refuses scripts
  that come from a trace, and traces that the page did not hand over itself. A
  link to `/trace-viewer/` can therefore not open a trace from elsewhere.

After an update of Playwright, `e2e/test-artifacts.spec.ts` checks all of that.
Keep `playwright-core` and `@playwright/test` at the same version, and not older
than the one in the runner image: a viewer reads traces of older versions only.

## Adding a feature

**Page and navigation.** Create the page. It declares who may open it and where
it appears, so no shared file changes:

```vue
<script setup lang="ts">
definePageMeta({
  permission: 'projects:read',
  navigation: { section: 'general', label: 'Projects', icon: 'i-lucide-folder', order: 10 },
})
</script>

<template>
  <AppPage title="Projects">...</AppPage>
</template>
```

Sections are `general`, `administration`, `account` and `project`. `/` opens
the first entry that the user may see. Write icons as literals: the build
bundles the ones it finds in the sources.

**Project pages.** `pages/projects/[projectId].vue` loads the Project and renders its
pages inside `<ProjectWorkspace>`: a sidebar with the pages and recent chats, a header,
and the Repository Explorer docked beside the page. A page in
`pages/projects/[projectId]/` is in that sidebar when it declares `section: 'project'`,
so a new one takes only its own file. The page has no `<AppPage>` of its own:

```vue
<script setup lang="ts">
definePageMeta({
  permission: 'target_environments:read',
  navigation: { section: 'project', label: 'Environments', icon: 'i-lucide-server', order: 70 },
})

const project = useProject()
</script>
```

`useProject()` returns the open Project, already loaded, in these pages and
their components. `/projects/<id>` opens the first page of the sidebar that the user
may see.

**Permissions.** Hide or disable write actions with
`usePermissions().can('projects:create')`. Never check a role name:
`usePermissions().isAdministrator` is only for what the API reserves for administrators.
Below `pages/projects/[projectId].vue`, use `useProjectPermissions().can(...)`
instead: there, what the user may do also depends on whether they own the Project,
are a member of it, or look at it as an administrator. Page guards and the
`project` navigation follow the same permissions. For a Project in a list, use
`hasProjectPermission(project, 'projects:update')`. Sharing a Project is for its
owner only, whatever the permissions say: ask `mayShareProject(project)`.
After a change to the open Project or to the user's access, call the function
that `useProjectRefresh()` returns, and navigation and actions follow at once.
A request or stream that the API refuses with 403 or 404 inside the Project does
this by itself (`onProjectRefusal` in `app/api/api-client.ts`). So a page that is
open when its user is removed shows that the Project is gone, or read-only to an
administrator, with the next request. Chats, live Test Runs and previews notice within
seconds, all other pages when the list of chats is loaded again, every 30 seconds.

**API calls.** Every call rejects with an `ApiError` when it fails:

```ts
const api = useApi()
const { data, error, status, refresh } = useAsyncData('git-credentials', () =>
  unwrap(api.GET('/api/v1/git-credentials')),
)
```

`describeError(error, { PROJECT_NAME_TAKEN: '...' })` words a failure, and
`<RequestError>` replaces content that did not load. A form saves with
`useSaveForm({ open, errorMessages })`: it needs `<UForm ref="form">`, shows the messages
of the API at their fields, and keeps the dialog open until the answer is there, once its
`dialog` is bound to `<USlideover>` or `<UModal>`. `<ConfirmModal>` asks before an action
that is hard to undo, with a red button unless it has `confirm-color="primary"`. `<UnsavedChangesGuard :has-changes="...">` asks before the user leaves a page
with unsaved text; `<LeavePageGuard>` asks the same for another reason. `<MarkdownEditor>` edits Markdown. The API refuses unknown
fields, so send exactly what the request takes.

**Code.** Link to a file, commit or comparison in the Repository Explorer with
`explorerLink(projectId, repositoryId, { ref, path, lines })` from
`app/utils/explorer-link.ts`. Name a commit SHA as `ref` when the link must keep
showing the same code. `qaAssetLink(projectId, { path })` from
`app/utils/qa-asset-link.ts` does the same for QA Assets, with `view: 'edit'`,
`'commits'` or `'commit'` for their editor and history. These components take
data and call no API:

- `<SourceViewer v-model:lines :content :path>` shows a file. It fills a flex
  column with a height.
- `<FileTree v-model:expanded :label :nodes :selected-path @select>` shows a
  tree. Load a directory when its path appears in `expanded`.
- `<DiffViewer :diff :load-file>` shows a `GitDiff` of the API, unified or split.
- `<CodeEditor v-model :label :path :max-bytes>` edits a file and keeps its line
  endings. It and `<MarkdownEditor>` are a `<TextEditor>` with a language.

**Test Runs.** `app/utils/test-run-link.ts` links to them:
`testRunLink(projectId, runId)`, `testArtifactLink(projectId, runId, artifactId)`,
`testRunsLink(projectId, { chatThreadId })`, and `newTestRunLink(projectId, {
targetEnvironmentId, authState, mode, files, tags, retries, slowMotionMs, capture,
branchOverrides })` for the launch form, already filled in. With `targetEnvironmentName`
the form can say which one to replace after it was deleted. `<TestArtifactViewer :artifact>` shows any Test Artifact in a flex column with
a height, `<TestSpecPicker v-model :folder>` chooses Test Specs, and
`useArtifactLink(artifactId)` gives other elements a signed URL. Show
`<TestArtifactSecretsNotice />` wherever a user sees screenshots or videos.

**Run Presets and Scheduled Runs.** Links are in the same file: `runPresetsLink`,
`runPresetLink`, `newRunPresetLink(projectId, draft)` with the draft of
`newTestRunLink`, `scheduledRunsLink`, and `testRunsLink(projectId, { runPresetId })`
or `{ scheduledRunId }`. The forms of a Test Run and a Run Preset share
`<TestRunSettingsFields v-model>` with `testRunSettingsSchema`: a setting that both
have goes there. `nextCronTimes({ cron, timeZone }, count)` in `app/utils/cron.ts`
previews a schedule and follows the rules of `internal/biz/cron.go`; change both
together, with their examples. The server decides, so a form never refuses an
expression by itself. `<SecretHeaderFields>` with `secretHeaderSchema` edits headers
that the API never shows again.

**Scenarios and Test Specs.** `scenariosLink(projectId, { classification, tags, search })`
in `app/utils/scenario.ts` and `testSpecsLink(projectId, { kind, tags, search })` in
`app/utils/test-spec.ts` link to the lists of them. `useScenarios()` reads the index of
Scenarios, Test Specs and tags. `<TestTagFilter v-model>` narrows a list down to tags,
and `<TestTagInput v-model>` takes the tags of a Test Run and suggests known ones.

**Filters in the address.** A filtered list keeps its filters and page in the query.
Read them with `queryText`, `queryTexts` and `queryPage` from `app/utils/route-query.ts`,
and use `useSearchText` for a search field.

**Live preview.** `<LiveBrowserPreview :run>` shows the browser of a Test Run with
noVNC, from its start to its end, and says in words what it waits for or why it
stopped. It fills the width it gets, up to a height of
`--live-preview-max-height`. A dialog shows the same connection in full size.
Everybody only watches: with `interactive` it passes on keys and the pointer, which
the API still has to let through. The slots `controls`, which stays with the
screen in full size, and `actions` take what belongs beside it. `useAgentBrowser`
finds the browser that the agent of a Chat Thread has open. Never log the URL of a
preview: whoever has it can watch.

**Interactive Takeover.** `<TakeoverPreview :run :takeover>` is that preview with who
has control, taking it and handing it back. `takeover` comes from `useTakeover(runId,
latest)`, where `latest` returns what the events of the run told last:
`progress.takeover` of `useTestRun`, or `takeover` of `useAgentBrowser` in a Chat
Thread, whose events tell it as well. `useTakeover` keeps the `takeoverId` in the tab,
moves control to each new connection, and releases it when its component or the page is
gone; the user is asked before leaving. Control needs the connection, so hide the
preview with `v-show` while `isHolder`. The screen gets every key of the holder, also
Tab and Escape, so `useScreenKeyboard` keeps one way out: Ctrl+Alt+Enter.
Only the Test Run Owner can control a run: show cancelling, taking control and saving
a Browser Auth State only with `run.canControl`, together with the permission and the
status that the action needs. While a run is live, `testRunControlNote` tells everybody else
whose it is; `<TestRunHeader>` shows it, so do not repeat it beside the preview.

**Browser Auth States.** `<BrowserAuthStateSelect v-model :environment-id>` chooses one,
and `useBrowserAuthStates` lists, saves and deletes them. After a deletion, a Test Run
or Run Preset has an empty ID with the old label: ask the user for another one, or
none, and never start signed out without asking.

**Private Chat Threads.** Usage, QA Assets, QA Findings and Test Runs are shared, but the
API names a Chat Thread on them only to its creator. Show `<ChatThreadReference>` when there
is an ID, and nothing in its place otherwise: nobody else may learn that there was one.
`isPrivateArtifact` marks the transcript of the agent, which is no evidence for a QA Finding.

**Runners and usage.** `<RunnerWait :since>` says since when a queued turn or Test
Run waits for a runner. `app/utils/usage.ts` words tokens and costs: use
`costText(null)` for an unknown cost, never a zero. Only users with `usage:read`
get the cost of a turn. For others the API answers as if it was unknown, so show
them nothing. `durationSeconds` and `editableDuration` in `app/utils/duration.ts`
read and write a time that users type, such as "1 h 30 min".

**QA Findings.** `app/utils/qa-finding-link.ts` links to them:
`qaFindingsLink(projectId)`, `qaFindingLink(projectId, findingId)`, and
`newQaFindingLink(projectId, { code, testRunId, artifactIds })` for the form of a new
one, already filled in. `<QaFindingCodePicker @pick>` picks lines of a Tracked
Repository in a dialog. Texts of a finding come from users, the agent and product
code: show them as plain text. Its code, Test Run and Test Artifacts can be gone
later, so check their `available` before linking to them.

The components for code use CodeMirror, which renders only the lines in sight and
downloads the language of a file when it opens. Never render file content as HTML.

**Live events.** `useLiveStream({ createLink, eventTypes, finalEventTypes, onEvent,
onReset })` from `app/composables/useLiveStream.ts` follows a server-sent event
stream of the API (see [Live events and leases](../docs/README.md#live-events-and-leases)). `createLink`
calls the `event-links` route. Load what the user watches first, then call its
`start()`. It reconnects after the last event, with a new signed URL when the
old one expired, and stops after a final event or when the component is gone.
`onReset` means that events were missed: load everything again. Read events
with a schema like `app/utils/chat-event.ts`. `useChatConversation` shows how to
put loaded records and events together.

**Text of the agent.** Show it with `<AgentMarkdown :source :repositories>`. It
is untrusted: the component renders no HTML and no images, links only to
http(s), pages of the dashboard and cited code, and `repositories` of a turn say
which code that is. Show tool output as plain text.

A field that can be null has a wrapper type in the proto, or a comment that
says "null" when it is a timestamp or message. Without either, its generated
type is wrong.

**E2E tests.** Import `test` from `e2e/support/test.ts`. Its `signIn(role)`
returns a signed-in page and `adminApi` arranges data. Each of the at most three
workers has its own server and database, which its tests share, so give created
records unique names. A Project is private to its creator: `createProject` shares
it with the accounts behind `signIn('qa_engineer')` and `signIn('viewer')`,
`createPrivateProject` with nobody, and `shareProject(ownerApi, project.id, account)` adds an
account of the test's own. Tests that need code to look at create it like this:

```ts
test('...', async ({ adminApi, newGitRemote, signIn }) => {
  const project = await createProject(adminApi) // e2e/support/projects.ts
  const remote = await newGitRemote() // branches main, staging and feature/login
  const repository = await createSyncedRepository(adminApi, project.id, remote.url)
  const commit = await remote.commit('staging', { 'src/cart.ts': '...' })
  await remote.tag('v1.0')
```

`remote.deleteBranch` takes commits away again, and `createQaFinding` from
`e2e/support/qa-findings.ts` records a defect. `createQaAsset` and
`commitAgentTurn` from `e2e/support/qa-assets.ts` add commits of a user and of an
agent turn from before Chat Threads were private.

`apiAs(account)` calls the API as somebody other than the administrator. Tests
that change or depend on the runner limits need a spec file with `serverSettings`
of its own, because the limits hold for the whole server.

Agent turns and Test Runs use fake runners: script one with
`scriptRunner(stack.runnerDirectory, ...)` from `e2e/support/runner.ts`. A
`waitFor` step holds it until `signalRunner`, so no test has to sleep.
`scriptAgentBrowser` says what the browser of `browser_explore` shows; call
`forgetAgentBrowser` after the test. `expectScreen` from
`e2e/support/live-preview.ts` compares a pixel of a preview, and
`stack.dashboard.cutWebSockets()` breaks its connection. `launchControllableRun` and
`takeControl` from `e2e/support/takeovers.ts` prepare an Interactive Takeover, and
`followScreenInput` tells which keys and clicks reached the browser.
Only the launcher of a run can control it, so pass `launcherApi` for whoever does that
on a page, by default the administrator.
`shareProject` and `removeMember` from `e2e/support/projects.ts` invite and remove members.
`createChatStage` from `e2e/support/chats.ts` creates a Chat Thread with all that
a prompt needs. Only its creator can open it, so pass `creatorApi` for whoever
signs in, such as the fixture `engineerApi`. `stack.dashboard.cutEventStreams({ refusals })` breaks live
streams, as an expired signed URL does. `createTestRunStage` from
`e2e/support/test-runs.ts` creates a Project whose Test Runs follow your script,
and `createSampleTestRun` gives a run the real report, trace, video and
screenshot of the test in `e2e/sample-run`, which the setup runs once.
`createRunPreset` and `createScheduledRun` from `e2e/support/scheduled-runs.ts` create
both. `makeScheduledRunDue(stack.database, id)` lets the next time of a schedule pass;
workers notice within ten seconds, so wait with `dispatchTimeout`.
`startWebhookReceiver` from `e2e/support/webhook-receiver.ts` records webhook messages.
`recordApiResponses(page)` from `e2e/support/api-responses.ts` collects what the
API answered, to prove that a secret is not in it. `holdRequests(page, method, path)`
from `e2e/support/held-requests.ts` keeps an answer back, to see what a page does until then.

## Staying signed in

The API revokes a Login Session when a used refresh token comes back.
`app/api/access-tokens.ts` allows one refresh at a time across requests, tabs
and reloads. Never call the refresh endpoint anywhere else.
