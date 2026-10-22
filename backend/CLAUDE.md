# hearthkey/hearthkey: backend/

Go API server for Hearthkey, a self-hosted secrets manager. chi, pgx, goose.

## Commands

- `make env` writes `.env`, `make db` starts Postgres in Docker, `make run` runs the server, `make db-reset` starts the database over.
- `make test` (database-backed tests skip unless `HEARTHKEY_TEST_DATABASE_URL` is set), `make test-db` (all of them, against `hearthkey_test`, whose schema they drop and recreate), `make lint`, `make fmt`, `make build`.
- `make ui` builds `../frontend` into `internal/web/dist`, which is gitignored except `.gitkeep`; never commit built UI files. Tests pass with or without a bundled UI.
- Development only: `make dev-license` runs a stand-in licence service and `make run-licensed` a `devlicense` build of the server licensed by it, so organizations can be exercised end to end. Never ship a `devlicense` build and never commit a private key.

## Change together

- An API route: the README's route table, which a test walks the chi tree against (a project route's common prefix written `…`, a secret's address `{path}/{key}`). Enterprise routes go in the README's enterprise table, which `ee/server`'s route test holds to what it mounts.
- An error code: defined once with `apierr.New` in the package that raises it, and a row in the README's code table, which a test compares with the registry. The frontend mirrors that table.
- A setting: `internal/config` and `.env.example`.
- A key check: a `Check` constant, an `apierr` code, a row in each of the README's two key-check tables and a line in `.env.example`.
- An instrument: `internal/metrics`, the README's metrics table and the Grafana dashboard.
- A telemetry field: the README's telemetry section.
- The licence check-in request, the lease or the licence service's error answers: the README's Licence section, which is the contract with that service.
- A rule held in both Go and SQL stays in step: `model.ValidateSlug` with `projects_slug_format` and `environments_slug_format`, `model.CheckKey` with `secrets_key_format`, `model.NormalizePath` with `folders_path_format`, `model.NormalizeLocale` with `users_locale_format`, and the path and glob rules in `internal/model` with the predicates in `store/predicate.go` (one table, `internal/model/globtest`, runs through both).

## Human review

A person reads every change to `internal/crypto` (byte-exact with its known-answer tests), `internal/kms`, `internal/auth` (credentials, sessions, the account lifecycle, second factors, single-use links), `internal/authz` (the permission engine) and `ee/license` (the licence client) before it merges.

## Rules

