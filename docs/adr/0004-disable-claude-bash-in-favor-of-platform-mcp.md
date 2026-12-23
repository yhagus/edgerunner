---
status: accepted
---

# Disable raw Bash in Claude Code in favor of curated platform MCP tools

Claude Code runs inside the runner with its built-in `Bash` tool disabled (`--disallowedTools Bash`), retaining native `Read`, `Grep`, and `Glob` across read-only Tracked Repositories and `Write`/`Edit` scoped to `qa/`, while all Playwright, API test, browser exploration, and Git inspection actions execute exclusively through curated platform MCP tools. We sacrifice ad-hoc shell flexibility so that prompt injection from scanned repositories can never invoke project commands (`npm install`, `build`, `dev`) and every test execution automatically streams live previews and captures structured Test Artifacts.

## Considered Options

- **Allow `Bash` restricted by `PreToolUse` hooks or command allowlists**: Harder to secure against shell escaping/chaining bypasses and does not automatically attach live preview streaming or structured Test Run capture.
