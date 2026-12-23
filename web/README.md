# QA Web Agent dashboard

Nuxt single-page app (`ssr: false`) for the API in the parent directory. Needs
[Bun](https://bun.sh) and Node 22.22, 24.15 or 26.

```sh
bun install
bun run dev     # http://localhost:3000, with the API at http://localhost:8000
```

Start the API first, see "Development in Docker" in the parent README. Open the
dashboard as `localhost`, not `127.0.0.1`: the API only trusts `CORS_ORIGINS`,
and browsers keep its refresh cookie within one site.

| Command             | Does                                                            |
| ------------------- | --------------------------------------------------------------- |
| `bun run check`     | Lint, format check, type check and unit tests, at the same time |
| `bun run format`    | Format with oxfmt                                               |
| `bun run test:e2e`  | Browser tests against a real server; needs Docker and Go        |
| `bun run build`     | Build the static site into `.output/public`                     |
| `bun run api:types` | Regenerate `app/api/schema.gen.ts` from the API's specification |

Install the browser of the E2E tests once with `bunx playwright install chromium`.

`schema.gen.ts` is not committed. `dev`, `build`, `check` and `bun install`
regenerate it, so it cannot drift or cause merge conflicts.

## Deployment

Serve `.output/public` and answer unknown paths with `200.html`. The dashboard
calls the API under `/api` on its own origin; pass that path to the server. To
use another origin of the same site, build with `NUXT_PUBLIC_API_BASE_URL` and
add the dashboard to the API's `CORS_ORIGINS`.

## Adding a feature

**Page and navigation.** Create the page. It declares who may open it and where
it appears, so no shared file changes:

```vue
<script setup lang="ts">
definePageMeta({
  permission: 'projects:read',
  navigation: { section: 'workspace', label: 'Projects', icon: 'i-lucide-folder', order: 10 },
})
</script>

<template>
  <AppPage title="Projects">...</AppPage>
</template>
```

Sections are `workspace`, `administration`, `account` and `project`. `/` opens
the first entry that the user may see. Write icons as literals: the build
bundles the ones it finds in the sources.

**Project tabs.** `pages/projects/[projectId].vue` loads the Project and renders
`<AppPage>` with `<ProjectTabs />` in the `toolbar` slot and `<NuxtPage />` as
its content. A page in `pages/projects/[projectId]/` with `section: 'project'`
becomes a tab.

**Permissions.** Hide or disable write actions with
`usePermissions().can('projects:create')`. Never check a role name.

**API calls.** Every call rejects with an `ApiError` when it fails:

```ts
const api = useApi()
const { data, error, status, refresh } = useAsyncData('projects', () =>
  unwrap(api.GET('/api/v1/projects')),
)
```

`describeError(error, { PROJECT_NAME_TAKEN: '...' })` words a failure,
`formErrors(error)` gives `UForm` the field messages, and `<RequestError>`
replaces content that did not load. `<ConfirmModal>` asks before a destructive
action. `<UnsavedChangesGuard :has-changes="...">` asks before the user leaves a page
with unsaved text, and `<MarkdownEditor>` edits Markdown. The API refuses unknown fields, so send exactly what the request takes.

A field that can be null has a wrapper type in the proto, or a comment that
says "null" when it is a timestamp or message. Without either, its generated
type is wrong.

**E2E tests.** Import `test` from `e2e/support/test.ts`. Its `signIn(role)`
returns a signed-in page and `adminApi` arranges data. Each of the at most three
workers has its own server and database, which its tests share, so give created
records unique names.

## Staying signed in

The API revokes a Login Session when a used refresh token comes back.
`app/api/access-tokens.ts` allows one refresh at a time across requests, tabs
and reloads. Never call the refresh endpoint anywhere else.
