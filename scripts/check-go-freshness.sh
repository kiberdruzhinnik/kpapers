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

freshness_dir="$(mktemp -d)"
trap 'rm -rf "$freshness_dir"' EXIT
freshness_mod="$freshness_dir/freshness.mod"
cp go.mod "$freshness_mod"
cp go.sum "${freshness_mod%.mod}.sum"

# Ask Go's package-aware updater which versions are actually compatible with
# this application's imported packages, including test dependencies. A plain
# `go list -m -u all` also reports upgrades for unused or moved internal
# packages that `go get -u -t ./...` correctly cannot select.
if ! go get -u -t -modfile="$freshness_mod" ./...; then
	printf 'Could not resolve compatible Go module updates.\n' >&2
	exit 1
fi
if ! cmp -s go.mod "$freshness_mod" || ! cmp -s go.sum "${freshness_mod%.mod}.sum"; then
	printf 'Compatible Go module updates are available; review the package-aware update diff:\n' >&2
	diff -u go.mod "$freshness_mod" >&2 || true
	diff -u go.sum "${freshness_mod%.mod}.sum" >&2 || true
	printf 'Update compatible modules with go get -u -t ./... and review go.mod/go.sum. Keep pdf_oxide paired with the matching prebuilt GitHub Release archive pin and SHA-256 values in scripts/native-pdf-oxide.lock.\n' >&2
	exit 1
fi
