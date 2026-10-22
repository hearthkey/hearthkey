SHELL := /bin/bash
.DEFAULT_GOAL := help

MODULE  := github.com/hearthkey/hearthkey/backend
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT  ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo none)
DATE    ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS := -s -w -X $(MODULE)/internal/version.Version=$(VERSION) -X $(MODULE)/internal/version.Commit=$(COMMIT) -X $(MODULE)/internal/version.Date=$(DATE)

# Web UI, built from ../frontend and embedded at build time.
UI_DIR := internal/web/dist
IMAGE  ?= ghcr.io/hearthkey/hearthkey-server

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
image: ## Build the Docker image, UI included, from the repository root's Dockerfile
	docker build --build-arg VERSION=$(VERSION) --build-arg COMMIT=$(COMMIT) --build-arg DATE=$(DATE) -t $(IMAGE):$(VERSION) ..

## ---- web ui ----------------------------------------------------------------

.PHONY: ui
ui: ui-clean ## Build ../frontend and bundle it into internal/web/dist
	cd ../frontend && pnpm install --frozen-lockfile && HEARTHKEY_UI_VERSION=$(VERSION) pnpm build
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
