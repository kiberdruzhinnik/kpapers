#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

check_manifest() {
    local manifest="$1"
    if ! cargo update --locked --manifest-path "$manifest"; then
        printf 'Cargo freshness check failed for %s. If compatible updates are available, run cargo update --manifest-path %q and review the lockfile diff.\n' "$manifest" "$manifest" >&2
        return 1
    fi
}

if (( $# == 0 )); then
    set -- Cargo.toml fuzz/Cargo.toml
fi

for manifest in "$@"; do
    check_manifest "$manifest"
done
