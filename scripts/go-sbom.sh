#!/usr/bin/env bash
set -Eeuo pipefail

version=${1:?usage: go-sbom.sh vX.Y.Z}
if [[ ! "$version" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
    echo "Expected a release tag such as v1.2.3" >&2
    exit 2
fi

tmp=$(mktemp ./wp-panel.go.cdx.json.XXXXXXXX)
trap 'rm -f -- "$tmp"' EXIT

# Inspect the actual release binary without executing it.
go run github.com/CycloneDX/cyclonedx-gomod/cmd/cyclonedx-gomod@v1.12.0 bin \
    -std -json -version "$version" -output "$tmp" ./wp-panel
python3 -c '
import json, subprocess, sys

bom = json.load(sys.stdin)
build = json.loads(subprocess.check_output(["go", "version", "-m", "-json", "./wp-panel"]))
main = bom["metadata"]["component"]
settings = {item["Key"]: item["Value"] for item in build["Settings"]}
if "main.Version=" + sys.argv[1] not in settings.get("-ldflags", "").split():
    sys.exit("Release tag differs from binary version")
if (bom["bomFormat"] != "CycloneDX" or main["name"] != build["Path"]
        or main["version"] != sys.argv[1] or build["Path"] != "github.com/naibabiji/wp-panel"):
    sys.exit("Unexpected SBOM identity")
expected = {"std": build["GoVersion"]}
for dep in build["Deps"]:
    if dep.get("Replace"):
        sys.exit("Review replaced modules before publishing a Go SBOM")
    expected[dep["Path"]] = dep["Version"]
actual = {c["name"]: c["version"] for c in bom["components"]}
if actual != expected or len(actual) != len(bom["components"]):
    sys.exit("Go SBOM differs from binary build information")
print("Verified", len(actual), "Go components for", sys.argv[1])
' "$version" < "$tmp"
mv -- "$tmp" wp-panel.go.cdx.json
