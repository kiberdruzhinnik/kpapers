#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
METADATA="$ROOT/scripts/native-pdf-oxide.lock"
NATIVE_LOCK="$ROOT/scripts/native-pdf-oxide.Cargo.lock"
TARGET="${PDF_OXIDE_TARGET:-x86_64-unknown-linux-musl}"
FEATURES="$(awk -F= '$1 == "features" { print $2; exit }' "$METADATA")"
VERSION="$(awk -F= '$1 == "version" { print $2; exit }' "$METADATA")"
EXPECTED_SHA256="$(awk -F= '$1 == "tarball_sha256" { print $2; exit }' "$METADATA")"
OUTPUT_DIR="${PDF_OXIDE_OUTPUT_DIR:-$ROOT/.tmp/pdf-oxide-native}"
WORK_DIR="$(mktemp -d)"
trap 'rm -rf "$WORK_DIR"' EXIT

if [[ -z "$VERSION" || -z "$FEATURES" || -z "$EXPECTED_SHA256" ]]; then
	echo "native pdf_oxide metadata is incomplete" >&2
	exit 1
fi

python3 - "$METADATA" <<'PY'
import sys
from pathlib import Path

metadata_path = Path(sys.argv[1])
metadata = {}
for line in metadata_path.read_text(encoding="utf-8").splitlines():
    line = line.strip()
    if line and not line.startswith("#"):
        key, value = line.split("=", 1)
        metadata[key.strip()] = value.strip()

if metadata.get("registry") != "crates.io":
    raise SystemExit("native pdf_oxide source must come from crates.io")
if metadata.get("registry_checksum") != metadata.get("tarball_sha256"):
    raise SystemExit("native pdf_oxide archive hash differs from the crates.io registry checksum")
if not metadata.get("baseline_cargo_lock_version") or not metadata.get("baseline_cargo_lock_checksum"):
    raise SystemExit("Rust baseline pdf_oxide Cargo.lock provenance is missing")
if len(metadata["baseline_cargo_lock_checksum"]) != 64:
    raise SystemExit("Rust baseline pdf_oxide Cargo.lock checksum is not a SHA-256 value")
if len(metadata["registry_checksum"]) != 64 or len(metadata["tarball_sha256"]) != 64:
    raise SystemExit("target pdf_oxide archive checksum is not a SHA-256 value")
if not metadata.get("version") or not metadata.get("features"):
    raise SystemExit("native pdf_oxide version or feature set is missing")
PY

TARBALL="$WORK_DIR/pdf_oxide-$VERSION.crate"
SOURCE_DIR="$WORK_DIR/pdf_oxide-$VERSION"
mkdir -p "$SOURCE_DIR" "$OUTPUT_DIR"
curl --fail --location --silent --show-error \
	"https://static.crates.io/crates/pdf_oxide/pdf_oxide-$VERSION.crate" \
	--output "$TARBALL"
ACTUAL_SHA256="$(sha256sum "$TARBALL" | awk '{ print $1 }')"
if [[ "$ACTUAL_SHA256" != "$EXPECTED_SHA256" ]]; then
	echo "pdf_oxide $VERSION archive SHA-256 mismatch: $ACTUAL_SHA256" >&2
	exit 1
fi
tar -xzf "$TARBALL" --strip-components=1 -C "$SOURCE_DIR"

if [[ -f "$NATIVE_LOCK" ]]; then
	cp "$NATIVE_LOCK" "$SOURCE_DIR/Cargo.lock"
	LOCKED=(--locked)
else
	# Resolve once in GitHub Actions, publish the lock as an artifact, and commit it.
	# Every later build consumes the committed lock with --locked.
	cargo generate-lockfile --manifest-path "$SOURCE_DIR/Cargo.toml"
	LOCKED=()
fi

if [[ "$TARGET" == "x86_64-unknown-linux-musl" ]] && command -v musl-gcc >/dev/null 2>&1; then
	export CC_x86_64_unknown_linux_musl=musl-gcc
	export CARGO_TARGET_X86_64_UNKNOWN_LINUX_MUSL_LINKER=musl-gcc
fi

CARGO_TARGET_DIR="$WORK_DIR/target" cargo rustc \
	--manifest-path "$SOURCE_DIR/Cargo.toml" \
	--release \
	--lib \
	--crate-type staticlib \
	--features "$FEATURES" \
	--target "$TARGET" \
	"${LOCKED[@]}"

ARCHIVE="$WORK_DIR/target/$TARGET/release/libpdf_oxide.a"
HEADER="$SOURCE_DIR/include/pdf_oxide_c/pdf_oxide.h"
if [[ ! -s "$ARCHIVE" ]]; then
	echo "cargo rustc did not produce $ARCHIVE" >&2
	exit 1
fi
if [[ ! -s "$HEADER" ]]; then
	echo "pdf_oxide.h is missing from the verified crate source" >&2
	exit 1
fi
if ! nm -g --defined-only "$ARCHIVE" | grep 'pdf_document_extract_text_lines' >/dev/null; then
	echo "libpdf_oxide.a is missing pdf_document_extract_text_lines" >&2
	exit 1
fi

mkdir -p "$OUTPUT_DIR/lib" "$OUTPUT_DIR/include/pdf_oxide_c"
cp "$ARCHIVE" "$OUTPUT_DIR/lib/libpdf_oxide.a"
cp "$HEADER" "$OUTPUT_DIR/include/pdf_oxide_c/pdf_oxide.h"
cp "$SOURCE_DIR/Cargo.lock" "$OUTPUT_DIR/native-pdf-oxide.Cargo.lock"
printf 'version=%s\ntarget=%s\nfeatures=%s\ntarball_sha256=%s\nnative_lock_sha256=%s\n' \
	"$VERSION" \
	"$TARGET" \
	"$FEATURES" \
	"$ACTUAL_SHA256" \
	"$(sha256sum "$SOURCE_DIR/Cargo.lock" | awk '{ print $1 }')" \
	> "$OUTPUT_DIR/build-info.txt"
echo "built verified pdf_oxide $VERSION staticlib for $TARGET in $OUTPUT_DIR"
