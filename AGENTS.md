## Agent skills

### Issue tracker

Issues and specs live as GitHub Issues on `yhagus/edgerunner` (via `gh` CLI). See `docs/agents/issue-tracker.md`.

### Triage labels

Uses the five default canonical triage labels (`needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`, `wontfix`). See `docs/agents/triage-labels.md`.

### Domain docs

Single-context layout (`GLOSSARY.md` and `docs/adr/` at the repo root). See `docs/agents/domain.md`.

### Verification

- During implementation, check the affected packages and specs. For example, run `go test -count=1 -run '^TestProjectPages$' ./tests/platform`, or from `web/` run `bun run test:unit test/unit/cron.test.ts` or `bun run test:e2e e2e/projects.spec.ts`. Aim for two minutes per iteration.
- Reuse results for unchanged code and fixtures. After a failure, keep the original evidence and rerun the failing cases first. For order-dependent failures, include the preceding cases on the same worker. Broaden verification when a fix affects other cases.
- Run `make test-all` once per pull request on the final revision. Avoid competing test runs on the same machine. The four suites share a 600-second elapsed budget after dependency and image preparation. Check the measured phases before changing concurrency. Preserve the separate `make ci` pre-push checks and `make web-check` for dashboard changes.
