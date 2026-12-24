# syntax=docker/dockerfile:1

# Runner image: Claude Code, Playwright with Chromium, the live preview
# programs and the runner daemon. Build it from the root of the repository
# with `make runner-image`. Layers go from rarely to often changed.

# The version of Playwright here and in runner/node/package.json must match.
FROM mcr.microsoft.com/playwright:v1.66.1-noble AS base

FROM base AS claude
ARG TARGETARCH
# The checksums are those of the version's manifest.json, next to the binaries.
ARG CLAUDE_VERSION=2.1.357
ARG CLAUDE_SHA256_AMD64=13a0a73b1ffac5dd027d6ae91715fe2d23f5c64d6a48ddf70b7012f9ece5dc62
ARG CLAUDE_SHA256_ARM64=24c6673a7169401174a57bda888e38ed27fa0d8823b6214db9c90d907b285754
RUN set -eu; \
    case "$TARGETARCH" in \
      amd64) platform=linux-x64 checksum=$CLAUDE_SHA256_AMD64 ;; \
      arm64) platform=linux-arm64 checksum=$CLAUDE_SHA256_ARM64 ;; \
      *) echo "no Claude Code for $TARGETARCH" >&2; exit 1 ;; \
    esac; \
    curl -fsSL --retry 3 -o /claude "https://downloads.claude.ai/claude-code-releases/$CLAUDE_VERSION/$platform/claude"; \
    echo "$checksum  /claude" | sha256sum -c -

FROM --platform=$BUILDPLATFORM golang:1.26.12-alpine AS daemon
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY internal ./internal
COPY runner/runnerd ./runner/runnerd
ARG TARGETOS TARGETARCH
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /runnerd ./runner/runnerd

FROM base AS tools
# nftables closes the network, the rest is for the live preview.
RUN apt-get update && \
    apt-get install -y --no-install-recommends nftables x11vnc xvfb && \
    rm -rf /var/lib/apt/lists/*
# Linux hides the environment and memory of a program that its user cannot
# read from other programs of that user. Claude Code and the relay it starts
# hold the token of the Auth Profile, and servers of the MCP Catalog run next
# to them. Hence the mode of both.
COPY --from=claude --chmod=0111 /claude /usr/local/bin/claude
COPY runner/node/package.json runner/node/package-lock.json /opt/runner/
RUN cd /opt/runner && npm ci --omit=dev --no-audit --no-fund && npm cache clean --force
# Test Specs are in /qa, so Node finds the packages in a parent folder. The
# commands of the MCP Catalog are the files in /opt/runner/mcp. The other
# folders are where the runner mounts something.
RUN set -eu; \
    ln -s /opt/runner/node_modules /node_modules; \
    mkdir -p /opt/runner/bin /opt/runner/mcp /repos /qa /artifacts /run/runner /run/runnerd; \
    ln -s ../node_modules/@modelcontextprotocol/server-sequential-thinking/dist/index.js /opt/runner/mcp/sequential-thinking; \
    chmod 0755 /opt/runner/mcp/sequential-thinking

FROM tools
COPY runner/playwright /opt/runner/playwright
# What a person may not do in a live browser. The program that shows it is
# Chrome for Testing on amd64 and Chromium on arm64.
COPY runner/playwright/policy.json /etc/chromium/policies/managed/runner.json
COPY runner/playwright/policy.json /etc/opt/chrome_for_testing/policies/managed/runner.json
COPY --from=daemon --chmod=0111 /runnerd /opt/runner/bin/runnerd
WORKDIR /qa
ENTRYPOINT ["/opt/runner/bin/runnerd"]
