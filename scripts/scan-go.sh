#!/usr/bin/env bash
set -Eeuo pipefail

# Run from the root of the module being checked.
# Keep the scanner version explicit. Upgrade it deliberately after reviewing its
# release notes and the resulting report; do not resolve a floating @latest.
govulncheck_version="${GOVULNCHECK_VERSION:-v1.8.0}"

if [[ ! "$govulncheck_version" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
    printf 'FAIL: GOVULNCHECK_VERSION must be an exact semver tag, got %s\n' "$govulncheck_version" >&2
    exit 2
fi

printf 'Go vulnerability scan (%s):\n' "$govulncheck_version"
go run "golang.org/x/vuln/cmd/govulncheck@${govulncheck_version}" ./...
