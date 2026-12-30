# Edgerunner guide

Start with the [dashboard quick start](../README.md#quick-start) or
[run the sample tests](#run-the-sample-tests). Run commands from the
repository root unless a section says otherwise.

[Configuration](#configuration) · [Developer commands](#developer-commands) · [Runners](#runners) · [Test Runs](#test-runs) · [Chat Threads](#chat-threads) · [QA Findings](#qa-findings) · [Live events and leases](#live-events-and-leases)

## Local setup

Docker Compose can run the API, the dashboard and their dependencies. You need Go 1.26.12
or later to run the server, tests or Go tools on the host.
If you don't have a local `.env`, copy [`.env.example`](../.env.example) to
`.env` and replace each placeholder with a different value.
Run `openssl rand -hex 32` separately for each one. Keep both encryption
keys stable. Losing a key makes the mail or secrets it encrypted unreadable.

If you skipped dependency setup or the download failed, restore network
access and run `go mod download` here. Keep the generated files.

## Development in Docker

The API runs in a container with Air and the dashboard in one with the Nuxt
dev server, next to their dependencies. You need Docker only; `compose.yaml`
builds the `dev` and `web-dev` stages of `Dockerfile` and mounts the sources,
so both update when you save a file. It also builds the [runner image](#runner-image)
and gives the API container the Docker socket, so that agent turns and Test
Runs work. **That container controls your Docker Engine**, see
[Runner host](#runner-host). Run Compose from the repository root: the
Workspaces of the runners are mounted by that path.

```sh
docker compose up -d --wait
docker compose logs -f app
```

Each `docker compose up` first runs the one-off service `setup`
(`make db-setup`): it applies pending migrations, updates the system roles and
creates the administrator only while no account has the `admin` role. Deleting or
renaming the seeded administrator is therefore safe while another account has
that role. The API starts once `setup` succeeds; if it does not, read
`docker compose logs setup`.

The first start builds the runner image with its browsers, downloads modules
and packages and compiles the server. That can take many minutes on a slow
connection. Then open the dashboard at http://localhost:3000. Inside Compose the application reaches its
dependencies by service name, through the `environment` addresses in
`compose.yaml`, while `.env` still supplies secrets. Run other
project commands with `docker compose exec app`, such as
`docker compose exec app make db-status`.
Tests start their own containers, so run `make test` on the host with Go.
`make dev` rebuilds the images of the two development containers and runs
`docker compose up` in the foreground. It leaves the runner image alone, which
can take many minutes to rebuild. The database is in the volume
`postgres-data`: `docker compose down` keeps it and `docker compose down -v`
deletes it.

Without the Compose `app`, run `make db-migrate` and `make db-seed` before accepting registrations.
Set `SEED_ADMIN_EMAIL` and `SEED_ADMIN_PASSWORD` before the first seed.
This creates a verified administrator. Reruns of `make db-seed` restore the admin grants and
verification, preserving passwords and edits to the other system roles. Seeding fails
if a custom role occupies a system name or the email belongs to a non-admin.

In another terminal, run `curl http://localhost:8000/health`. The gRPC server listens on port 9000.
Use Ctrl+C to stop following logs and `docker compose stop` to stop the services.
Run `make test` (or `go test ./...`) with
Docker running. Testcontainers starts isolated database, Redis and Mailpit containers for the tests.
New suites use `support.Main` and `support.NewStack`: the package shares its
containers and one server build, and each test gets its own database and Redis
database, so tests run in parallel. See `tests/platform`.

## Run the server on the host

With Go 1.26.12 or later and Make installed, you can run the server directly
and let Docker Compose handle its dependencies. Prepare [`.env`](#local-setup)
first. If the Compose app is running, stop it with `docker compose stop app`
to free the API ports.

```sh
docker compose up -d --wait postgres redis mailpit
make db-migrate
make db-seed
go run ./cmd/server
```

Leave the server running and start the [dashboard](#web-dashboard) in a
second terminal. To run tests or use the agent, follow the
[runner setup](#run-the-sample-tests).

## Web dashboard

The dashboard lives in `web/`. The Compose service `web` serves it at
http://localhost:3000, also when the API runs on the host: start it alone with
`docker compose up -d --wait web`. To run it on the host instead, stop that
service with `docker compose stop web`, then run
`cd web && bun install && bun run dev`. See the [dashboard guide](../web/README.md).

## Run the sample tests

Each new project includes [browser and API tests](../internal/gitstore/template/tests)
for the Availability scenario. You can run them without model credentials.

**Use a trusted Docker host.** Access to the Docker Engine gives the server
root-level control of that host. Review the [host requirements](#runner-host)
and [network rules](#runner-network) first. The [runner image](#runner-image)
supports Linux containers on amd64 and arm64.

The [quick start](../README.md#quick-start) is all the setup you need.

1. In your project, open **Environments** and choose **Create Target Environment**.
   Enter a name and the web and API base URLs of a deployment you can test.
   Private addresses need an entry in [`RUNNER_ALLOWED_NETWORKS`](#runner-network).
2. Open **Test Runs** → **New Test Run**, select the environment and choose
   **Browser, visible** to watch the browser, or **API only** to skip it.
3. Select **Start Test Run**. Open **Tests** to see which checks passed.

To ask the agent to explore the deployment, configure an [Auth Profile](#auth-profiles)
with your provider's endpoint, token and model, then start a [Chat Thread](#chat-threads).

To run the server on the host instead, you need Make and Go 1.26.12 or later.
If your Docker Engine does not listen on `/var/run/docker.sock`, set
[`DOCKER_HOST`](#runner-host) in `.env` first.

```sh
docker compose stop app
make runner-image
go run ./cmd/server
```

To return to Compose, stop that server with Ctrl+C and run
`docker compose start app`.

## Production image

`make image` builds a distroless image (override the tag with `IMAGE=`)
holding the `server`, `migrate` and `seed` binaries and `configs/`. It
runs as a non-root user with `APP_ENV=production`, so it refuses to start
with missing secrets, placeholders or development defaults, and ignores
`.env`. Supply settings through the environment, for example
`docker run --env-file prod.env IMAGE`:

```sh
docker run --rm --env-file prod.env --entrypoint /app/migrate IMAGE up
docker run --rm --env-file prod.env --entrypoint /app/seed IMAGE
docker run -d --env-file prod.env -v qa-data:/data -p 8000:8000 IMAGE api
docker run -d --env-file prod.env -v qa-data:/data IMAGE worker
```

Run migrations before starting a new release. Without an argument the
server runs the API and workers in one process; `api` and `worker` let you
scale them separately. Route traffic on `/readyz`, restart on `/livez`,
and stop containers with SIGTERM (`docker stop`) so requests and jobs drain.

### Upgrade to private Projects

**Read this before you deploy a release with migrations 00174 to 00179 over an
older one.** Until then every user could open every Project. Afterwards only its
owner can, and administrators can read it. Nothing is deleted.

Before the upgrade:

- Tell the team. Owners have to invite their collaborators again, in each
  Project: nobody is made a member because they worked there.
- Choose an administrator who assigns the missing owners afterwards.
- Back up the database, and stop the old servers and workers before you run the
  migrations. They do not know about membership.

What the migrations do:

| Data | Afterwards |
| --- | --- |
| Projects | Belong to their creator, if the [audit records](#audit-records) prove who that is: every successful `project.create` of the Project names the same user, who has an active account and may own Projects. Records that are missing, pruned, contradictory or unusable leave the Project without an owner |
| Scheduled Runs | Suspended with `OWNER_WITHOUT_ACCESS` when the user they act for has no access to the Project. Somebody has to enable them again, also after an invitation or a new owner |
| Queued Test Runs and turns | Do not start when their user has no access. Those in progress are stopped |
| Chat Threads | Private to their creator, with the turns of others in them, once the creator is the owner or a member. Those of deleted accounts stay closed to everybody |
| Test Runs | Keep their results and launcher. One whose launcher is gone can only be read |

After the upgrade an administrator assigns an owner where there is none. In the
dashboard, **All Projects** shows them with "No owner"; open one to assign an
owner. In the API they have `ownershipUnresolved` in
`GET /api/v1/projects?scope=all`, which has no filter for it. With many Projects,
list them in the database, together with those of deactivated owners:

```sql
SELECT projects.id, projects.slug, projects.name, users.email AS deactivated_owner
FROM projects LEFT JOIN users ON users.id = projects.owner_id
WHERE projects.owner_id IS NULL OR users.deactivated_at IS NOT NULL
ORDER BY projects.name;
```

Rolling back 00179 changes no owner and no member, and schedules stay suspended.
Rolling back 00174 drops all owners and members, also those chosen since. Another
upgrade then starts from the audit records again, but leaves Projects that were
transferred or recovered meanwhile to an administrator.

## Authentication

Send the seeded email and password as JSON to `POST /api/v1/auth/login`.
Use `Authorization: Bearer <accessToken>` for `GET /api/v1/auth/me` and
`POST /api/v1/auth/logout`. Logout ends only that login. HTTP sets an
HttpOnly refresh cookie and clears it on logout. Use HTTPS in production.
The same login works with AuthService.Login, GetProfile and Logout.
Send the bearer credential in gRPC authorization metadata and keep the
refresh token from the response message.

Call `POST /api/v1/auth/refresh` with the cookie or a JSON `refreshToken`.
Native clients use AuthService.Refresh with the refresh token field.
Replace the stored pair on success. Coordinate a single refresh across
tabs and requests. Replaying any earlier token, even in a concurrent retry,
revokes the entire login. Sign in again after losing a refresh response.
Each refresh restarts the sliding lifetime up to the absolute limit.

List devices with `GET /api/v1/auth/sessions`. Use `DELETE` on that path
to revoke all other devices, or append `/{id}` to revoke one device.

Administrators create accounts with `POST /api/v1/users` and assign their
roles. `POST /api/v1/users/{id}/deactivate` signs a user out everywhere and
refuses their next login with `AUTH_ACCOUNT_DEACTIVATED`; `/reactivate`
undoes it. Self-registration is off: set `SELF_REGISTRATION_ENABLED=true` to
let anyone register with `POST /api/v1/auth/register` and get the read-only
`viewer` role. Signed-out clients read the setting from
`GET /api/v1/auth/settings`. With `EMAIL_VERIFICATION_ENABLED` (the default) registration mails a
link to `WEB_APP_URL/verify-email?token=...` and login refuses the account
until the frontend posts that token to `/api/v1/auth/email/verify`.
`POST /api/v1/auth/email/resend` mails a new link and voids the earlier
ones; it answers 202 whether or not the address belongs to an unverified
account. Both endpoints work while verification is disabled. Links work
once and expire after `EMAIL_VERIFICATION_TTL` (24h).

`POST /api/v1/auth/password/forgot` answers 202 for any address and mails
a link to `WEB_APP_URL/reset-password?token=...` only when an account uses
it. The frontend posts that token with the new password to
`/api/v1/auth/password/reset`, which signs the account out everywhere and
verifies its email. Reset links work once, void earlier ones and expire
after `PASSWORD_RESET_TTL` (1h). Signed-in users change their password with
`POST /api/v1/auth/password/change` and their current one; other devices
are signed out and the account gets a notification mail.

Set `ACCESS_TOKEN_TTL` (15m), `REFRESH_TOKEN_TTL` (30d) and
`SESSION_ABSOLUTE_TTL` (90d) in whole seconds or larger units.
Each protected request checks Redis and the database. An unavailable
check returns `SERVICE_UNAVAILABLE`. Declare access on each RPC with
`(api.policy.v1.access)`. Undeclared operations deny access.

### Roles and permissions

`make db-seed` creates three system roles. Administrators can change the
grants of all but `admin`; `internal/biz/permission.go` holds the catalog.

| Role | Gets |
| --- | --- |
| `admin` | Every permission |
| `qa_engineer` | Reads and writes everything in a Project, launches Test Runs, prompts the agent, claims Interactive Takeover, and manages Git Credentials and their own Auth Profiles and Agent Profile. Reads shared Auth Profiles, the MCP Catalog, Runner Settings and usage |
| `viewer` | Reads everything in a Project, with Environment Secrets and Browser Auth States by name only. No access to Auth Profiles, Agent Profiles, Git Credentials, the MCP Catalog, Runner Settings, usage and cost, or accounts |

`shared_auth_profiles:*` and `personal_auth_profiles:*` are separate
permissions. Upgrading an older installation turns its `user` role into
`viewer`: members stay, keep any extra grants and gain the read permissions.
A custom role named `viewer` becomes `viewer-custom`.

### Project access

A role says what a user may do, and access to a Project says where. Whoever
creates a Project owns it (`projects.owner_id`), and the users it is shared with
are in `project_members`. Only the owner edits or deletes the Project and manages
its Tracked Repositories, Target Environments, Environment Secrets and Branch
Mappings (`ownerPermissions` in `internal/biz/permission.go`). In everything else
members have what their roles grant, and an administrator the Project is shared
with is a member like any other. Others get 404, as for an unknown ID.
Administrators who are neither can read any Project except its Chat Threads, and
change nothing.
The ownership of a Project is unresolved (`ownershipUnresolved`) while it has no
owner, because the [upgrade](#upgrade-to-private-projects) could not tell who
created it or the account was deleted, and while
the account of its owner is deactivated. It stays open to its members and to the
oversight of administrators.

`GET /api/v1/projects` returns pages of the Projects that the caller owns or that
are shared with them, also to administrators. `scope` narrows that to `owned` or
`shared`, or widens it to `all`, which only administrators may ask for; others
get 403. `search` finds a part of the name or slug. `total` counts only what the
caller may see in that scope. Each Project has its `owner` and the caller's
`access`: their `relationship` and the `permissions` that hold there.

The owner shares a Project with individual users
(`api/project/v1/project_member.proto`). Whoever can read the Project sees its
members, but only the owner sees their email addresses, can search the active
users for somebody to invite, and invites or removes members. That needs
`projects:update` and no permission about accounts. Removing somebody ends their
access at once and keeps what they made; another invitation gives it back.

Removing a member also stops what they have going on in the Project, however it
was launched, and nowhere else:

- Their open event streams and previews end. A removed administrator keeps the
  read-only access of administrators: Test Runs and previews, but no Chat Threads
  and no control.
- Their queued and running turns and Test Runs are cancelled, and they lose
  control of a browser at once. What a turn had changed in the QA Assets is not
  committed.
- Their Scheduled Runs are [suspended](#run-presets-and-scheduled-runs), in the
  transaction that removes the member. An invitation does not enable them again.

This holds when the server dies right after the removal: turns and runs check the
access of their user again before they start, and a worker
stops running ones without a membership every 15 seconds. `biz.LostAccess.StopWork` does it all and
can be called again.

Other ways to lose access stop less. After a change of roles or a deactivation
nothing new starts, and an open connection or the control of a browser ends within
seconds, but a turn or run that has started goes on to its end. The same goes for a
deleted account. The QA Asset changes of such a turn are committed only if its user
may still prompt in the Project.

The owner can transfer the Project to a member
(`POST /api/v1/projects/{id}/transfer`) and stays as one. While the ownership is
unresolved an administrator gives the Project to any user instead
(`POST /api/v1/projects/{id}/recover`), and a deactivated owner becomes a member.
This is the only change administrators make to the Projects of others, and it
does not make them a member. A Project that has a working owner answers 409
`PROJECT_HAS_OWNER`. New owners need an active account and roles that grant
`projects:create`, `projects:update` and `projects:delete`
(`biz.ProjectOwnerRequirements`); anybody else is refused with 409
`PROJECT_RECIPIENT_INELIGIBLE`. `GET .../transfer-recipients` and
`GET .../recovery-recipients` find those who qualify. Chat Threads and Test Runs
stay with those who made them.

`biz.NewProjectAccess` decides all of this. The server applies it to the
`project_id` of each request before the operation runs, and
`service.Current(ctx)` then has only the permissions that hold in the Project. An
operation that names its Project differently says so with `project` in
`(api.policy.v1.access)`. One whose permission is about Projects and that names
none is refused. An operation that is for the owner alone, whatever the
permissions of others, sets `owner_only` there. Recovery sets `recovery`
(`biz.MayRecoverProjects`). Work that runs later for a user takes their permissions from
`biz.ProjectProfile`.

### Stored secrets

Encrypt credentials and secrets with `biz.SecretCipher` before storing them.
It binds each value to its row ID, so a ciphertext copied to another row does
not open.

### Auth Profiles

`/api/v1/auth-profiles/shared` manages the presets administrators keep for
the team, `/api/v1/auth-profiles/personal` the caller's own. Another user's
personal profile answers 404 to everyone, administrators included. Responses
never contain the token. Send `authToken` in a `PATCH` to rotate it, and
always together with a new `baseUrl`: a stored token is never sent to an
endpoint it was not entered for.

A `baseUrl` is https. Plain http, which exposes the token to the network,
works only for hosts that cannot be public: private IP addresses, names
without a dot and names under `.internal` or `.local`. Private addresses are
allowed, since teams run gateways inside their network. Loopback, link-local
and cloud metadata addresses are refused, and so are credentials, a query or
a fragment in the URL. Use `host.docker.internal` for a gateway on the Docker
host, because `localhost` in a runner is the runner itself. DNS is not
checked here: the network rules of a runner decide what it reaches, so private
addresses also need an entry in `RUNNER_ALLOWED_NETWORKS`, see
[Runners](#runners).

`biz.AuthProfileUsecase.Resolve` turns a user's choice of profile and model
into the credential for one agent turn.

### Target Environments

`/api/v1/projects/{projectId}/target-environments` holds a Project's Target
Environments with their web and API base URL. At most one is the default;
choosing another takes its place. Nothing is reachable through another
Project: every such request answers 404.

A base URL is http or https, also on a private address. The rest follows the
`baseUrl` rules above: no credentials, query or fragment, and no loopback,
link-local or cloud metadata address. The path keeps its final slash, because
Playwright resolves `./login` differently without it.

Open **Environments**, select an environment and set **Default branches** for
each repository. For example, the dev environment can use `develop` for the
backend and `dev` for the frontend. This selects the code for chats and test
runs without changing the deployment. In chat, **Settings → Branches** lets
you override the selection for just that thread.

**Branch Mappings** (`.../{targetEnvironmentId}/branch-mappings`) say which branch
of each Tracked Repository is deployed there. The list has one item per
repository, and one without a mapping uses its default branch. `status` tells
whether the last sync saw the branch:

| `status` | Meaning |
| --- | --- |
| `resolved` | `commit` is the tip of the branch |
| `not_synced` | The repository has no successful sync of its current remote yet |
| `missing` | The branch is not pushed yet or was deleted |

A mapping to a missing branch is accepted and kept. It never falls back to
another branch.

**Environment Secrets** (`.../{targetEnvironmentId}/secrets`) are write-only
credentials that tests read as environment variables. The API returns keys and
times. A key is upper case, such as `QA_PASSWORD`. Names that configure the
test process are refused, for example `PATH`, `DEBUG`, `CI`, `NODE_*`, `LD_*`,
`PLAYWRIGHT_*` and `PW_*`. So are the platform's own: `EDGERUNNER_*`,
`RUNNER_*`, `BASE_URL`, `WEB_BASE_URL` and `API_BASE_URL`. The full list is in
`internal/biz/environment_secret.go`. Add a name there before the platform
passes tests a variable the list does not cover.

Runs use three functions:

- `biz.BranchMappingUsecase.Resolve` pins a commit for every Tracked
  Repository, with optional overrides per repository.
- `biz.EnvironmentSecretUsecase.ForPlaywright` decrypts the secrets for the
  environment of a Playwright process.
- `biz.EnvironmentSecretUsecase.Names` lists their names for the agent.

### Agent Profiles and the MCP Catalog

`/api/v1/agent-profile` is the caller's own Agent Profile: extra
instructions, Skills, Remote MCP servers and the MCP Catalog entries they
enabled. No route names a user, and parts of someone else's profile answer
404 to everyone.

**Skills** are named like folders: lower-case letters, digits and hyphens.
Their frontmatter may only describe the Skill or narrow it. Fields that give
the agent more rights (`hooks`, `allowed-tools`, `shell`, `model`, `context`,
`agent`, `background`) and unknown ones are refused with their names, never
removed silently.

**Remote MCP servers** use `http` (Streamable HTTP) or `sse` and follow the
`baseUrl` rules above. The API returns header names, never values. Changing
the URL of a server with headers requires `headers` in the same `PATCH`. A
URL is readable by its owner and stored in clear text, so secrets belong in
headers.

**The MCP Catalog** (`/api/v1/mcp-catalog`) is the only source of local
`stdio` servers. Administrators name a command that is installed in the
runner image, never a command line, and describe its parameters. The name
and the command of an entry are final, because users gave their secrets to
that server.

| When an entry | users' selections |
| --- | --- |
| is disabled | stay, but the server does not run until the entry is enabled again; nobody can opt in meanwhile |
| loses a parameter | ignore its value, and drop it when next saved |
| gains a required parameter without a default | do not run until the user fills it in (`missingParameters`) |
| is deleted | are deleted with their values |

The runner starts a catalog server under this contract:

- The executable is `/opt/runner/mcp/<command>`, started directly: no shell,
  no arguments.
- Each parameter with a value arrives as the environment variable
  `MCP_PARAM_<name>`. The fixed prefix keeps an entry from setting variables
  such as `NODE_OPTIONS`. A launcher that turns one into an argument passes
  `--option=value` as a single argument, so a value never reads as an option.
- Nothing else of the runner's environment reaches the server, in particular
  not `ANTHROPIC_AUTH_TOKEN`.

Claude Code replaces `${NAME}` in its MCP configuration with variables of its
own environment. Header and parameter values that contain `${` are therefore
refused.

`biz.AgentProfileUsecase.Resolve` returns what a user's profile adds to one
agent turn, with decrypted values as `biz.Secret`.

## Test Artifacts

`biz.ArtifactStore` keeps reports, traces, videos, screenshots, logs and
agent transcripts: `Put`, `PutReport` (a directory with an `index.html`),
`Open`, `Delete` and `DeleteExpired`. The bytes go to `ARTIFACT_ROOT` or, with
`ARTIFACT_DRIVER=s3`, to a bucket of AWS S3, Cloudflare R2, MinIO, Garage or a
similar service; the `artifacts` table says what they are. Create the bucket
first: the credentials need to read, write and delete its objects and list
its multipart uploads. API and worker processes must share the storage.
Switching the driver moves nothing. Artifacts of the other driver stay
recorded but are neither served nor deleted until you switch back.

An artifact names its owner by type and ID (`owner_type`, `owner_id`), for
example `test_run`. That is not a foreign key, because the record must
outlive the owner until the bytes are gone, so whoever deletes an owner calls
`Delete` or `DeleteOwned` for its artifacts. Workers delete artifacts older than
`ARTIFACT_RETENTION_DAYS` every hour. `Keep` exempts one, such as the
transcript a Chat Thread resumes from.

`GET /api/v1/artifacts/{id}/files/{name}` serves a file with
`test_runs:read`, including byte ranges; `?download=true` saves it instead of
showing it. The files a report refers to are below the same path. Elements
that cannot send an `Authorization` header, such as `<video>` and `<iframe>`,
use the `url` from `POST /api/v1/artifacts/{id}/links`. It works for ten
minutes for that artifact only, and stops when the user signs out, is
deactivated or loses the permission or access to the Project.

Tests write these files, so nothing in them is trusted. Every file is served
with a sandboxing `Content-Security-Policy`: only reports run scripts, in an
origin of their own, and only `CORS_ORIGINS` may frame them. The Playwright
report works this way, but the trace viewer bundled with it does not, because
browsers give sandboxed pages no service worker.

## Streaming routes

Downloads, server-sent events and WebSockets are not Protobuf operations.
Describe them with a `server.RawRoute` and add it to `server.Services.Raw` in
`cmd/server/main.go`. The route gets the throttling, authentication,
permission check, audit, error format, logs and metrics of an operation, but
its handler runs without `REQUEST_TIMEOUT`. Name the Project in the path as
`{projectId}`, or find it with `Project`; otherwise the route is refused.
When that is not enough, as for private Chat Threads, decide in `Check` who may
reach the resource. Set `Live` on a connection that stays open: it then ends on shutdown and within seconds of the user losing
access. `service.SignedURL` makes a link for browsers, where `EventSource` and
`WebSocket` cannot send the header. The application's logs, traces and audit
records leave the token out; have a proxy in front do the same for paths
below `/api/v1/signed/`.

## Health and caching

Use `/livez` to check the process and `/readyz` to route traffic.
Both `/readyz` and `/health` return 200 when the database and Redis respond,
or 503 with `SERVICE_UNAVAILABLE` if either dependency is down.
Set `REDIS_ADDR` to override the local Redis address (`127.0.0.1:6379`).
The local Redis container accepts unauthenticated connections on loopback.
Inject `biz.Cache` only where needed. Queries bypass the cache by default.

## API documentation and generation

Open [Swagger UI](http://localhost:8000/docs) or download the
[OpenAPI specification](http://localhost:8000/openapi.json).
Both routes are disabled by default in production. Set `DOCS_ENABLED`
to `true` or `false` to override the default.

A fresh checkout builds with the committed bindings. After changing a
Protobuf definition, run `make proto-lint` and `make generate`, then commit
the updated bindings and specification. The first run downloads pinned
tools through Go. Run `make generate-check` to detect drift without
overwriting files. Use `make proto-breaking` to compare against the local
`main` branch or `make proto-breaking AGAINST=../baseline` for another checkout.

## Developer commands

| Command | Does |
| --- | --- |
| `make fmt`, `make fmt-check` | Format with gofmt, or list unformatted files |
| `make imports`, `make imports-check` | Organize imports with goimports (local module last) |
| `make lint` | Run golangci-lint with `.golangci.yml` |
| `make vet` | Run go vet |
| `make vuln` | Scan dependencies and the Go toolchain with govulncheck |
| `make generate-check` | Fail when committed generated files differ from their sources |
| `make test`, `make test-race` | Run the feature tests, optionally with the race detector |
| `make test-all` | Prepare the runner image and dashboard dependencies, then run dashboard unit, Go, browser and runner contract tests in sequence. Requires Go, Docker, Bun and the [dashboard browser](../web/README.md). |
| `make cover` | Run the tests with race detection and write `coverage.out` |
| `make build` | Build every command into `bin/` |
| `make image` | Build the production image |
| `make check` | Run the formatting, import, vet, lint, vulnerability and generation checks |
| `make ci` | Run everything the pipeline runs |

Pinned tools run through `go run`, so the first use downloads them. When a
check fails: run `make fmt` or `make imports` and commit the result; run
`make generate` and commit the regenerated bindings when `make generate-check`
lists files; fix the code that `make lint` or `make vet` reports. When
`make vuln` reports the standard library, install the latest Go patch
release; for a module, upgrade it with `go get module@fixed-version` and
`go mod tidy`. Race and coverage runs need cgo, so a C compiler.

## Request and response conventions

Import `buf/validate/validate.proto` for request rules. The server normalizes
email, name, description and search before validation. Use optional int32
fields for `page` and `limit` so missing values default to 1 and 20.
For updates, use optional scalars and wrap each repeated field in a message
with a single repeated field called `values`. HTTP clients send a plain array.
Omitting the field leaves it unchanged. Sending `[]` clears it.

A successful HTTP response is 201 for a `POST` operation named `Create...`,
204 when the response message has no fields and 200 otherwise. Declare
`(api.policy.v1.success_status)` on an RPC that needs another status.

Responses containing only a repeated `items` field become bare JSON arrays.
Use wrapper types for nullable fields. HTTP failures include `statusCode`,
`errorCode` and `message`. Validation adds `details` sorted by field path.
gRPC exposes the code in `google.rpc.ErrorInfo.reason` and field violations
in `google.rpc.BadRequest`.

## Project settings

Generated by kratos-craft version 0.2.0 for module `edgerunner`.

```text
transport=both db=postgres orm=gorm pattern=standard layout=layer dev-env=docker ci=none
email verification=false csrf=false install=false git=true
```

Override development settings through the process environment. Use
`APP_ENV=test` with separate credentials in `.env.test`. For production,
set `APP_ENV=production` and supply secrets through the environment.
Keep local environment files out of Git.

## Configuration

`configs/config.yaml` holds the defaults below. The process environment
overrides them, then `.env` (`.env.test` under `APP_ENV=test`); production
ignores both files. `.env.example` lists every setting: secrets first,
optional secrets empty, and the remaining defaults commented out. Durations
take units such as `30s`, `15m`, `24h` or `30d`; limits are
`<count>/<duration>`.

| Setting | Default | Purpose |
| --- | --- | --- |
| `APP_ENV` | `development` | `development`, `test` or `production`; read from the process environment only |
| `HTTP_ADDR` | `:8000` | HTTP listen address |
| `GRPC_ADDR` | `:9000` | gRPC listen address |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error` |
| `DOCS_ENABLED` | on outside production | Serve `/docs` and `/openapi.json` |
| `REQUEST_TIMEOUT` | `10s` | Deadline of each HTTP and gRPC request; the throttle's Redis call gets a quarter of it |
| `JWT_SECRET` | required secret | Signs access tokens; 32 random bytes or more |
| `OUTBOX_ENCRYPTION_KEY` | required secret | Encrypts pending mail; 32 random bytes as hex, kept across restarts |
| `SECRETS_ENCRYPTION_KEY` | required secret | Encrypts stored credentials and secrets; 32 other random bytes as hex. Losing it loses every stored secret |
| `DB_ADDR` | `127.0.0.1:5432` | Database host:port |
| `DB_USER` | `starter` | Database user |
| `DB_NAME` | `starter` | Database name |
| `DB_PASSWORD` | required secret | Database password |
| `DB_SSLMODE` | `disable` | Database TLS; production refuses `disable` except over loopback |
| `REDIS_ADDR` | `127.0.0.1:6379` | Redis host:port for revocation, throttling, cache and jobs |
| `REDIS_DB` | `0` | Logical Redis database, for sharing one Redis server |
| `SEED_ADMIN_EMAIL` | none | Administrator that `make db-seed` creates |
| `SEED_ADMIN_PASSWORD` | required secret for seeding | Initial administrator password, 8–128 characters |
| `ACCESS_TOKEN_TTL` | `15m` | Access token lifetime |
| `REFRESH_TOKEN_TTL` | `30d` | Sliding refresh lifetime |
| `SESSION_ABSOLUTE_TTL` | `90d` | Absolute login lifetime |
| `SELF_REGISTRATION_ENABLED` | `false` | Let anyone register as a `viewer`; otherwise administrators create accounts |
| `EMAIL_VERIFICATION_ENABLED` | `false` | Refuse login until the email is verified |
| `EMAIL_VERIFICATION_TTL` | `24h` | Verification link lifetime |
| `PASSWORD_RESET_TTL` | `1h` | Reset link lifetime |
| `CSRF_ENABLED` | `false` | Deny cross-site browser mutations |
| `CORS_ORIGINS` | `http://localhost:3000` | Comma-separated browser origins allowed to call the API |
| `TRUST_PROXY` | `false` | Take the client IP from `X-Forwarded-For`; enable only behind your proxy |
| `THROTTLE_LIMIT`, `THROTTLE_TTL` | `100`, `1m` | Requests per client IP across the API |
| `AUTH_THROTTLE_REGISTER` | `5/1m` | Registrations per IP |
| `AUTH_THROTTLE_LOGIN` | `10/1m` | Logins per IP |
| `AUTH_THROTTLE_MAIL` | `3/15m` | Forgot-password and resend-verification requests per IP |
| `AUTH_THROTTLE_RESET` | `10/15m` | Password resets per IP |
| `ARTIFACT_THROTTLE` | `3000/1m` | Files of Test Artifacts per IP, apart from `THROTTLE_LIMIT`: a report has many, and a video is read in pieces |
| `WORKER_CONCURRENCY` | `10` | Background jobs a worker process runs at once, 1–1000 |
| `OUTBOX_DISPATCH_INTERVAL` | `1s` | How often pending mail is handed to Redis, 1s–1h |
| `SMTP_ADDR` | `127.0.0.1:1025` | SMTP host:port; the default is the local Mailpit |
| `SMTP_USERNAME`, `SMTP_PASSWORD` | empty | SMTP credentials, set together; keep the password in the environment |
| `MAIL_FROM` | `Starter <no-reply@example.test>` | Sender of every mail |
| `WEB_APP_URL` | `http://localhost:3000` | Frontend that mailed links, exported QA Findings and failure webhooks open |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | empty (off) | OTLP/HTTP collector for traces |
| `METRICS_ENABLED` | `false` | Serve Prometheus `/metrics` |
| `METRICS_TOKEN` | empty | Bearer token for `/metrics`, 24 characters or more |
| `METRICS_ALLOWED_NETWORKS` | `127.0.0.0/8,::1/128` | CIDR prefixes that may scrape without the token |
| `WORKSPACE_ROOT` | `.data/workspaces` | Directory of the Workspaces mounted into runners |
| `GIT_MIRROR_ROOT` | `.data/mirrors` | Directory of the bare Tracked Repository mirrors, outside `WORKSPACE_ROOT` |
| `QA_ASSET_ROOT` | `.data/qa-assets` | Directory of the Projects' internal QA Asset repositories, separate from the other two |
| `GIT_SYNC_INTERVAL` | `5m` | How often every Tracked Repository is fetched |
| `GIT_SYNC_TIMEOUT` | `10m` | Longest sync of one Tracked Repository |
| `GIT_CA_FILE` | empty | PEM file of private certificate authorities that `https` remotes may use |
| `GIT_SSH_KNOWN_HOSTS` | empty | `known_hosts` file of the trusted SSH hosts; empty trusts the key a host presents first |
| `GIT_ALLOW_LOCAL_REMOTES` | `false` | Accept `file://` remotes and hosts on loopback or link-local addresses; refused in production |
| `WEBHOOK_ALLOW_LOCAL_RECEIVERS` | `false` | Accept failure webhooks on `http://127.0.0.1`; accepted under `APP_ENV=test` only |
| `RUNNER_EXECUTOR` | `docker` | What runs agent turns and Test Runs. `fake` follows test scripts instead and is accepted under `APP_ENV=test` only |
| `RUNNER_FAKE_DIR` | empty | Directory that tests share with the fake runners |
| `RUNNER_IMAGE` | `edgerunner-runner:latest` | Docker image of the runner |
| `RUNNER_NETWORK` | `edgerunner-runner` | Private Docker network that runners join; created when it is missing |
| `RUNNER_ALLOWED_NETWORKS` | empty | What runners may reach besides the public internet: comma-separated addresses or CIDR networks, each with an optional port, such as `10.1.0.0/16,10.2.3.4:8443` |
| `RUNNER_HOST_WORKSPACE_ROOT` | empty | `WORKSPACE_ROOT` as the Docker host sees it, when the server runs in a container and the path differs |
| `DOCKER_HOST` | empty | Docker Engine that runs the runners, such as `unix:///run/user/1000/docker.sock`; empty means the local socket, `/var/run/docker.sock`. See [Runner host](#runner-host) |
| `RUNNER_MAX_CONCURRENT` | `2` | Runners at once over all processes, 1–100. This and the next five apply until an administrator changes one, see [Guardrails](#guardrails) |
| `RUNNER_TURN_TIMEOUT` | `15m` | Longest Chat Thread turn, at most `8h` |
| `RUNNER_RUN_TIMEOUT` | `30m` | Longest Test Run, at most `8h` |
| `RUNNER_IDLE_TIMEOUT` | `10m` | How long a browser stays open that an agent has stopped using, at most `8h` |
| `RUNNER_MAX_PROMPT_TURNS` | `50` | Most agent turns one prompt may take, 1–1000 |
| `RUNNER_MAX_PROMPT_BUDGET_USD` | `0` | Most that one prompt may cost by the estimate of Claude Code, up to 10000; `0` sets no budget |
| `TAKEOVER_LOCK_TTL` | `30s` | How long control of a live browser outlasts the last sign of life of its holder, at most `10m` |
| `TAKEOVER_RECONNECT_GRACE` | `10s` | How long the holder has to reconnect after their live preview closed, at most `10m` |
| `ARTIFACT_DRIVER` | `local` | Where Test Artifacts are stored: `local` or `s3` |
| `ARTIFACT_ROOT` | `.data/artifacts` | Directory of the `local` driver, separate from the other three |
| `ARTIFACT_RETENTION_DAYS` | `30` | Days until a Test Artifact is deleted, 1–3650 |
| `ARTIFACT_RUN_MAX_FILES`, `ARTIFACT_RUN_MAX_MB` | `1000`, `500` | The most that one Test Run stores; it lists what was left out |
| `ARTIFACT_S3_ENDPOINT`, `ARTIFACT_S3_BUCKET` | empty | S3-compatible service and bucket of the `s3` driver |
| `ARTIFACT_S3_REGION` | `us-east-1` | Region used to sign S3 requests |
| `ARTIFACT_S3_ACCESS_KEY_ID`, `ARTIFACT_S3_SECRET_ACCESS_KEY` | empty | S3 credentials; keep the secret in the environment |

The generated `.env` enables metrics for the observability profile and
widens `METRICS_ALLOWED_NETWORKS` to the Docker network. Under
`APP_ENV=production` startup also refuses the development defaults that
cannot work in a deployment: `DB_SSLMODE=disable` unless `DB_ADDR` is a
loopback address such as a database proxy, a local or example host
in `WEB_APP_URL` or `CORS_ORIGINS`, Mailpit on a loopback `SMTP_ADDR`, and
an example domain (`example.test`, `example.com`, `localhost`) in
`MAIL_FROM` or `SEED_ADMIN_EMAIL`, and relative storage directories. The
production image sets the four directories below `/data`; mount a volume
there.

## Audit records

Logins, refreshes and refresh-token reuse, denied access, session
revocations, password changes, reset requests and resets, and every
role, user, Auth Profile, Agent Profile, MCP Catalog, Project, Project Member, Git
Credential, Tracked Repository, Target Environment, Branch Mapping,
Environment Secret and Runner Settings change are recorded with their outcome.
Each event is a log
line with the message `audit` and a row in `audit_events` (a collection in
MongoDB) holding the action (such as `auth.login` or `role.update`), the
outcome and failure code, the actor, session, target, client IP, request
ID and trace ID. Details carry only safe values such as permission names or
changed field names, never passwords, tokens, links or Skill contents. A failed write is
logged and never fails the request. Rows have no foreign keys, so they
outlive the users and roles they name; nothing deletes them, so archive or
prune old rows to suit your retention policy. Keep those of `project.create` until
the [upgrade to private Projects](#upgrade-to-private-projects) is done.

## Continuous integration

Run `make test-all` on a quiet host for the combined test budget. The timer
starts after image and dependency preparation. It includes test setup and
teardown. The command lets every suite finish, reports elapsed time and
fails on a test failure or a run over 600 seconds. To try a tighter limit,
set `TEST_BUDGET_SECONDS` on the make command. See [AGENTS.md](../AGENTS.md)
for focused checks while editing.

No pipeline was generated. Run `make ci` before pushing: it runs the
checks, the tests with race detection and coverage, the build and the
production image. To add a pipeline later, create a scratch project with
the same choices and `--ci github` or `--ci gitlab`, then copy its
`.github/workflows/ci.yml` or `.gitlab-ci.yml` and the "Continuous
integration" section of its README.


## Layout

Packages follow the Kratos layer-first layout. `internal/biz` holds the
domain types, operations and the repository ports they need, such as
`biz.User` and `biz.UserRepo`. `data.Store` in `internal/data`
implements those ports.
`internal/service` maps them to the API, as in `service.UserService`, and
`internal/server` registers the services on each transport.
`cmd/server/main.go` wires the layers together explicitly.


## Git repositories

The server speaks Git itself through go-git (`internal/gitstore`), so the
production image needs no `git` command. Only tests run the `git` command,
as the reference to compare with.

Each Tracked Repository has a bare mirror under `GIT_MIRROR_ROOT`, at
`<repository ID>/current`. Workers fetch it when it is registered or
changed, on request and every `GIT_SYNC_INTERVAL`. One worker syncs a
repository at a time; if that worker crashes, another can take over two
minutes later. Branches and tags change together at the end of a sync, so a
failed or interrupted one leaves the previous state readable. The API and
the workers must share the storage directories.

Remotes use `https` with an access token or SSH with a private key. Tokens
and keys are encrypted with `SECRETS_ENCRYPTION_KEY`, decrypted only in
memory during a sync, and never returned. A token is sent only to the host
it was stored for. Without `GIT_SSH_KNOWN_HOSTS`, the
first sync of a Tracked Repository trusts the key its SSH host presents and
later syncs accept no other. Nobody checks that first key, so compare the
fingerprint in the API with the one your Git host publishes, or list the
trusted hosts in a `known_hosts` file. HTTPS connections honour the usual
`HTTPS_PROXY` and `NO_PROXY` variables; SSH connections are direct. The
server connects to no loopback, link-local or cloud metadata address, which
also rules out a proxy on its own machine.

The Repository Explorer (`api/project/v1/repository_explorer.proto`) reads
the mirrors directly, without a checkout, so users on different branches
never affect each other. A read that overlaps with a sync starts over when
the mirror changed underneath it. Large files, directories, diffs and
histories are cut or paged; the limits are constants in
`internal/gitstore/{refs,history,tree,diff}.go`, whose functions read any
repository. Comparing two refs starts at their merge base, as a pull request
does.

Each Project also has an internal bare repository for its QA Assets, at
`<project ID>` under `QA_ASSET_ROOT`. Back this directory up: unlike the
mirrors, it cannot be fetched again. It starts with the files in
`internal/gitstore/template`, whose README explains the folders. Every edit in
the dashboard, agent turn and revert is one commit there, made by the platform
and never pushed anywhere. The last paragraph of its message names the user
(`Actor-Id`) and the commit a revert undid (`Reverts-Commit`). The history is
shared, so it says nothing about the Chat Thread of an agent turn: the API tells
only the creator of the thread, from the database. Commits of earlier versions
quote the prompt and name the thread (`Chat-Thread-Id`). They stay as they are, and
the API shows `Agent turn` instead, also in reverts of them. Commits of one Project wait for each other on its database
row, so don't commit to the repository by other means.

A Project has at most 5000 QA Asset files. The dashboard saves text up to
1 MiB, and an agent turn commits files up to 5 MiB and 50 MiB together.

## Runners

Agent turns and Test Runs happen in ephemeral runner containers (ADR-0001).
`biz.RunnerExecutor` is the only way to one: create a runner on a Workspace,
run a turn or Playwright in it, destroy it. `internal/runner` implements it on
top of a `Launcher`, which supplies the container, and talks to the daemon
inside over the container's standard streams. That works without a route
between the two, so no port is published and the runner cannot call the
control plane. `internal/runner/protocol` documents the protocol,
`internal/runner/docker` is the launcher for the Docker Engine, and
`runner/runnerd` the daemon.

- `internal/workspace` prepares what a runner sees: the QA Assets to edit, a
  directory for artifacts and a snapshot of each Tracked Repository at a
  commit, without Git data, links or executable files. Snapshots live under
  `WORKSPACE_ROOT` and are shared between runs; a periodic job deletes them a
  day after their last use. Workspaces that a crash left go a day after the
  longest run that the guardrails can allow (`biz.MaxRunnerTimeout`). The
  mirrors and the QA Asset history are never mounted.
- The token of the Auth Profile is only in the environment of Claude Code, and
  the headers and parameters of MCP servers only in a file on a tmpfs.
  Environment Secrets go to the Playwright process alone.
- The tools of the built-in Platform MCP server are Go functions of the control
  plane (`biz.AgentTool`). `biz.PlatformTools` makes those that read Git history
  and the names of Environment Secrets. To add a tool, append it to
  `biz.AgentTurn.Tools`; the runner image does not change.

### Runner image

`make runner-image` builds it as `edgerunner-runner:latest` (override the
tag with `RUNNER_IMAGE=`) on the Docker host, for amd64 or arm64.
`docker compose up` does so when the image is missing, and
`docker compose build runner` again after a change. All of them build on
the active engine of your Docker CLI. For a server on the host, make sure that
this is the engine of its `DOCKER_HOST`: the CLI does not read that from
`.env`. The server
does not pull images: build or pull `RUNNER_IMAGE` on the host before you
start it, and again with each release, because the server and the image must
speak the same protocol version. The image holds a pinned Claude Code, the
packages of `runner/node`, Playwright with its browsers, the programs of the
live preview, and the commands of the MCP Catalog in `/opt/runner/mcp`. To add
a command, put an executable there in an image built on this one.

Playwright runs with `runner/playwright/playwright.config.ts`, which takes over
the `playwright.config.*` of the QA Assets. The platform decides where files
go, the reporters and whether the browser is headless. Traces, screenshots and
videos are on unless the Project's configuration says otherwise. An API-only
run has no browser at all, and uses only the Playwright project named `api`
when there is one.

### Runner host

The server needs access to a Docker Engine, which amounts to root on that host.
In a container, mount the socket and let the server's user open it (`-v
/var/run/docker.sock:/var/run/docker.sock --group-add <group of the socket>`).
The engine mounts Workspaces by their path on its host, so the simplest setup
gives `WORKSPACE_ROOT` the same path inside and outside the container (`-v
/srv/qa:/srv/qa`). Otherwise set `RUNNER_HOST_WORKSPACE_ROOT`. `compose.yaml`
does this for the development container, with the socket at
`/var/run/docker.sock`; set `DOCKER_SOCKET` in `.env` when the engine has it
elsewhere.

A server on the host uses the engine at `/var/run/docker.sock`. Set
`DOCKER_HOST` when yours listens elsewhere, for example with rootless Docker;
`compose.yaml` overrides it in the development container. The server ignores
the contexts of the Docker CLI, but `docker context inspect` prints the address
of the active one. `DOCKER_CERT_PATH`, `DOCKER_TLS_VERIFY` and
`DOCKER_API_VERSION` count too, in the process environment only and not in
`.env`.

When the engine does not answer or has no runner image, the server logs a
warning at startup and starts anyway: only agent turns and Test Runs fail. A
process in the `api` role starts no runners and does not check.

A container starts as root with the capabilities to mount and to set up its
network. It makes all mounts noexec and Tracked Repositories read-only,
installs the network rules, checks that both took effect, and then gives up
root and every capability for good. When a step fails, for example because the
kernel lacks nftables, no runner starts and the error says why. Docker's
AppArmor profile forbids mounting, so on a host with AppArmor runners start
with `apparmor=unconfined`. SELinux is not supported yet.

A runner ends with its connection to the server, also when the server crashes.
Every five minutes a worker removes containers that are left all the same. It
only touches those with the label `edgerunner.runner`.

### Runner network

A runner reaches public addresses and DNS. It does not reach private,
loopback, link-local and other special addresses, which include the Docker
host, other containers and most databases. Nothing can connect to a runner, so
runners do not reach each other either.

Allow what your tests need with `RUNNER_ALLOWED_NETWORKS`: private Target
Environments, an LLM gateway or MCP servers inside your network. Names do not
work, since the rules apply to addresses. Prefer single ports, above all on the
Docker host, where the API and the database may listen as well. Runners know it
as `host.docker.internal`; this prints its address:

```sh
docker run --rm --add-host host.docker.internal:host-gateway --entrypoint getent \
  edgerunner-runner:latest ahostsv4 host.docker.internal
```

Some addresses stay closed whatever you allow: cloud metadata services, and
`DB_ADDR`, `REDIS_ADDR`, `HTTP_ADDR` and `GRPC_ADDR` as the server itself uses
them. That does not cover other ways to the same services, such as a port that
Docker publishes on the host or a public address of the API.

### Testing runners

Tests use fake runners that speak the real protocol and follow scripts, also
in the compiled server: see `internal/runner/fake`, and `ScriptRunner` and
`RunnerRequests` in `tests/support`. `make runner-contract` builds the image and
tests real containers of it against a fake LLM endpoint (`tests/contract`). Run
it after a change to the image, the daemon, the launcher or the arguments of
Claude Code and Playwright. It is not part of `go test ./...`.

#### Live previews without a browser

A fake run with a screen (`ui_live` or `exploratory`) serves a real RFB stream of
640 by 360 pixels, so noVNC shows it like any other. Script it with `screen`
steps, here for a browser spec in `web/e2e`:

```ts
await scriptRunner(stack.runnerDirectory, {
  match: 'watch.spec.ts',
  playwright: [
    { waitFor: 'launched' },                    // The preview is "starting".
    { screen: { color: '#ff0000' } },           // "live", all red.
    { waitFor: 'seen' },
    { screen: { color: '#0000ff', x: 100, y: 100, width: 50, height: 50 } },
    { waitFor: 'over' },                        // The run ends: "ended".
  ],
})
```

Then compare pixels of noVNC's canvas, and let the script go on with
`signalRunner`. Without a `screen` step the screen is grey from the start. A
keyboard or pointer event that reaches the browser is written to
`input/<n>.json` in the directory of the fake runner, so an empty or missing
folder proves that a viewer only watches.

An [Interactive Takeover](#interactive-takeover) works with the fake runner. Each step
of the script is an action, so claiming control during a `waitFor` gives `pausing`, and
`signalRunner` makes it `paused`: the next step waits for the release. Keys and clicks
of the holder are in `input/<n>.json`. `authState` of a script is the session that
saving returns, in the format of Playwright's `storageState`; without it there is one
cookie and one entry in the local storage, and `null` stands for no open page. The file
`auth-state.json` in a request of the fake runner shows with which session a run
started. `sessionUnknown: true` in a script makes the session of the holder impossible
to read, so the run stores only its pictures. Set `TAKEOVER_LOCK_TTL` and `TAKEOVER_RECONNECT_GRACE` of the server to a few
seconds to see control end.

```ts
await scriptRunner(stack.runnerDirectory, {
  match: 'login.spec.ts',
  playwright: [
    { screen: { color: '#ff0000' } },
    { waitFor: 'action' },                      // Claim: "pausing". Signal: "paused".
    { screen: { color: '#0000ff' } },           // After the release.
    { waitFor: 'over' },
  ],
})
```

For `browser_explore`, a turn calls the tool and the script of its browser answers
with `answer` steps:

```ts
await scriptRunner(stack.runnerDirectory, {
  match: 'Explore',
  turn: [{ tool: { name: 'browser_explore', input: {} } }, { waitFor: 'done' }],
})
await scriptRunner(stack.runnerDirectory, {
  playwright: [
    { screen: { color: '#ff0000' } },
    { answer: { url: 'https://dev.acme.test/', title: 'Shop', snapshot: '- button "Buy" [ref=e2]' } },
  ],
})
```

### Guardrails

`GET|PATCH /api/v1/runner-settings` holds the limits of the runners: how many
run at once, the timeouts of a turn, of a Test Run and of a browser that an agent
[left open](#exploring-with-the-agent), and the most calls to the model and cost of one prompt. Only `admin` gets
`runner_settings:update`. The `RUNNER_*` configuration applies until the first
change, which stores all of them in PostgreSQL. Every process reads them when a
run gets its runner, so a change needs no restart and never touches a run that
has started.

`biz.LimitedRunners` wraps the executor and counts the runners of all processes
in Redis. Turns, queued Test Runs and those that an agent starts share one
ceiling:

- Work that finds no slot stays `queued`, with `waitingForRunnerSince`, however
  long it takes. It can be cancelled, its timeout has not begun and nothing is
  prepared for it. The work that was asked for first goes first, whether it is a
  turn or a Test Run.
- A Test Run that an agent starts takes a free slot. When there is none, it
  shares the slot of its turn, one at a time, because the turn waits for it: if
  it waited for another turn to end, a ceiling of 1 or enough busy turns would
  block forever. So **there can be up to twice as many containers as slots**;
  size the server for that. See ADR-0006.
- A slot is free when its runner is gone, however that happened. A worker renews
  its slots, and those of one that was killed are free after 30 seconds. While
  Redis is down nobody gets a slot. A runner that outlives the outage counts
  again afterwards, and may put the count above the ceiling for a while.

A tool that starts a runner of its own during a turn calls
`LimitedRunners.Reserve` with `Within: scope.Reservation`, and passes the result
in `RunnerSpec.Reservation`. Without that it can block the turn.

### Usage

`GET /api/v1/usage` adds up the tokens, cost and duration of Chat Thread turns
by Project, user or Chat Thread, for a period, and needs `usage:read`. It covers
the Projects that the caller owns or is a member of, and for administrators
everything, including deleted Projects. Chat Threads are private: by Chat Thread
callers see their own, and one group per Project for all others, without an ID or
title. A filter with the thread of somebody else matches nothing. Every
turn that a worker started counts in the moment it ended, also when it failed or
was cancelled. The tokens include those of an answer that was cut off. What
Claude Code did not report is counted as unknown, never as zero. `usage_records` outlives the turn, its thread, Project and user: it keeps
their IDs, and no prompt, title or name.

## Test Runs

`/api/v1/projects/{projectId}/test-runs` runs Test Specs against a Target
Environment without an agent. `api/project/v1/test_run.proto` describes the
operations, the failure codes and the live events. A run is queued, and a
worker executes it in a runner of its own as soon as the
[guardrails](#guardrails) allow it.

- A run is never started twice. PostgreSQL lets one worker start it, and the
  worker holds a lease in Redis while it runs. When a worker is stopped, it ends
  its runs as `WORKER_STOPPED`. When it crashes, another worker ends them as
  `WORKER_LOST` within a minute and removes their Workspaces.
- A queued run checks again right before it starts that its owner may launch it.
  Otherwise it ends as cancelled, `LAUNCHER_NOT_PERMITTED`.
- Running the tests of a colleague again is an ordinary launch with the
  configuration of their run. It belongs to whoever asks for it, needs their
  permissions for all that it uses, such as a Browser Auth State, and leaves the
  first run, its Chat Thread and its Run Preset alone.
- The run does not see product code. The refs of the Tracked Repositories are
  recorded at the launch, and one that cannot be resolved blocks nothing.
- The agent launches runs with `run_playwright_ui` and `run_playwright_api`.
  They test a copy of its uncommitted files, need `test_runs:create`, and end
  with the turn. Runs stay when their Chat Thread is deleted.
- Deleting a Project stops its runs and deletes their Test Artifacts.

Playwright leaves its files in the runner's `/artifacts`: the HTML report in
`report/`, the JSON report in `report.json`, and anything else, such as
`test-results/`, by its extension. One run stores at most
`ARTIFACT_RUN_MAX_FILES` files and `ARTIFACT_RUN_MAX_MB`. What does not fit is
listed on the run with a reason, and so is what cannot be stored for another
one. The output of the run is `run.log`, up to 10 MiB. The trace viewer that
Playwright copies into a report, `report/trace/`, and its own note
`test-results/.last-run.json` are left out on purpose.

### Test Run Owner

`launchedBy` of a run is its Test Run Owner: the user who launched it, by hand or from a
Run Preset, who prompted the agent that did, or who was the last to save the Scheduled Run
before the launch. That never changes, also when the schedule gets another owner.

Whoever has `test_runs:read` in the Project inspects a run and watches it. Only the owner
controls it: cancels it, takes over its browser and saves a Browser Auth State from it.
They need the permission of each action and still have to be in the Project. Neither the
Project Owner nor an administrator can do it for them: they get 403 `AUTH_FORBIDDEN`. After
the account of the owner was deleted, nobody controls the run. `canControl` of a run tells
the caller whether they may. The agent ends its own runs, and the platform ends
those that take too long.

### Live preview

A run with the mode `ui_live`, and one by the agent's `browser_explore`
(`exploratory`), has a browser with a window that people can watch from its start
to its end (ADR-0003, ADR-0007). `preview` of a run is `starting`, then `live`,
then `ended`; other modes have `none`. Every change is an event `preview {state}`
of the run. It is `live` once the window of the browser is there, or 20 seconds after
the start of a run that has not opened one: then the screen is still empty.

Whoever has `test_runs:read` may watch, up to 12 viewers per run.
`POST .../test-runs/{id}/preview-links` returns the URL of a WebSocket that works
for ten minutes; an open one goes on after that. Give it to noVNC:

```js
const { url } = await createPreviewLink(run.id)
const socket = new WebSocket(new URL(url, apiOrigin.replace(/^http/, 'ws')))
socket.binaryType = 'arraybuffer'
socket.addEventListener('close', ({ code, reason }) => { /* see below */ })
const rfb = new RFB(canvasParent, socket)
rfb.viewOnly = true
rfb.scaleViewport = true
```

- There is no subprotocol and no password. The size is 1280 by 808 pixels, the
  page with the bars of its window.
- The socket opens at once. While the browser is `starting`, or its run is
  queued, nothing arrives and noVNC is `connecting`: show the `preview` of the run.
- The server says why it closes the socket:

| Code | Reason | Meaning |
|---|---|---|
| 1000 | `ended` | The browser is gone: the run ended, was cancelled or crashed |
| 1001 | `shutdown` | The API restarts: open a new link |
| 1002 | `protocol` | The viewer sent something that is not RFB |
| 1008 | `access_lost` | The user was signed out, deactivated or lost the permission or the Project |
| 1011 | `lost` | The worker is gone. Open a new link: it ends as `ended` once the run does |
| 1013 | `too_many_viewers` | Try again later |

Viewers only watch, except the [owner](#test-run-owner) of the run while they have
[control](#interactive-takeover). The API parses what each of them sends
(`rfb.Filter`) and drops keys, pointer events and the clipboard, whatever noVNC is
told; the VNC server in the runner would accept them from anybody.

The bytes of a viewer go from the runner through the worker and Redis to the
API, which need not reach each other. At most 512 KiB of a viewer wait in Redis
and 8 MiB in the runner. A viewer who reads slowly gets fewer pictures and holds
up nobody else. The screen shows Environment Secrets that a page shows, like
screenshots and videos do.

`slowMotionMs` of a run, from 0 to 2000, makes the browser wait before each
action. That of a chat turn does so for `browser_explore`. In both, a drawn
pointer moves to where Playwright clicks and a frame marks the element, because
Playwright does not move the pointer of the screen. That one waits in a corner.

### Interactive Takeover

The [owner](#test-run-owner) of a live run, with `interactive_takeover:claim`, can take
control of its browser, `ui_live` or `exploratory`, to do what a test cannot: sign in with SSO, enter
a one-time code, solve a CAPTCHA. Playwright stops before its next action, and the
keyboard and pointer of that user's live preview reach the browser. Everybody else
goes on watching. `api/project/v1/interactive_takeover.proto` has the operations.

```js
const { url, viewerId } = await createPreviewLink(run.id)   // As for watching.
const { takeoverId } = await claimTakeover(run.id, { viewerId })
rfb.viewOnly = false
// After the WebSocket closed: open a new link, then
await renewTakeover(run.id, { takeoverId, viewerId: newLink.viewerId })
```

**One holder.** Control belongs to one tab: to the `takeoverId` that only the claim
returns, and to the preview of its `viewerId`. Another claim gets 409
`TAKEOVER_HELD`, whose `details` name the holder, also from another tab of the same
user. A link gives control to the first preview that opens it, so a copied one only
watches. Whoever has `test_runs:read` sees who has control: `GET .../takeover`, and
an event `takeover {holder, automation, ended}` of the run at each change.

**Automation.** `automation` is `running`, `pausing`, `paused` or `none`. An action
that began before the claim cannot be stopped, so the state is `pausing` until it
ends. The holder has control during that time as well, because the action may wait
for just what they do. New tabs, pop-ups and browser contexts pause too, and so does
the end of a test, before Playwright closes the browser. Two actions that a Test Spec
does at the same time in one context cannot both be held, and code without
Playwright, such as a timer, goes on.

**Time.** No test timeout runs from the claim to the release. The time limit of the
run does, since a runner must not be occupied for ever: `timeLimitAt` says when the
run is stopped. A timeout that an action has of its own, such as the 5 seconds of
`expect`, runs on while the state is `pausing`. `pausedMs` of the run is how long the
automation stood still. It is part of `durationMs`, but not of the tests' durations.

**The end.** Control ends when one of these happens, and `ended.reason` tells which:

| Reason | When |
|---|---|
| `released` | The holder gives it back |
| `disconnected` | The holder's preview closed and no other took its place for `TAKEOVER_RECONNECT_GRACE` |
| `expired` | There was no sign of life for `TAKEOVER_LOCK_TTL`, for example because the network is gone. An open preview answers the pings of the server, so a tab in the background keeps control |
| `access_lost` | The user signed out, was deactivated or lost the permission or the Project. It takes up to about two seconds |
| `run_ended` | The run ended, was cancelled or reached its time limit |

Then nothing more of the holder arrives, the keys and buttons they still press are
let go of, and only after that the automation goes on. Held keys are also let go of
at the moment when a preview closes.

**What the holder can do.** Everything that the browser offers, within these limits:

- They may leave the Target Environment, because a login often is elsewhere. The
  [network rules](#runner-network) of the runner still apply. The automation goes on
  with whatever page is there, so go back before you release.
- There is no clipboard in either direction. A dashboard can type a text for the
  user, key by key.
- File dialogs do not open and `file:` addresses are blocked, except below `/qa`:
  they would show files of the runner such as a Browser Auth State. Test Specs choose
  files as always (`setInputFiles`).
- Closing the page or the window is possible, and the test then fails.

**What the run remembers.** What the holder types is treated like an Environment
Secret of the run, so that a personal password does not end up in a trace that
everybody can open. So is the session: before the automation goes on, and at the end
of the run, the runner hands the cookies, the storage and the `Authorization` headers
of the browser to the redactor. That stays in memory, and saves no Browser Auth State.
The log, the results and the files are redacted with all of that when the run ends.
When the runner cannot hand over a session, because the browser crashed or does not
answer, nobody knows what to redact. Then only screenshots and videos of the run are
stored. `omittedArtifacts` names the log, the reports, the traces and the other files
with the reason `session_unknown`.
See [what cannot be redacted](#environment-secrets-in-results).

**With an agent.** During `browser_explore` the agent waits while a person has
control, also at the end of its turn. After that its next steps are not done, because
it does not know the page any more: it gets the page as it is, with a note. A call that
was under way when the person came waits as well. The agent never gets a view of the page
from that time, nor the errors and requests that the browser reported meanwhile.

### Browser Auth States

`POST .../test-runs/{id}/auth-states {label, takeoverId}` saves the session of a live
browser for the Target Environment of its run: the cookies, local storage and
IndexedDB of the browser context that was opened last, up to 1 MiB. Session storage is
not part of it. Only the [owner](#test-run-owner) of the run can, with
`browser_auth_states:create` and `interactive_takeover:claim`. While somebody has control only they can save, because
the session may be their own.

- `authStateId` of a Test Run or Run Preset makes browsers and API requests start with
  the session, in every mode. It replaces the `storageState` of the Playwright
  configuration; a `test.use` in a Test Spec wins. Tokens in the storage count for pages
  only: for `request`, Playwright sends the cookies. Using a state needs
  `browser_auth_states:read` besides `test_runs:create`.
- A label that is taken is 409 `BROWSER_AUTH_STATE_LABEL_TAKEN`. With `replace: true` the
  new session takes the place of the old one and keeps its ID, so that Run Presets and
  schedules use it from then on. That is how to renew an expired login: the platform
  does not notice when the product ends a session, the tests do.
- A state belongs to one Target Environment and is deleted with it. When it is deleted
  before a queued run starts, the run ends with `BROWSER_AUTH_STATE_DELETED` instead of
  testing signed out.
- The worker with the runner encrypts the session with `SECRETS_ENCRYPTION_KEY` before
  it stores it. It passes neither the API nor Redis, and no response has more than the
  label and how many cookies and origins there are. A run gets it as a file in the
  memory of its runner, which ends with the run. The values of cookies, and texts in the
  storage that look like tokens, are redacted like Environment Secrets, also in the run
  that the state was saved from.

### Exploring with the agent

`browser_explore` gives the agent a browser on the Target Environment. The first
call opens it in a runner of its own, and it stays open until the agent closes it
or the turn ends. A call has up to 20 steps, such as `open`, `click` and `fill`,
and answers with an accessibility snapshot of the page, whose refs name the
elements for the next steps, and with a locator for each element that was used.

- The session is one Test Run of the mode `exploratory`, linked to the Chat
  Thread, with a trace, a video, screenshots and a log of its steps. Its artifact
  `agent-transcript.txt` (`agent_log`) has every call: the steps that the agent asked
  for and what it got to see. It is part of the conversation: only the creator of the
  Chat Thread can list, link or open it, nobody once the thread is deleted, and it
  cannot be evidence of a QA Finding. The other artifacts are shared. The runs of `run_playwright_*` have none, since the agent
  does nothing while they run: `run.log` and the results tell what happened, and the
  Chat Thread why.
- The agent can use the browser and nothing else: it sends no scripts, and opens
  only addresses of the Target Environment. Links may lead elsewhere.
- It types an Environment Secret by its name. The runner fills in the value, on
  pages of the Target Environment only, and the answers show `[REDACTED]`, however
  short the value is.
- Texts of a page are cut, redacted and marked as data. The agent gets no pictures.
  What is in a password field shows as `(hidden)`.
- A browser that neither the agent nor a person with control has used for
  `idleTimeoutSeconds` of the [guardrails](#guardrails) is closed, because it occupies a
  runner. The next call says so, and the one after that opens another browser.
- While the browser is open, `run_playwright_*` asks the agent to close it first:
  a turn has one runner besides its own.

### Environment Secrets in results

Only the Playwright process gets the Environment Secrets. `internal/redact`
replaces their values by `[REDACTED]` in titles, errors, output, events and
stored files, also inside JSON, URLs, HTML, Base64, hexadecimal text, ZIP
archives such as traces, and the page of the HTML report. Chat Threads use it
too. It protects against accidents, not against a test that hides a value on
purpose. These still show a secret:

- **Screenshots and videos**, also those inside traces and reports. Playwright
  records what the page shows, and a password field that a test makes visible
  is visible.
- Values under 4 bytes, and values of letters only under 6. Such a value is an
  ordinary word or number, and replacing it would garble every text for people. The
  model gets nothing of them: the answers of the tools that use a browser or run
  tests, and the QA Findings that the agent drafts, are redacted whatever the length,
  even when that garbles words. That holds for Environment Secrets and for what a
  person typed, unless it is a single character, but not for short cookies, most of
  which are settings. Base64 is
  found for values of 5 bytes or more, except for up to 6 bits at each end.
- A value that is split up, reversed, hashed or encrypted, or in Base64 with
  line breaks.
- Other compressed formats than ZIP, for example a `.gz` file or a PDF that a
  test attaches.
- What a person typed during an [Interactive Takeover](#interactive-takeover) and
  put together with the mouse, or with characters that need several keys. Parts of a
  text also show where the page used them while the person was typing, for example a
  search with every letter.
- **What live viewers saw.** Events cannot be taken back. Until a person has completed a
  text with Enter, Tab or a click, or a session is known because control ended, the
  output and errors of tests can show it live. Whoever opens the events of the run gets
  them for up to ten minutes after its end. What is stored is clean from the end of the
  run on, unless its worker crashed.
- After a login by a person: tokens that a page only keeps in memory and never sends as
  an `Authorization` header, those in the session storage or in a database that Playwright
  cannot read, and personal data on the pages. When the session is unknown, titles and
  errors in the results can show it as well.
- An Environment Secret in product code or QA Assets: the agent reads those as they are.
- An Environment Secret that was changed after the run: only the values at the
  start of the run are known.

A file that cannot be searched, because it is damaged or has more than 64 MiB
of text, is not stored.

## Scenarios and tags

`/api/v1/projects/{projectId}/scenarios`, `/test-specs` and `/test-tags` list what
the QA Assets test. `api/project/v1/scenario.proto` describes them, and the
README of every Project's QA Assets describes the format of a Scenario.

- Nothing is stored. Each request compares the latest commit with the index in
  memory and reads the files that changed, so an edit, an agent turn and a
  revert all show at once.
- Test Specs are untrusted code, so `internal/qaindex` only reads them. It finds
  tags in titles and in `tag`, also those of `test.describe` blocks around a
  test. It cannot know titles and tags that the code computes, the number of
  tests that a loop makes, tests declared through a wrapper function, or tags
  that the Playwright configuration adds. The file then has a `problem` where
  that can be told. `--grep` still finds these tags when the tests run.
- A malformed file is listed with its problems. One index reads files up to
  1 MiB and 64 MiB of them, and lists 200 entries per file and 10,000 per Project.

## Run Presets and Scheduled Runs

A Run Preset saves the Target Environment, selection, mode, retries, slow motion,
capture settings and [Browser Auth State](#browser-auth-states) of a Test Run.
Another Target Environment needs another state, or none. When its state was deleted,
a launch is 409 `RUN_PRESET_AUTH_STATE_MISSING`. `POST .../run-presets/{id}/launch` starts one,
in another mode if the request names it: `ui_live` is "Run & Watch Live". Slow
motion applies to live runs only. The capture settings override the Playwright
configuration of the Project, but not a `test.use` in a Test Spec.

A Scheduled Run launches a preset by a cron expression in a time zone. Workers
look for due schedules every ten seconds.

| Situation | What happens |
| --- | --- |
| Mode | `ui_headless`, or `api_only` when the preset is, always with traces, videos and screenshots |
| The previous run has not ended | The time is skipped, `PREVIOUS_RUN_ACTIVE` |
| No worker ran for a while | One run makes up for all missed times, then the schedule goes on |
| Clocks go forward | A time that is skipped runs once, right after the change |
| Clocks go back | A time that is repeated runs the first time. With `*` for the hour, both hours count |
| A worker crashes | Another one finishes. The ID of a run is stored before the run, so there is never a second one |
| The platform cannot create the run | `INTERNAL`, and it is tried again for an hour |
| The Target Environment was deleted | `ENVIRONMENT_MISSING`, until the preset has another one |
| The Browser Auth State was deleted | `AUTH_STATE_MISSING`, until the preset has another one or none. It never runs signed out instead |
| The Browser Auth State was replaced | The runs use the new session |
| The owner is removed from the Project | The schedule is suspended: `enabled` is false and `suspension` says `OWNER_REMOVED`. It stays so after another invitation, until somebody enables it. One that a user paused has no `suspension` |
| The owner had no access when existing Projects [became private](#upgrade-to-private-projects) | Suspended in the same way, with `OWNER_WITHOUT_ACCESS` |
| The owner is deactivated, deleted or may not launch Test Runs or use the Browser Auth State | No run, `OWNER_DEACTIVATED`, `OWNER_DELETED` or `OWNER_NOT_PERMITTED`. The schedule stays enabled and works again when the owner does, or after somebody else saves it |

The owner is the user who saved the schedule last, because its runs act for that
user: otherwise a change could use the rights of somebody else. Saving needs
`test_runs:create`. Disabling a schedule and changing its webhook keep the owner:
a disabled schedule launches nothing until somebody enables it, who then owns it.
Runs that were launched before keep [theirs](#test-run-owner).
A change of the preset applies to its schedules at once, whoever makes it.
`lastDue` on the schedule says what came of the latest time. A preset with
schedules cannot be deleted, and runs survive both.

### Failure webhooks

A schedule can report runs that end as `failed`, `timed_out` or `error` to Slack,
Discord or any other receiver of JSON, but not a cancelled run. It also reports
that a due time got no run, except for `PREVIOUS_RUN_ACTIVE`: each reason once,
until the schedule launches a run again or gets another webhook. `INTERNAL` is
reported when the platform stops trying, after an hour or at the next due time.

- The end of a run, or of a due time, and its message are stored together. Up to five attempts
  follow, after pauses of 1, 5, 30 and 120 minutes; answers such as `404` end them at
  once. A message can arrive twice, with the same `deliveryId`.
- The URL and the headers are write-only and encrypted with
  `SECRETS_ENCRYPTION_KEY`. They are in no response, log or error, and who cannot
  change a schedule only sees `hasWebhook`.
- The message has names, counts, up to ten failed tests and a link. What tests
  printed stays in the dashboard. Texts were redacted before, and cannot mention
  anybody or change the layout.
- The address is checked when connecting, like that of a Git remote: loopback,
  link-local and cloud metadata addresses are refused, private networks are not.
  Redirects are not followed, `HTTP_PROXY` is ignored because it would hide the
  address, and an attempt takes at most ten seconds.

## Chat Threads

A Chat Thread is a private conversation of one user with the agent in a Project.
Each prompt is a turn: `POST .../chat-threads/{id}/turns` stores and queues it, and a
worker runs it in a runner of its own, within the [guardrails](#guardrails).

- Only the user who created a thread can list, read, continue, rename, cancel or
  delete it, and only while they have access to the Project. For everybody else,
  the Project Owner and administrators included, it does not exist: 404. The
  creator also sees the turns that others sent before threads were private. When
  the creator's account is deleted, nobody can reach the thread any more. An open
  event stream ends within seconds after its user lost access.
- Use **Attach files**, drop files into the prompt or paste a screenshot.
  Send up to five files totaling 2 MiB per message. PNG, JPEG and GIF images
  go to the model as visual input, PDFs as documents and UTF-8 text files
  (including CSV, JSON, Markdown and logs) as text. Text files have a
  combined limit of 128 KiB. Choose a model that supports your file types.
- Only the creator of the thread can open its attachments. The agent and the
  endpoint of the Auth Profile see them, so remove credentials and sensitive
  data. Deleting the thread deletes its stored attachments. For API clients, send `attachments` as an array of objects
  with `name` and base64-encoded `data`. History includes file metadata.
  Use `GET .../chat-threads/{id}/turns/{turnId}?includeAttachments=true`
  to retrieve the contents.
- Ask the agent to read a public URL with WebFetch. It runs under the
  [runner network rules](#runner-network) and does not use the test browser's
  login session. Pages that require sign-in or JavaScript may be unreadable.
- One turn of a thread is active at a time, enforced by the database. A second
  one gets 409 `CHAT_THREAD_BUSY`, whose details name the user who is busy.
- A turn uses the Agent Profile and an Auth Profile of the user who sends it,
  with the permissions they have when it starts, and continues the Claude Code
  session of the thread. The session's transcript is an artifact that the API
  never serves. When it is over 64 MiB or cannot be stored, the turn ends with the
  notice `conversation_not_saved`, which says after which turn the next one goes
  on. Only the user who sends a turn learns which Auth Profile it used.
- Sending a turn pins a commit for every Tracked Repository, and fails with 409
  `REPOSITORY_REFS_UNRESOLVED` when one has none; the details name them.
- The agent cites code as `<folder>/<path>:<line>` or
  `<folder>/<path>:<first>-<last>`. `repositories` of the turn maps each folder
  to its Tracked Repository and commit.
- After a turn its QA Asset changes are committed for the user, without the prompt.
  This also holds for a turn that was cancelled or failed, but not when the user
  may no longer prompt in the Project by then: `assets` is `failed`.
- What a turn leaves is shared in the Project: QA Assets, QA Findings, Test Runs and
  usage. Only the creator of the thread learns that it came from there.
  `biz.FindChatThreadRefs` decides that; use it for every new reference to a thread.
  `assets` reports clashes, skipped files and a commit over the limit; files
  that were not committed stay in the named Workspace for at least a day.
- A turn never runs twice. When its worker stops or dies it ends as failed with
  `INTERRUPTED`, within about a minute, and keeps its files and what it showed.

What a turn showed is stored in `items`, bounded to 256 KiB of text, 256 KiB of
tool inputs and outputs (8 KiB each) and 1000 items. The token of the Auth
Profile, the values that MCP servers get and the Environment Secrets of the
Target Environment are replaced by `[REDACTED]`, except for short ones, see
[Environment Secrets in results](#environment-secrets-in-results).

`GET .../chat-threads/{id}/events` streams a thread, across turns:

| Event | Data |
|---|---|
| `thread` | `{threadId}`: load the thread again |
| `turn` | `{turnId, number, status, user: {id, name}, waitingForRunnerSince}`: the status changed, or a queued turn began to wait for a runner; load the turn for the rest |
| `text` | `{turnId, seq, item, text}`: append to a passage, or start it when `item` is new |
| `tool_call` | `{turnId, seq, item, name, input, inputTruncated}`: a new item |
| `tool_result` | `{turnId, seq, item, status, output, outputTruncated}`: completes the call |
| `notice` | `{turnId, seq, item, notice, text}`: a new item |
| `preview` | `{turnId, testRunId, state}`: the agent's browser is `starting`, `live` or `ended`; watch the [live preview](#live-preview) of the run |
| `takeover` | `{turnId, testRunId, holder, automation, ended}`: who has [control](#interactive-takeover) of that browser, as in the event of the run |
| `deleted` | `{threadId}`: the final event |

`item` is an index in the `items` of the turn. A new stream starts with the
oldest event kept: load the turns first, then apply an event with a `seq` only
if it is higher than `itemsSeq` of its turn. The same rule holds after `reset`.
After loading a page, `GET .../test-runs?chatThreadId=<id>&mode=exploratory&status=running`
finds a browser that is open already.

To give the agent another Platform MCP tool, pass a `biz.TurnTools` to
`newChatFeature` in `cmd/server/chat.go`. It gets a `biz.TurnScope` with the
Project, thread, turn, user, Target Environment, Workspace and the slot of the
turn's runner. A tool whose work goes on between calls ends it in
`TurnScope.AfterTurn`.

## QA Findings

`/api/v1/projects/{projectId}/qa-findings` holds the defects of a Project.
`api/project/v1/qa_finding.proto` describes the operations.

- A finding stays useful when what it links to is gone. Saving it pins every
  code reference to a full commit SHA and copies up to 40 lines (4000 bytes)
  of the code. It also keeps what the Target Environment, the Test Run and the
  Test Artifacts were. `available` tells which links still work, except for a
  commit that is gone from the remote: the Repository Explorer then answers
  `GIT_REF_NOT_FOUND`.
- The branch of a code reference had the commit in its history. One that did not,
  for example after a force push, is left out, and so is one for which the search
  takes over three seconds: the commit alone still names the code.
- Links stay inside the Project, and need the permission to read what they lead
  to. Test Artifacts belong to the Test Run of the finding, whose Target
  Environment the finding takes over.
- An edit can keep a code reference or Test Artifact that is gone, by sending it
  as the API returned it.
- The agent records drafts with `create_qa_finding_draft`: status `draft`, origin
  `agent`, with the thread and turn. It needs `qa_findings:create`, names code by
  folder and lines, and can draft 20 findings per turn. The secrets of the turn
  are redacted from the texts and the copied code, short Environment Secrets too.

`GET .../{id}/export` returns a Markdown report for an issue tracker, with links
to `WEB_APP_URL`. Titles, steps and code are untrusted, so all of it shows as
plain text or code: nothing becomes a heading, link, image or HTML, and a
mention such as `@name` becomes code, so that pasting a report notifies nobody.

## Mail

Workers send verification, password reset and password change mail over
SMTP. Compose runs Mailpit, which captures every message at
http://localhost:8025 instead of delivering it. For a real provider set
SMTP_ADDR (host:port), SMTP_USERNAME and SMTP_PASSWORD; the connection
upgrades with STARTTLS when the server offers it, and credentials are
sent only over TLS or to localhost. MAIL_FROM sets the sender and
WEB_APP_URL the frontend that mailed links open
(`/verify-email?token=...`, `/reset-password?token=...`).
Templates live in internal/mail/templates as plain-text and HTML pairs.

Each mail gets five attempts, 10s apart and doubling. A rejected
recipient fails at once, and links that expired or were replaced are
never sent. Delivery is at least once: if a worker stops after the SMTP
server accepted a message but before recording it, the message is sent
again. Duplicates share a Message-ID derived from the outbox event ID.


## Observability

Every HTTP and gRPC response carries an `X-Request-ID` (a valid one sent
by the caller is kept). Log lines written with a request or job context
include `request_id`, `trace_id` and `span_id`, and incoming W3C
`traceparent` headers continue the caller's trace. No telemetry backend
is needed to start.

Set OTEL_EXPORTER_OTLP_ENDPOINT to an OTLP/HTTP collector to export
traces; it is empty, so disabled, by default. The standard `OTEL_*`
variables such as OTEL_TRACES_SAMPLER and OTEL_SERVICE_NAME also apply.

METRICS_ENABLED serves Prometheus metrics at `/metrics`: request rate,
latency and outcome by transport and operation (`server_requests_total`,
`server_request_duration_seconds`) and background jobs
(`jobs_total`, `job_duration_seconds`). A scrape needs
`Authorization: Bearer <METRICS_TOKEN>` or must come directly, not
through a proxy, from METRICS_ALLOWED_NETWORKS. Production defaults to
disabled and loopback only; keep METRICS_TOKEN in the environment.

`make observability` starts the optional Compose profile: Grafana with
the application dashboard at http://localhost:3001, Prometheus at
http://localhost:9090, Jaeger at http://localhost:16686 and an
OpenTelemetry Collector on ports 4317 and 4318. Then set
OTEL_EXPORTER_OTLP_ENDPOINT in .env to http://127.0.0.1:4318, or to
http://otel-collector:4318 when the application runs in Compose, and
restart it. Prometheus scrapes the server on port 8000; if a target
stays down, add the address it scrapes from to METRICS_ALLOWED_NETWORKS.


## Pattern

Operations follow Standard use cases. `biz.UserUsecase` and
`biz.RoleUsecase` run each state-changing operation with its audit
event and transaction, and the services read through the repository
ports directly. `cmd/server/services.go` builds them.


## PostgreSQL

Run `make db-status` to list pending and applied Goose migrations.
Run `make db-migrate` after pulling new migrations, or `docker compose up -d`,
which does it for you. The server itself never changes the schema. Back up your data before `make db-rollback`, which
undoes the last migration and can drop tables. Run migrations from one
process at a time. Use `docker compose stop` and `docker compose start`
to retain local data. For an external database set DB_ADDR (host:port),
DB_NAME, DB_USER, DB_PASSWORD and DB_SSLMODE (use verify-full with a
trusted certificate). Check these settings if /health returns 503.


## Background processing

`go run ./cmd/server` serves the API and runs background workers in one
process. Run `go run ./cmd/server api` and `go run ./cmd/server worker` to
scale them separately. Mail requests are committed to the `outbox_events`
table with the business change, then a worker hands their IDs to Redis
and delivers them, so a Redis outage only delays mail. Keep
OUTBOX_ENCRYPTION_KEY stable: pending mail encrypted with an old key is
unreadable. Tune WORKER_CONCURRENCY and OUTBOX_DISPATCH_INTERVAL in
configs/config.yaml. Finished events are deleted after seven days.

Repeating work is a `biz.PeriodicJob` in the list that `cmd/server/main.go`
passes to `newWorker`. However many workers run, each interval of the wall
clock gets one run, whose context ends with the interval. A failed run is
logged, counted in `jobs_total` and left to the next interval.

## Live events and leases

`biz.LiveEvents` carries what happens to a subject, such as a Chat Thread or a
Test Run, from the process doing the work to viewers on any API process.
Redis keeps the latest 10,000 events or 4 MiB of a subject, until 2 hours after
the latest event or 10 minutes after the final one. `server.ServeLiveEvents`
streams them as server-sent events from a live `RawRoute`:

```
retry: 2000

id: 1766583436123456-1
event: step
data: {"n":1}

: keep-alive

```

- `data` is always one line of JSON. The comment comes after 15 quiet seconds.
- `event: reset` with `data: {}` and no `id` means that events are missing:
  load the subject from the API again, then apply the events that follow. They
  start with the oldest one kept.
- The stream ends after the final event. A reconnect after that gets 204, which
  stops `EventSource`. When Redis is away an open stream ends and a new one gets
  503.
- `EventSource` gives up on any answer but 200, for example once its signed URL
  has expired. Open a new one then, with the last ID in the query parameter
  `lastEventId`.

`biz.Leases` gives one holder at a time a key, such as the active turn of a
Chat Thread, and lets any process ask that holder to stop. A lease lasts 15
seconds and is renewed every 3. A holder that cannot renew learns after 10
seconds that it lost the lease, and has the other 5 to stop its work.
