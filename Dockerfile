# syntax=docker/dockerfile:1
# Builds the web UI and the server from one checkout; build from the repository root.
# Both build stages run on the build platform, so multi-arch images need no emulation.
# `--target ui --output type=local,dest=backend/internal/web/dist` exports just the UI,
# which is how the release workflow bundles it for goreleaser.
FROM --platform=$BUILDPLATFORM node:24-alpine AS ui-build
ARG VERSION=dev
WORKDIR /src/frontend
RUN corepack enable
COPY frontend/package.json frontend/pnpm-lock.yaml ./
RUN --mount=type=cache,target=/root/.local/share/pnpm/store pnpm fetch --frozen-lockfile
COPY frontend/ ./
RUN --mount=type=cache,target=/root/.local/share/pnpm/store \
    pnpm install --frozen-lockfile --offline && HEARTHKEY_UI_VERSION="$VERSION" pnpm build

FROM scratch AS ui
COPY --from=ui-build /src/frontend/dist/ /

FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS build
ARG TARGETOS
ARG TARGETARCH
ARG VERSION=dev
ARG COMMIT=none
ARG DATE=unknown
WORKDIR /src/backend
COPY backend/go.mod backend/go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY backend/ ./
COPY --from=ui / internal/web/dist/
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath \
      -ldflags "-s -w -X github.com/hearthkey/hearthkey/backend/internal/version.Version=${VERSION} -X github.com/hearthkey/hearthkey/backend/internal/version.Commit=${COMMIT} -X github.com/hearthkey/hearthkey/backend/internal/version.Date=${DATE}" \
      -o /out/hearthkey-server ./cmd/hearthkey-server

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/hearthkey-server /hearthkey-server
EXPOSE 8080
ENTRYPOINT ["/hearthkey-server"]