- All SQL lives in `internal/store`. Access is compiled into the query as predicates (`predicate.go`, `store.Scope`), never filtered in Go afterwards, and every value is bound: nothing a rule carries is written into a statement. A `Scope` with no rules allows nothing; `store.Unscoped` is the deliberate exception for the two reads past the caller's rules. Every secret query joins `folders` and carries the environment.
- `internal/authz` is the only place a role or a rule is read; handlers and services ask it a question. It imports no HTTP, pgx or store (a test walks its imports). An action is allowed when an allow rule matches and no forbid rule does, so order never matters. Unknown subjects and actions are kept and match nothing; unknown condition keys and operators are refused (`permissions_invalid`), because ignoring one would widen the rule. Hiding a role removes a choice, never access.
- `internal/secrets` is the only place values are sealed or opened; handlers never touch the key ring. A sealed value is bound to its row (`hk:v2:<secret id>:<version>`, built by `kms.Ring` itself), so renaming or moving touches no ciphertext, and it is sealed inside the store transaction that writes it (`store.SealFunc`).
- Expiry is a filter in the query that reads the row, compared against a moment the service passed in, never a job.
- API types: every request a handler decodes and every response it writes lives in `internal/api`, one file per area named after the `internal/server` handler file that serves it; `internal/server` declares none. Bodies are `XRequest`, `PatchXRequest` and `XResponse`; the small shapes that name another object (`api.UserRef`, `GroupRef`, `Subject`) carry no suffix; builders are `api.NewX` and take what a service returned, nothing from the request. The JSON is the contract: renaming, reordering or changing the nullability of a field is an API change.
- Domain types live in `internal/model`, one per concept, with no JSON names (`model.Principal` keeps its tags because a response embeds it; credential fields keep `json:"-"`). Service and store inputs are `XInput`, `XPatch` (a nil field is left alone) and `XFilter`.
- Errors: every failure is an `apierr.Error` with a fixed English message carrying no user data and scalar params; `internal/apierr` has no HTTP imports. Handlers answer through the `httpx.Fail` envelope, and API 404 and 405 are JSON.
- Lists page with `httpx.ParsePage` and embed `httpx.PageInfo`. The store builds each listing once as a `store.listing` and runs it through `listPage`, so `totalCount` and `offset` cannot disagree with the rows. `?search=` is a case-insensitive substring in SQL (`searchAny`, `containsCI`), never in Go. A cursor is opaque and grants nothing.
- Config is env-only, prefixed `HEARTHKEY_`. Migrations are `internal/db/migrations/NNNNN_name.sql` with goose Up and Down markers.
- Routes: API routes go under `/api` in `internal/server`; everything else is `internal/web`. Protected routes sit in the `requireAuth` group, and `requireUser` marks the ones that belong to a person. Handlers take the caller from `auth.CallerFrom(ctx)` and never read the Authorization header, decode with `httpx.Decode` and write timestamps as `httpx.Time`.
- Every route under `/projects/{project}` goes through `internal/server/permissions.go` (`authorize`, `require`, `locate`, and `locateProject` for folders). Anyone with no membership is answered 404 `project_not_found` whatever they asked, so a slug cannot be probed, and the instance-admin project routes (`:join`, `:restore`, `:purge`) answer the same to everyone else. Every scope carries the slug of the environment the path resolved to.
- Authentication: every failed credential check goes through `Service.checkCredential` (limits and backoff, never a lockout). Single-use links (`hki_`, `hkr_`, `hke_`) are stored as SHA-256 in `user_action_tokens` and half-finished sign-ins in `auth_challenges`, never in `access_tokens`, so neither can resolve to a session. Every reason a link fails answers the one code for its kind, with no params, and nothing says whether an account exists. Revoking a person's sessions deletes their challenges in the same transaction. Deleting a person anonymises the row in place (`store.AnonymiseUser`); nothing cascades, so that function removes by hand everything that identifies them.
- Mail goes only through `mail.Mailer`, with links only from `mail.Links`, never from a request; nothing else calls `Sender.Send` or `net/smtp` (a test checks). Every flow that mails works with no SMTP host.
- Audit events go through the `audit.Sink`; services never format audit lines. Logs name things by id, path and key, never a value.
- Metrics live in `internal/metrics`, served only on `HEARTHKEY_METRICS_ADDR`. Labels never carry a project, environment, key, path or actor id.
- Telemetry goes through `telemetry.Reporter`; with `HEARTHKEY_TELEMETRY=off` the server makes no outbound request.

## Enterprise

- `ee/` is proprietary (`ee/LICENSE`); outside contributions need the contributor licence agreement (`CONTRIBUTING.md`). No package outside `ee/` imports it, tests included, except `cmd/hearthkey-server`, which wires the enterprise implementations into interfaces the open code defines, each with a community implementation that answers no (`ee/imports_test.go`).
- A licensed feature is gated by its own named check (`OrganizationsEnabled()`), never by a tier name. A licence that is not in force refuses growth, never reading, enforcement or a way out. `license.Community` contacts nothing, and with no key nothing is contacted. The licence state is computed from the stored lease and the clock (`stateAt`), never by a job.
- An instance membership is the row with both scope columns NULL: query it with `instanceScope`, never `project_id IS NULL` alone. Confinement of the principals an organization owns is open code and holds whatever the licence says: every write that attaches a principal goes through `confine` (`internal/store/confinement.go`), checked by `confinementViolations` and `TestConfinementHoldsAfterRandomWrites`. Queries about what reaches a project use `reachesProject`, `heldTarget` and `carriesIntoProjects`, and custom-role joins use `joinCustomRole`. Organization error codes are registered in open packages.

## Infisical compatibility

- Use Infisical's vocabulary and compatible shapes (camelCase JSON, UUID ids, UUID identity client ids, a universal-auth-shaped identity login), not its paths. Infisical-shaped endpoints belong in `internal/compat/infisical`, over service interfaces only, on the `HEARTHKEY_COMPAT_ADDR` listener, which is toggled at runtime.
- Never read Infisical's `ee/` directory when using upstream as a reference.
