# hearthkey/hearthkey

The Hearthkey server (`backend/`, Go module `github.com/hearthkey/hearthkey/backend`) and web UI (`frontend/`, pnpm) in one repository. Each directory has its own CLAUDE.md, README and Makefile or package.json scripts; run their commands from inside that directory.

- The server embeds the UI. The root `Dockerfile` builds both (its `ui` stage exports just the UI); `make ui` in `backend/` does the same locally. There is no separate UI release or version: one `v*` tag releases both.
- CI is `.gitea/workflows/` at the root: `backend.yml` and `frontend.yml` are path-filtered checks, `image.yml` the dev image on `main`, `release.yml` the tagged release. Workflows that run `pnpm install` check out without persisting credentials, and the release builds the UI inside BuildKit so no token is in reach of install scripts; keep it that way.
- Licensing: `backend/ee/` and `frontend/src/ee/` are proprietary (their own `LICENSE`); everything else is AGPL-3.0 (root `LICENSE`). Open code never imports `ee/`.
