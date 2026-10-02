SHELL := /bin/bash
.DEFAULT_GOAL := help

MODULE  := github.com/hearthkey/hearthkey-backend
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT  ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo none)
DATE    ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS := -s -w -X $(MODULE)/internal/version.Version=$(VERSION) -X $(MODULE)/internal/version.Commit=$(COMMIT) -X $(MODULE)/internal/version.Date=$(DATE)

# Web UI, released separately from src.rnda.dev/hearthkey/hearthkey-frontend and embedded at build time.
# Set GITEA_TOKEN to a token that can read that repo while it is private.
FRONTEND_REPO    := hearthkey/hearthkey-frontend
FRONTEND_VERSION ?= $(shell cat FRONTEND_VERSION)
FRONTEND_URL     := https://src.rnda.dev/$(FRONTEND_REPO)/releases/download/v$(FRONTEND_VERSION)/hearthkey-frontend-$(FRONTEND_VERSION).tar.gz
# The frontend's CI publishes every main build as the generic package hearthkey-frontend, version "dev".
FRONTEND_DEV_URL := https://src.rnda.dev/api/packages/hearthkey/generic/hearthkey-frontend/dev/hearthkey-frontend.tar.gz
UI_DIR           := internal/web/dist
IMAGE            ?= src.rnda.dev/hearthkey/hearthkey-backend

.PHONY: help
help: ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-14s\033[0m %s\n", $$1, $$2}'

.PHONY: env
env: ## Create .env (mode 0600) from .env.example with a fresh root key and database password
	@if [ -f .env ]; then echo ".env already exists; not overwriting"; exit 1; fi
	@umask 077 && key=$$(openssl rand -base64 32) && pw=$$(openssl rand -hex 16) && \
		sed -e "s|^HEARTHKEY_ROOT_ENCRYPTION_KEY=.*|HEARTHKEY_ROOT_ENCRYPTION_KEY=$$key|" \
		    -e "s|^DB_PASSWORD=.*|DB_PASSWORD=$$pw|" .env.example > .env
	@echo "wrote .env"

.PHONY: db
db: ## Start PostgreSQL in Docker
	docker compose up -d --wait postgres

.PHONY: db-down
db-down: ## Stop PostgreSQL (data volume is kept)
	docker compose down

.PHONY: db-reset
db-reset: ## Stop PostgreSQL and delete its data volume
	docker compose down -v

.PHONY: psql
psql: ## Open a psql shell in the database container
	docker compose exec postgres psql -U hearthkey -d hearthkey

.PHONY: run
run: ## Run the server with settings from .env (migrates first)
	@set -a && . ./.env && set +a && go run ./cmd/hearthkey-server

.PHONY: migrate
migrate: ## Apply pending migrations and exit
	@set -a && . ./.env && set +a && go run ./cmd/hearthkey-server -migrate

.PHONY: build
build: ## Build bin/hearthkey-server
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o bin/hearthkey-server ./cmd/hearthkey-server

.PHONY: image
image: ## Build the Docker image (bundles whatever is in internal/web/dist; run `make ui` first for a UI)
	docker build --build-arg VERSION=$(VERSION) --build-arg COMMIT=$(COMMIT) --build-arg DATE=$(DATE) -t $(IMAGE):$(VERSION) .

## ---- development licence (never in production) ---------------------------

DEV_LICENSE_ADDR     ?= 127.0.0.1:18090
DEV_LICENSE_KEY_FILE ?= .dev-license.key
# The key the server checks in with. Leave it empty (make run-licensed DEV_LICENSE_KEY=)
# to enter one on the licence page instead; the stand-in accepts any.
DEV_LICENSE_KEY      ?= hk-dev-licence

.PHONY: dev-license
dev-license: ## Run the stand-in licence service (development only; key pair in .dev-license.key)
	go run ./ee/cmd/hearthkey-dev-license -addr $(DEV_LICENSE_ADDR) -key $(DEV_LICENSE_KEY_FILE)

.PHONY: run-licensed
run-licensed: ## Run a devlicense build of the server licensed by `make dev-license` (development only)
	@pub=$$(go run ./ee/cmd/hearthkey-dev-license -key $(DEV_LICENSE_KEY_FILE) -public-key) && \
		set -a && . ./.env && set +a && \
		HEARTHKEY_DEV_LICENSE_PUBLIC_KEY=$$pub HEARTHKEY_LICENSE_SERVICE_URL=http://$(DEV_LICENSE_ADDR) \
		HEARTHKEY_LICENSE_KEY=$(DEV_LICENSE_KEY) go run -tags devlicense ./cmd/hearthkey-server

## ---- web ui ----------------------------------------------------------------

.PHONY: ui
ui: ui-clean ## Download the frontend release pinned in FRONTEND_VERSION into internal/web/dist
	@curl -fsSL $${GITEA_TOKEN:+-H "Authorization: token $$GITEA_TOKEN"} "$(FRONTEND_URL)" | tar -xz -C $(UI_DIR)
	@echo "bundled web ui $$(cat $(UI_DIR)/VERSION)"

.PHONY: ui-dev
ui-dev: ui-clean ## Download the frontend's newest main build (generic package "dev") into internal/web/dist
	@curl -fsSL $${GITEA_TOKEN:+-H "Authorization: token $$GITEA_TOKEN"} "$(FRONTEND_DEV_URL)" | tar -xz -C $(UI_DIR)
	@echo "bundled web ui $$(cat $(UI_DIR)/VERSION)"

.PHONY: ui-local
ui-local: ui-clean ## Build ../frontend from source and bundle it (side-by-side checkout)
	cd ../frontend && pnpm install --frozen-lockfile && pnpm build
	cp -r ../frontend/dist/. $(UI_DIR)/
	@echo "bundled web ui $$(cat $(UI_DIR)/VERSION)"

.PHONY: ui-clean
ui-clean: ## Remove the bundled UI (the server then serves a placeholder page)
	@mkdir -p $(UI_DIR) && find $(UI_DIR) -mindepth 1 -not -name .gitkeep -delete

## ---- quality ---------------------------------------------------------------

.PHONY: test
test: ## Run tests (database-backed tests skip unless HEARTHKEY_TEST_DATABASE_URL is set)
	go test ./...

.PHONY: test-db
test-db: ## Run all tests including the database-backed ones against hearthkey_test in Docker
	@docker compose exec -T postgres psql -U hearthkey -d hearthkey -tc "SELECT 1 FROM pg_database WHERE datname = 'hearthkey_test'" | grep -q 1 || \
		docker compose exec -T postgres psql -U hearthkey -d hearthkey -c "CREATE DATABASE hearthkey_test"
	@set -a && . ./.env && set +a && HEARTHKEY_TEST_DATABASE_URL="postgres://hearthkey:$$DB_PASSWORD@localhost:5432/hearthkey_test?sslmode=disable" go test ./...

.PHONY: lint
lint: ## go vet, plus golangci-lint if installed
	go vet ./...
	@if command -v golangci-lint >/dev/null; then golangci-lint run ./...; else echo "golangci-lint not installed; skipped"; fi

.PHONY: fmt
fmt: ## gofmt
	gofmt -w .

.PHONY: tidy
tidy: ## go mod tidy
	go mod tidy

.PHONY: snapshot
snapshot: ## Local goreleaser build without publishing
	goreleaser release --snapshot --clean

.PHONY: clean
clean: ui-clean ## Remove build outputs
	rm -rf bin dist
