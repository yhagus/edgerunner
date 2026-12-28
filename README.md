# Edgerunner

Use an AI agent to write Playwright tests, run them against deployed websites and APIs, and trace failures back to source code. It runs in Docker on amd64 and arm64.

## Features

- **[Repository explorer](docs/README.md#git-repositories)** — Browse branches, commits and diffs in read-only Git repositories.
- **[Agent chat](docs/README.md#chat-threads)** — Ask the agent to explore a page or turn a scenario into a test your team can edit.
- **[Test runs](docs/README.md#test-runs)** — Run browser or API tests without the agent and review reports, traces and videos.
- **[Interactive takeover](docs/README.md#interactive-takeover)** — Pause a browser test, complete a sign-in step and hand control back.
- **[Scheduled runs](docs/README.md#run-presets-and-scheduled-runs)** — Save a test selection, run it on a schedule and send failures to a webhook.
- **[QA findings](docs/README.md#qa-findings)** — Link a defect to the failing run, its screenshots and the relevant lines of code.

**Run it on a trusted Docker host.** The server starts containers for agent chats and test runs, which gives it [full control of your Docker Engine](docs/README.md#runner-host).

**Use test accounts.** [Live previews, screenshots and videos](docs/README.md#environment-secrets-in-results) can show credentials and personal data visible on the page.

**Keep `.env` private and back up both encryption keys.** Losing a key makes pending mail or stored credentials unreadable.

## Quick start

You need Docker with Compose and OpenSSL. In the repository root, copy [`.env.example`](.env.example) to `.env` if you don't have one. Run `openssl rand -hex 32` once for each of the five placeholders and paste the distinct values into `.env`.

Then start everything. The first start downloads browsers for the tests and can take many minutes; later starts skip that.

```sh
docker compose up -d --wait
```

This also migrates the database and creates the administrator. Later starts apply new migrations and leave existing accounts alone.

Open [localhost:3000](http://localhost:3000), sign in with `SEED_ADMIN_EMAIL` and `SEED_ADMIN_PASSWORD` from `.env`, and choose **Create Project**. Each project comes with example tests: [point them at a website and run them](docs/README.md#run-the-sample-tests). To chat with the agent, first add an [Auth Profile](docs/README.md#auth-profiles) for your AI provider.

## Useful commands

```sh
# Start and stop
docker compose up -d                     # Start everything
docker compose stop                      # Stop the containers
docker compose down                      # Remove the containers, keep the database
docker compose build runner              # Rebuild the test runner image after an update

# Check the running services
curl http://localhost:8000/health        # Check PostgreSQL and Redis connectivity
docker compose logs -f app               # Follow server logs
docker compose logs setup                # Show why a migration or the seed failed
docker compose logs -f web               # Follow dashboard logs
docker compose exec app make db-status   # List applied and pending migrations

# Test code changes on the host
make test                                # Run backend tests with Go 1.26.12+ and Docker
make web-check                           # Check dashboard code and run unit tests with Bun
```

If chats or test runs fail to start, look for `no runner can start` in the server logs. For API help, open [Swagger UI](http://localhost:8000/docs) while the server is running.

[Run on the host](docs/README.md#run-the-server-on-the-host) · [Production image](docs/README.md#production-image) · [QA asset guide](internal/gitstore/template/README.md) · [Developer guide](docs/README.md) · [Dashboard guide](web/README.md) · [MIT license](LICENSE) · [Third-party license](third_party/LICENSE) · [Notices](third_party/NOTICE)
