#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

./scripts/check-go-freshness.sh

mapfile -t go_files < <(rg --files -g '*.go' -g '!web/node_modules/**' | sort)
unformatted="$(gofmt -l "${go_files[@]}")"
if [[ -n "$unformatted" ]]; then
	printf 'Go files need gofmt:\n%s\n' "$unformatted" >&2
	exit 1
fi

go vet ./...
go test ./...
