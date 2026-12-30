#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

EXPECTED_GO_VERSION="1.27.5"
manifest_version="$(awk '$1 == "go" { print $2; exit }' go.mod)"
if [[ "$manifest_version" != "$EXPECTED_GO_VERSION" ]]; then
	printf 'go.mod declares Go %s; expected %s\n' "$manifest_version" "$EXPECTED_GO_VERSION" >&2
	exit 1
fi

toolchain_version="$(go env GOVERSION)"
if [[ "$toolchain_version" != "go$EXPECTED_GO_VERSION" ]]; then
	printf 'running %s; expected go%s\n' "$toolchain_version" "$EXPECTED_GO_VERSION" >&2
	exit 1
fi

if ! go mod tidy -diff; then
	printf 'go.mod/go.sum are not tidy; run go mod tidy and review the changes\n' >&2
	exit 1
fi

updates="$(go list -m -u -mod=readonly -f '{{if and .Update (ne .Path "github.com/yfedoseev/pdf_oxide/go")}}{{.Path}} {{.Version}} -> {{.Update.Version}}{{end}}' all | sed '/^[[:space:]]*$/d')"
if [[ -n "$updates" ]]; then
	printf 'Compatible Go module updates are available:\n%s\n' "$updates" >&2
	printf 'Update compatible modules with go get -u ./... and review go.mod/go.sum. Keep pdf_oxide paired with its native crate release.\n' >&2
	exit 1
fi
