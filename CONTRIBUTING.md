# Contributing

Thank you for wanting to help. Issues and pull requests are welcome. For anything larger than a small fix, open an issue first so the approach can be agreed before you spend time on it. Report a security problem privately, as [SECURITY.md](SECURITY.md) describes, never in an issue or a pull request.

## The repository

This repository holds two projects, each with its own README and conventions:

- [`backend/`](backend/README.md): the Go API server (chi, pgx, goose). Its `CLAUDE.md` lists the rules the code follows.
- [`frontend/`](frontend/README.md): the React web UI (Vite, TanStack Router and Query, Tailwind, Base UI, Paraglide), built with pnpm. Its `CLAUDE.md` lists the rules the code follows.

The server embeds the UI, and one `v*` tag releases both.

## Setting up

You need Go 1.26, Node 24 (22 and up works), pnpm through corepack (`corepack enable`; `packageManager` pins the version), Docker for the development database, and golangci-lint v2.13, which CI runs and `make lint` silently skips when it is not installed.

```sh
cd backend
make env      # .env with a fresh root key and database password
make db       # PostgreSQL in Docker, on 127.0.0.1 only
make run      # migrates, then listens on :8080

cd ../frontend
pnpm install
pnpm dev      # the UI, proxying the API to the server above; the component gallery is at /stories/
```

## Checks

CI runs the checks for each directory a pull request changes. Run the same ones first:

| Directory | Commands |
| --- | --- |
| `backend/` | `make lint` and `make test-db` (vet, golangci-lint, and every test against PostgreSQL in Docker) |
| `frontend/` | `pnpm lint`, `pnpm format:check`, `pnpm test` and `pnpm build` (which typechecks) |

`make test` in `backend/` runs the tests that need no database, for a quicker loop.

## Commits and pull requests

- History is linear: rebase onto `main`, and never merge `main` into your branch.
- Each commit builds and passes the tests on its own. Keep commits small, one change each.
- A commit subject is one short imperative line in sentence case with no full stop: "Add …", "Refuse …", "Keep …".
- A maintainer reads every change to `backend/internal/crypto`, `internal/kms`, `internal/auth` and `internal/authz`. Name the files you touched there in the pull request description.

## Change together

Some changes need a matching change elsewhere in the same pull request:

- **A new server error code:** a row in the error table in `backend/README.md` and an entry in `frontend/src/lib/errorCodes.ts`. Tests check both.
- **A new or changed API shape:** its type in `backend/internal/api`, and in `frontend/src/lib/api/types/` along with the test harness's fake API.
- **Text in the web UI:** every word comes from `frontend/messages/en.json` through Paraglide. Never write a literal in a component; the linter refuses one.
- **Layout in the web UI:** logical utilities only (`ms-`, `pe-`, `start-`, `border-e`), so right-to-left languages work. Every new route gets a test under the `en-XA` pseudolocale.
- **A new or changed component:** its story under `frontend/src/stories/`, checked in right-to-left and in `en-XA`.

## Dependencies

Explain why a new dependency is needed in the pull request. Go dependencies must be pure Go, since the server cross-compiles without cgo. Patched or vendored-and-modified dependencies are not accepted.

## Licence and the CLA

Hearthkey is AGPL-3.0 (see [LICENSE](LICENSE)). Before your first pull request can be merged, sign the [Contributor License Agreement](CLA.md): a bot comments on the pull request with the sentence to reply with. You sign once, and it covers your later contributions.

You keep the copyright in your work. The CLA lets the maintainer distribute it under other terms besides the AGPL, including commercial licences. Every release published under the AGPL stays available under the AGPL.
