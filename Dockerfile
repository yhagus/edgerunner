# syntax=docker/dockerfile:1

# Development container: the Go toolchain and Air, with the project mounted
# at /app. compose.yaml builds this stage; never use it for production.
# The standard Go image includes make for the database commands.
FROM golang:1.26.12 AS dev
RUN go install github.com/air-verse/air@v1.67.6
# Keep local builds independent of the mounted checkout's Git metadata.
ENV GOFLAGS=-buildvcs=false
WORKDIR /app
# Bind mounts do not always deliver file events, so poll for changes.
CMD ["air", "--build.poll", "true", "--build.poll_interval", "500"]

# Development container of the dashboard, with web/ mounted at /app/web.
# compose.yaml builds this stage; never use it for production.
FROM node:24-alpine AS web-dev
COPY --from=oven/bun:1.4.5-alpine /usr/local/bin/bun /usr/local/bin/bun
WORKDIR /app/web
EXPOSE 3000
CMD ["sh", "-c", "bun install --frozen-lockfile && exec bun run dev --host 0.0.0.0 --port 3000 --strictPort --no-tui"]

# Production image: static binaries on a distroless base, without Air or the
# Go toolchain. Build with `make image`, which takes the last stage.
FROM golang:1.26.12-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
# Every command under cmd/ ships: server, migrate and seed. Runtime files
# are read relative to the working directory.
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/ ./cmd/... && \
    cp -R configs /out/ && \
    if [ -d migrations ]; then cp -R migrations /out/; fi && \
    mkdir /data

FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app
COPY --from=build /out/ /app/
# A volume mounted at /data starts with this owner, so the server can write.
COPY --from=build --chown=nonroot:nonroot /data /data
ENV APP_ENV=production \
    WORKSPACE_ROOT=/data/workspaces \
    GIT_MIRROR_ROOT=/data/mirrors \
    QA_ASSET_ROOT=/data/qa-assets \
    ARTIFACT_ROOT=/data/artifacts
EXPOSE 8000 9000
USER nonroot:nonroot
# Pass api or worker to run one role; override the entrypoint with
# /app/migrate or /app/seed for database tasks.
ENTRYPOINT ["/app/server"]
