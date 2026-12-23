---
status: accepted
---

# Isolated runner containers with read-only repository mounts

Every agent turn and test run executes inside an isolated runner container rather than inside the Go API/worker process, with Tracked Repositories stored as external bare mirrors and exposed to the runner solely as `:ro,noexec` branch snapshots/worktrees. We enforce read-only access and forbid running target-project commands (`npm install`, `build`, `dev`) at the OS/container boundary—with Claude Code hooks as defense in depth—because prompt-level rules alone cannot be trusted against accidental or adversarial tool calls, and per-ref snapshots allow multiple QA users to inspect different branches concurrently without checkout collisions.

## Considered Options

- **In-process execution in the Go worker with Claude Code hooks only**: Simpler to deploy, but weakens the hard invariant against editing or executing Tracked Repositories and breaks the minimal distroless backend image.
- **Shared mutable checkout per Project**: Simpler disk layout, but two QA users testing different branches (`dev` vs `stg`) simultaneously would overwrite each other's working tree.

## Consequences

- The Go backend acts strictly as a control plane and orchestrates runner containers rather than bundling Node, Chromium, Git, and the `claude` binary.
- Bare Git mirrors live outside runner bind mounts so the agent cannot mutate Git refs, hooks, or objects.
