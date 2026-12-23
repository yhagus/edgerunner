# syntax=docker/dockerfile:1

# Production image: static binaries on a distroless base, without Air or the
# Go toolchain. Build with `make image`.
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
