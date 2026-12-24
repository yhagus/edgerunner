# QA Assets

Scenarios, Test Specs and fixtures of this Project. Every change is committed
with its author, and any commit can be reverted.

| Path | Holds |
|---|---|
| `scenarios/` | Scenarios: what to test, in Markdown, one feature per file |
| `tests/browser/` | Browser Test Specs, `*.spec.ts`, run against the web address |
| `tests/api/` | API-only Test Specs, `*.spec.ts`, run without a browser against the API address |
| `fixtures/` | Test data and helpers that Test Specs share |
| `playwright.config.ts` | Playwright configuration |

## Scenarios

A Scenario starts with its title as a heading. Below `## Cases`, each case has a
heading that ends with its classification: `positive`, `negative`, `edge` or
`security`, as in `### Rejects a wrong password (negative)`. The dashboard lists
Scenarios by these headings, and links the Test Specs whose paths the text names.

## Rules

- Test Specs import from `@playwright/test`. It is already installed in the
  runner, and nothing else can be installed: don't add a `package.json` or
  `node_modules`.
- Use relative addresses, such as `page.goto('login')` and
  `request.get('orders')`. The platform sets `WEB_BASE_URL` and `API_BASE_URL`
  to the chosen Target Environment, so one Test Spec runs against all of them.
- Read test accounts and keys from `process.env`. They are the Environment
  Secrets of the Target Environment. Never write their values into a file.
- Tag every test with one or more of `@smoke`, `@regression`, `@uat`, `@edge`,
  `@api` and `@ui`. Write tags and titles as plain text: the dashboard reads the
  code without running it, so it misses what the code computes.
- Name the Scenario a Test Spec implements in a comment at its top, such as
  `// Scenario: scenarios/availability.md`.
- `conflicts/` appears when an agent turn and a dashboard edit changed the
  same lines. It holds the agent's version: move what you need and delete it.
- `test-results/`, `playwright-report/` and `blob-report/` are never committed.
