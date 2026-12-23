---
status: accepted
---

# Managed internal Git repository for QA Assets and LLM-opaque Environment Secrets

Each Project's `qa/` directory is backed by a platform-managed internal Git repository (separate from Tracked Repositories) so edits by either the agent or QA engineers carry full commit history, diffs, and one-click rollback while staying directly compatible with Playwright and Claude Code file tools without mutating product repositories. Target Environment test credentials (`Environment Secrets`) are stored encrypted in PostgreSQL and injected exclusively into the Playwright runtime environment—never placed in `qa/` files or revealed in plain text to the LLM, which only sees variable names.

## Considered Options

- **Store QA Assets as database rows**: Easier to query metadata, but requires constant bi-directional syncing with Playwright's file-based test runner and Claude Code's native file tools.
- **Commit QA Assets back into Tracked Repositories**: Violates the strict read-only invariant on Tracked Repositories.
