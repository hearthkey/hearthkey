# Hearthkey

<p>
  <img alt="Hearthkey" src="frontend/public/brand/hearthkey-banner.svg" height="112">
</p>

Self-hosted secrets management. This repository holds the server and the web UI; the CLI lives in [hearthkey/hearthkey-cli](https://github.com/hearthkey/hearthkey-cli).

- [`backend/`](backend/README.md): the Go API server, which embeds the UI in its binary.
- [`frontend/`](frontend/README.md): the React web UI.

## Building

The root `Dockerfile` builds the UI and the server from one checkout:

```sh
docker build -t hearthkey .
```

For a local binary, `make ui build` in `backend/` builds `frontend/` and embeds it. Day-to-day development runs the two side by side: `make run` in `backend/` and `pnpm dev` in `frontend/`; each README has the details.

## CI and releases

GitHub Actions workflows live in `.github/workflows/`:

- `ci.yml` runs on pull requests, pushes to `main` and manual dispatch. A first job works out which directories changed; the backend and frontend checks then run their steps only for a changed directory, and on `main` the image job pushes a development image, tagged `dev` and `sha-<commit>`, only after both pass. Every job always reports, so all of them can be required checks.
- `release.yml` runs on a `v*` tag: one version for the server and the UI, released as goreleaser binaries and a multi-arch image.
- `cla.yml` asks each contributor to sign the [CLA](CLA.md) on their first pull request and records signatures on the `cla-signatures` branch.

## Contributing and security

See [CONTRIBUTING.md](CONTRIBUTING.md) for setting up, the checks and how commits are written. Report vulnerabilities privately, as [SECURITY.md](SECURITY.md) describes.

## Licence

Copyright (c) 2026 the Hearthkey authors. AGPL-3.0, apart from third-party components under their own licences. See [LICENSE](LICENSE). Contributions are accepted under the [Contributor License Agreement](CLA.md).

If the AGPL does not suit your organization, Hearthkey is also available under other licence terms. Write to [esteinkerchner@gmail.com](mailto:esteinkerchner@gmail.com).
