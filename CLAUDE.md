# hearthkey/hearthkey

The Hearthkey server (`backend/`, Go module `github.com/hearthkey/hearthkey/backend`) and web UI (`frontend/`, pnpm) in one repository. Each directory has its own CLAUDE.md, README and Makefile or package.json scripts; run their commands from inside that directory.

## Prerequisites

Go 1.26, Node 24 (what CI runs; `engines` allows 22 and up), pnpm through corepack (`packageManager` pins the version), Docker for the development database (`make db`), and golangci-lint v2.13, which CI runs and `make lint` silently skips when it is not installed.

## Before a pull request

- CI (`ci.yml` in the root workflows directory) runs the checks for each directory that changed. Run the same ones first: in `backend/`, `make lint` and `make test-db` (vet, golangci-lint, every test against Postgres); in `frontend/`, `pnpm lint`, `pnpm format:check`, `pnpm test` and `pnpm build` (which typechecks).
- History is linear: rebase onto `main`, no merge commits. A commit subject is one short imperative line in sentence case with no full stop ("Add …", "Refuse …", "Keep …"), and every commit builds and passes the tests on its own.
- A change to one of the packages `backend/CLAUDE.md` lists under human review names the files it touches there in the pull request description.

## Repository

- The server embeds the UI. The root `Dockerfile` builds both (its `ui` stage exports just the UI); `make ui` in `backend/` does the same locally. There is no separate UI release or version: one `v*` tag releases both.
- `ci.yml` runs changes → backend and frontend checks → dev image in one workflow, every job always reporting and skipping its steps when its directory is unchanged; `release.yml` is the tagged release. Workflows that run `pnpm install` check out without persisting credentials, and the release builds the UI inside BuildKit so no token is in reach of install scripts; keep it that way.
- Contributor-facing docs are the root `CONTRIBUTING.md` and `SECURITY.md` and the templates in `.github/` (`ISSUE_TEMPLATE/`, `pull_request_template.md`); when a check, prerequisite or human-review package changes, update them with it.
- Licensing: AGPL-3.0 throughout (root `LICENSE`). Organizations are switched on by `HEARTHKEY_ORGANIZATIONS`, not by a licence. Outside contributions need a signed `CLA.md` (`cla.yml`), which lets the maintainer relicense them. Code copied in from elsewhere must be under a permissive licence (MIT, BSD, Apache-2.0) with its notice kept, never GPL-family, or it could not be relicensed. Every page of the web UI links to the source (`SourceLink`), which section 13 of the AGPL asks a modified copy to offer its users; keep it.
