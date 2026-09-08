#!/usr/bin/env bash
# Create a Gitea release for a tag and attach files to it.
# Usage: scripts/release.sh <tag> <file>...
# Needs GITEA_TOKEN, GITEA_SERVER_URL and GITEA_REPOSITORY (owner/name), which the release workflow sets.
# Release notes are the commit subjects since the previous tag. Uses node for JSON, which the workflow has set up.
set -euo pipefail
tag="${1:?usage: scripts/release.sh <tag> <file>...}"
shift
(( $# )) || { echo "no files to attach" >&2; exit 1; }
: "${GITEA_TOKEN:?}" "${GITEA_SERVER_URL:?}" "${GITEA_REPOSITORY:?}"

api="${GITEA_SERVER_URL%/}/api/v1/repos/${GITEA_REPOSITORY}/releases"
auth=(-H "Authorization: token ${GITEA_TOKEN}")

prev="$(git describe --tags --abbrev=0 "${tag}^" 2>/dev/null || true)"
notes="$(git log --pretty='- %s' "${prev:+${prev}..}${tag}")"
body="$(TAG="$tag" NOTES="$notes" node -p \
  'JSON.stringify({tag_name: process.env.TAG, name: process.env.TAG, body: process.env.NOTES, draft: false, prerelease: false})')"

id="$(curl -fsS "${auth[@]}" -H 'Content-Type: application/json' -d "$body" "$api" \
  | node -p 'JSON.parse(require("fs").readFileSync(0, "utf8")).id')"

for f in "$@"; do
  name="$(basename "$f")"
  curl -fsS "${auth[@]}" -F "attachment=@${f}" "${api}/${id}/assets?name=${name}" >/dev/null
  echo "attached ${name}"
done
echo "${GITEA_SERVER_URL%/}/${GITEA_REPOSITORY}/releases/tag/${tag}"
