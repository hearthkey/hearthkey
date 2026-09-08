#!/usr/bin/env bash
# Build the UI and package dist/ as the release tarball the backend embeds.
# Usage: scripts/package.sh <version>   (a leading "v" is stripped)
set -euo pipefail
version="${1:?usage: scripts/package.sh <version>}"
version="${version#v}"
cd "$(dirname "$0")/.."

pnpm build
printf '%s\n' "$version" > dist/VERSION
out="hearthkey-frontend-${version}.tar.gz"
tar -czf "$out" -C dist .
echo "$out"
