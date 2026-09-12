# hearthkey/hearthkey-backend

Go API server for Hearthkey, a self-hosted secrets manager.

## Commands

- `make run` (needs `.env` from `make env` and Postgres from `make db`), `make test`, `make lint`, `make build`.
- Web UI: `make ui` (pinned release from `FRONTEND_VERSION`) or `make ui-local` (build `../frontend`) fills `internal/web/dist`, which is gitignored except `.gitkeep`. Never commit built UI files. Tests must pass with or without a bundled UI.

## Conventions

- Config is env-only, prefixed `HEARTHKEY_`; add settings to `internal/config` and `.env.example` together.
- API errors always use the `httpx.Error` envelope; API 404/405 are JSON.
- New migrations: `internal/db/migrations/NNNNN_name.sql` with goose Up/Down markers. Database-backed tests in `internal/db` run only when `HEARTHKEY_TEST_DATABASE_URL` is set (`make test-db`) and reset that database's schema.
- Domain types mirror the schema in `internal/model`; key-name, value and allow-pattern validation live there and must stay in step with the CHECK constraints in the migration.
- `internal/crypto` must stay byte-exact with its known-answer tests; changes there and in `internal/kms` need human review.
- All SQL lives in `internal/store`. Allow-pattern and prefix filters are SQL predicates built with the helpers in `predicate.go`, never post-filtering in Go; `model.MatchPattern` is the specification and a store test checks the two agree.
- Authentication: `internal/auth` owns hashing, tokens and sessions; `internal/server/auth.go` has the bearer middleware. Protected routes go inside the `requireAuth` group and are user-only unless an identity is explicitly allowed (`requireUser` is the default posture). Handlers take the caller from `auth.CallerFrom(ctx)` and never read the Authorization header. Request bodies are decoded with `httpx.Decode`; response types use `httpx.Time` so timestamps are RFC 3339 with millisecond precision. Browser logins for the CLI live in `internal/auth/cli.go` over the `cli_logins` table; the sealed token there is the only place a session token is ever stored. Machine identities are managed in `internal/auth/identity.go`: the client secret is generated there, hashed with the same Argon2id parameters as passwords, and returned exactly once from create and rotate; deleting an identity revokes its tokens in the same transaction (`store.DeleteIdentity`). Identity login answers with universal-auth field names. Changes to `internal/auth` need human review.
- Secrets: `internal/secrets` is the only place values are sealed or opened; handlers never touch the ring. Reads take a `store.Scope` derived from the caller so the allow-pattern check is in SQL. Every write records an `audit.Event` through the `audit.Sink` the server was built with (`internal/audit`; the log sink writes `msg=audit action=secret.created actor_type= actor_id= actor= key=`). Services and handlers never format audit lines themselves; a stored audit log is a second `Sink`, not a handler change. The request log line (`requestLogger` in `internal/server/server.go`) also carries `actor_type` and `actor_id` once `requireAuth` has resolved the caller and `key` on `/secrets/*` routes, so reads are attributable; handlers report the key through `noteKey`, never a value. Keys in URLs are the raw chi wildcard, percent-decoded after the `/versions` suffix check.
- Mail goes through `mail.Sender` (`internal/mail`), chosen in `main` from `HEARTHKEY_SMTP_*` and handed to the server in `server.Options`; nothing sends mail yet. Never call `net/smtp` from a handler or service.
- Metrics: `internal/metrics` owns every instrument (OpenTelemetry SDK, Prometheus exporter) and is served only on `HEARTHKEY_METRICS_ADDR` from `main`, never under the API router. Labels are route templates, methods, statuses and states; never a key name, path or actor id. A new instrument goes in that package and in the README table and the Grafana dashboard.
- Telemetry goes through `telemetry.Reporter` (`internal/telemetry`); the default discards. The payload fields are documented in the README and any addition must be documented there too. With `HEARTHKEY_TELEMETRY=off` the server must make no outbound request.
- Non-API paths are served by `internal/web` (embedded SPA or placeholder). Register API routes under `/api` in `internal/server` so they take precedence.
- Infisical compatibility: use its vocabulary and keep shapes compatible (camelCase JSON, UUID ids, UUID identity client ids, universal-auth-shaped identity login response). Do not mirror its paths in the main API. Infisical-shaped endpoints belong in `internal/compat/infisical`, over service interfaces only, on the `HEARTHKEY_COMPAT_ADDR` listener, toggled at runtime (state in the database, no restart). Keep the package free of HTTP-handler dependencies so it can also be built as a standalone binary later.
- Never read Infisical's `ee/` directory when using upstream as a reference.
