#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
SECONDS_PER_TARGET="${FUZZ_SMOKE_SECONDS:-15}"
BUILD_TAGS="${GO_FUZZ_TAGS:-pdf_oxide_native,netgo,osusergo}"
WORK="$(mktemp -d)"
OUTPUT_DIR="${FUZZ_OUTPUT_DIR:-}"
PRESERVE="${FUZZ_PRESERVE_OUTPUTS:-false}"
finish() {
	result=$?
	for target in internal/pdf internal/rss internal/fuzzing; do
		if [[ -d "$ROOT/$target/testdata/fuzz" ]]; then
			mkdir -p "$WORK/$(basename "$target")"
			cp -a "$ROOT/$target/testdata/fuzz/." "$WORK/$(basename "$target")/"
		fi
	done
	if [[ -n "$OUTPUT_DIR" && ( "$PRESERVE" == true || $result -ne 0 ) ]]; then
		mkdir -p "$OUTPUT_DIR"
		cp -a "$WORK/." "$OUTPUT_DIR/"
	elif [[ $result -ne 0 ]]; then
		mkdir -p "$ROOT/fuzz/artifacts"
		cp -a "$WORK/." "$ROOT/fuzz/artifacts/"
	fi
	rm -rf -- "$WORK"
	return "$result"
}
trap finish EXIT

command -v go >/dev/null 2>&1 || { echo 'Go is required' >&2; exit 1; }
[[ "$SECONDS_PER_TARGET" =~ ^[0-9]+$ ]] || { echo 'FUZZ_SMOKE_SECONDS must be an integer' >&2; exit 1; }
[[ "$SECONDS_PER_TARGET" -gt 0 ]] || { echo 'FUZZ_SMOKE_SECONDS must be positive' >&2; exit 1; }
cd "$ROOT"
export GOCACHE="$WORK/go-cache"

for target in 'internal/pdf:FuzzPDFBytes' 'internal/fuzzing:FuzzUntrustedInputs' 'internal/rss:FuzzRSSDateParsing'; do
	package="${target%%:*}"
	fuzz_target="${target##*:}"
	echo "Fuzzing ${fuzz_target} for ${SECONDS_PER_TARGET}s"
	go test -tags "$BUILD_TAGS" -run='^$' -fuzz="^${fuzz_target}$" \
		-fuzztime="${SECONDS_PER_TARGET}s" -parallel=2 "./$package"
done
