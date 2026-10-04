# syntax=docker/dockerfile:1
# Cross-compiles on the build platform so multi-arch images need no emulation.
# The web UI is embedded from internal/web/dist; populate it with `make ui` before building.
FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS build
ARG TARGETOS
ARG TARGETARCH
ARG VERSION=dev
ARG COMMIT=none
ARG DATE=unknown
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath \
      -ldflags "-s -w -X github.com/hearthkey/hearthkey/backend/internal/version.Version=${VERSION} -X github.com/hearthkey/hearthkey/backend/internal/version.Commit=${COMMIT} -X github.com/hearthkey/hearthkey/backend/internal/version.Date=${DATE}" \
      -o /out/hearthkey-server ./cmd/hearthkey-server

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/hearthkey-server /hearthkey-server
EXPOSE 8080
ENTRYPOINT ["/hearthkey-server"]
