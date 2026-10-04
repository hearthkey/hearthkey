# Hearthkey

Self-hosted secrets management. This repository holds the server and the web UI; the CLI lives in [hearthkey/hearthkey-cli](https://src.rnda.dev/hearthkey/hearthkey-cli).

- [`backend/`](backend/README.md): the Go API server, which embeds the UI in its binary.
- [`frontend/`](frontend/README.md): the React web UI.

## Building

The root `Dockerfile` builds the UI and the server from one checkout:

```sh
docker build -t hearthkey .
```

For a local binary, `make ui build` in `backend/` builds `frontend/` and embeds it. Day-to-day development runs the two side by side: `make run` in `backend/` and `pnpm dev` in `frontend/`; each README has the details.

## CI and releases

Gitea Actions workflows live in `.gitea/workflows/`:

- `backend.yml` and `frontend.yml` check pull requests and pushes to `main`, each only when its directory changes.
- `image.yml` pushes a development image, tagged `dev` and `sha-<commit>`, on every push to `main` that touches either directory.
- `release.yml` runs on a `v*` tag: one version for the server and the UI, released as goreleaser binaries and a multi-arch image.

## Licence

Code under any `ee/` directory is under the licence in that directory's `LICENSE`; everything else is under the AGPL-3.0. See [LICENSE](LICENSE).
