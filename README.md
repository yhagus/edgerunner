# qa-web-agent

Use an AI agent to write Playwright tests, run them against deployed websites and APIs, and trace failures back to source code.

## Features

- **[Repository explorer](docs/README.md#git-repositories)** — Browse branches, commits and diffs in read-only Git repositories.
- **[Agent chat](docs/README.md#chat-threads)** — Ask the agent to explore a page or turn a scenario into a test your team can edit.
- **[Test runs](docs/README.md#test-runs)** — Run browser or API tests without the agent and review reports, traces and videos.
- **[Interactive takeover](docs/README.md#interactive-takeover)** — Pause a browser test, complete a sign-in step and hand control back.
- **[Scheduled runs](docs/README.md#run-presets-and-scheduled-runs)** — Save a test selection, run it on a schedule and send failures to a webhook.
- **[QA findings](docs/README.md#qa-findings)** — Link a defect to the failing run, its screenshots and the relevant lines of code.

**Use test accounts.** [Live previews, screenshots and videos](docs/README.md#environment-secrets-in-results) can show credentials and personal data visible on the page.

**Keep `.env` private and back up both encryption keys.** Losing a key makes pending mail or stored credentials unreadable.

## Quick start

You need Docker with Compose, OpenSSL, Bun and Node.js 22 (22.22.3+), 24 (24.15+) or 26+.
This setup lets you explore the dashboard. To [run tests or chat with the agent](docs/README.md#run-the-sample-tests), the server also needs access to the Docker Engine.

In the repository root, copy [`.env.example`](.env.example) to `.env` if you don't have one. Run `openssl rand -hex 32` once for each of the five placeholders and paste the distinct values into `.env`.

```sh
docker compose up -d --wait
docker compose exec app make db-migrate
docker compose exec app make db-seed
cd web
bun install
bun run dev
```

Open [localhost:3000](http://localhost:3000) and sign in with `SEED_ADMIN_EMAIL` and `SEED_ADMIN_PASSWORD` from `.env`. Choose **Create Project**, open the project, then go to **QA Assets → Scenarios** to inspect the **Availability** example.

## Useful commands

```sh
# Check the API from the repository root
curl http://localhost:8000/health        # Check PostgreSQL and Redis connectivity
docker compose logs -f app               # Follow server logs
docker compose exec app make db-status   # List applied and pending migrations

# Pause and resume local services
docker compose stop                      # Keep containers and their data
docker compose start                     # Restart the same containers

# Check changes on the host
make test                                # Run backend tests with Go 1.26.12+ and Docker
make web-check                           # Check dashboard code and run unit tests
```

For API help, open [Swagger UI](http://localhost:8000/docs) while the server is running.

[Run on the host](docs/README.md#run-the-server-on-the-host) · [Production image](docs/README.md#production-image) · [QA asset guide](internal/gitstore/template/README.md) · [Developer guide](docs/README.md) · [Dashboard guide](web/README.md) · [MIT license](LICENSE) · [Third-party license](third_party/LICENSE) · [Notices](third_party/NOTICE)
