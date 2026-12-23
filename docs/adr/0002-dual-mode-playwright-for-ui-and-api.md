---
status: accepted
---

# Dual-mode Playwright Test engine for both UI and API automation

The platform uses Playwright Test (`.spec.ts`) as the unified execution engine for both browser E2E and API-only testing (`APIRequestContext`, without launching a browser), operating in two modes: an AI-driven Exploratory & Authoring Mode (via Claude Code) that scans read-only codebases and authors or updates QA Assets, and a Deterministic Execution Mode that runs saved suites, presets, or tags directly from the dashboard with zero LLM calls. We chose one unified deterministic engine over pure AI-per-run execution or splitting API testing into a separate runner so regression and UAT runs remain fast, repeatable, share fixtures/auth state across UI and API, and incur no recurring token cost.

## Considered Options

- **Pure AI-driven execution on every run**: Maximum adaptability to UI changes, but slow, non-deterministic, and expensive in LLM tokens for routine regression suites.
- **Separate API runner (e.g., Go HTTP runner, Hurl, or Bruno) alongside Playwright**: Lighter per API call, but duplicates configuration, environment variables, auth helpers, and reporting pipelines.

## Consequences

- `@playwright/test` and curated QA helper libraries (such as `@faker-js/faker`, `zod`, and `ajv`) are pre-baked into the runner image so Test Specs execute immediately with zero runtime `npm install` in either `repos/` or `qa/`.
