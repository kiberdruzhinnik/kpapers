#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
NATIVE_DIR="${PDF_OXIDE_NATIVE_DIR:-$ROOT/.tmp/pdf-oxide-native}"
BINARY="${PDF_OXIDE_SPIKE_BINARY:-$ROOT/.tmp/kpapers-pdf-oxide-spike}"
MODULE="github.com/yfedoseev/pdf_oxide/go"

if [[ ! -s "$NATIVE_DIR/lib/libpdf_oxide.a" || ! -s "$NATIVE_DIR/include/pdf_oxide_c/pdf_oxide.h" ]]; then
	echo "verified pdf_oxide native library or header is missing from $NATIVE_DIR" >&2
	exit 1
fi

go mod download "$MODULE"
MODULE_DIR="$(go list -m -f '{{.Dir}}' "$MODULE")"
if [[ -f "$MODULE_DIR/cgo_flags.go" ]]; then
	echo "unexpected generated cgo_flags.go overrides environment linker flags" >&2
	exit 1
fi

mkdir -p "$(dirname -- "$BINARY")"
CGO_ENABLED=1 \
CC="${CC:-gcc}" \
CGO_CFLAGS="-I$NATIVE_DIR/include" \
CGO_LDFLAGS="-Wl,--start-group $NATIVE_DIR/lib/libpdf_oxide.a -lm -lpthread -ldl -lrt -lutil -Wl,--end-group" \
CGO_LDFLAGS_ALLOW='-Wl,.*' \
	go build \
		-tags pdf_oxide_spike,netgo,osusergo \
		-ldflags='-linkmode external -extldflags "-static"' \
		-o "$BINARY" \
		./cmd/pdf-oxide-spike

if readelf -d "$BINARY" 2>&1 | grep -q 'NEEDED'; then
	echo "cgo spike binary has a dynamic dependency" >&2
	exit 1
fi
if readelf -l "$BINARY" 2>&1 | grep -q 'INTERP'; then
	echo "cgo spike binary has a dynamic interpreter" >&2
	exit 1
fi

echo "built static cgo PDF spike at $BINARY"
