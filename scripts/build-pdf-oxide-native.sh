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

symbol_table_tool() {
	if [[ "$(uname -s)" == Darwin ]]; then
		local llvm_nm
		llvm_nm="$(find "$(rustc --print sysroot)" -name llvm-nm -print -quit)"
		if [[ -z "$llvm_nm" || ! -x "$llvm_nm" ]]; then
			echo "Rust llvm-tools-preview is required to inspect macOS native archives" >&2
			return 1
		fi
		printf '%s\n' "$llvm_nm"
		return
	fi
	command -v nm
}

SYMBOL_TABLE_TOOL="$(symbol_table_tool)"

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
HEADER="$SOURCE_DIR/include/pdf_oxide_c/pdf_oxide.h"

if [[ -f "$NATIVE_LOCK" ]]; then
	cp "$NATIVE_LOCK" "$SOURCE_DIR/Cargo.lock"
	LOCKED=(--locked)
else
	# Resolve once in GitHub Actions, publish the lock as an artifact, and commit it.
	# Every later build consumes the committed lock with --locked.
	cargo generate-lockfile --manifest-path "$SOURCE_DIR/Cargo.toml"
	LOCKED=()
fi

NATIVE_LOCK_SHA256="$(sha256sum "$SOURCE_DIR/Cargo.lock" | awk '{ print $1 }')"
CACHED_ARCHIVE="$OUTPUT_DIR/lib/libpdf_oxide.a"
CACHED_HEADER="$OUTPUT_DIR/include/pdf_oxide_c/pdf_oxide.h"
CACHED_LOCK="$OUTPUT_DIR/native-pdf-oxide.Cargo.lock"
CACHED_INFO="$OUTPUT_DIR/build-info.txt"

cached_native_is_valid() {
	[[ -s "$CACHED_ARCHIVE" && -s "$CACHED_HEADER" && -s "$CACHED_LOCK" && -s "$CACHED_INFO" ]] || return 1
	python3 - "$NATIVE_LOCK" "$CACHED_LOCK" <<'PY' || return 1
import sys
from pathlib import Path

if Path(sys.argv[1]).read_bytes() != Path(sys.argv[2]).read_bytes():
    raise SystemExit(1)
PY
	python3 - "$HEADER" "$CACHED_HEADER" <<'PY' || return 1
import sys
from pathlib import Path

if Path(sys.argv[1]).read_bytes() != Path(sys.argv[2]).read_bytes():
    raise SystemExit(1)
PY
	python3 - "$CACHED_INFO" "$VERSION" "$TARGET" "$FEATURES" "$ACTUAL_SHA256" "$NATIVE_LOCK_SHA256" "$CACHED_ARCHIVE" "$CACHED_HEADER" <<'PY' || return 1
import hashlib
import sys
from pathlib import Path

info_path, version, target, features, tarball_sha256, lock_sha256, archive_path, header_path = sys.argv[1:]
fields = {}
for line in Path(info_path).read_text(encoding="utf-8").splitlines():
    if not line or line.startswith("#"):
        continue
    key, separator, value = line.partition("=")
    if not separator or key in fields:
        raise SystemExit("cached native build metadata is malformed")
    fields[key] = value

def sha256(path):
    return hashlib.sha256(Path(path).read_bytes()).hexdigest()

expected = {
    "version": version,
    "target": target,
    "features": features,
    "tarball_sha256": tarball_sha256,
    "native_lock_sha256": lock_sha256,
    "native_archive_sha256": sha256(archive_path),
    "header_sha256": sha256(header_path),
}
if any(fields.get(key) != value for key, value in expected.items()):
    raise SystemExit("cached native build metadata does not match current inputs")
PY
	"$SYMBOL_TABLE_TOOL" -g --defined-only "$CACHED_ARCHIVE" | grep 'pdf_document_extract_text_lines' >/dev/null || return 1
	return 0
}

if [[ -f "$NATIVE_LOCK" ]] && cached_native_is_valid; then
	echo "reused checksum-verified cached pdf_oxide $VERSION staticlib for $TARGET from $OUTPUT_DIR"
	if [[ -n "${GITHUB_OUTPUT:-}" ]]; then
		printf 'result=reused\n' >> "$GITHUB_OUTPUT"
	fi
	exit 0
fi

if [[ -e "$CACHED_ARCHIVE" || -e "$CACHED_HEADER" || -e "$CACHED_LOCK" || -e "$CACHED_INFO" ]]; then
	echo "cached pdf_oxide native output failed validation; rebuilding it" >&2
	rm -rf -- "${OUTPUT_DIR:?}/lib" "${OUTPUT_DIR:?}/include"
	rm -f -- "${CACHED_LOCK:?}" "${CACHED_INFO:?}"
fi

if [[ "$TARGET" == "x86_64-unknown-linux-musl" ]] && command -v musl-gcc >/dev/null 2>&1; then
	export CC_x86_64_unknown_linux_musl=musl-gcc
	export CARGO_TARGET_X86_64_UNKNOWN_LINUX_MUSL_LINKER=musl-gcc
	# Keep the native crate self-contained after removing the Rust app's
	# repository-wide .cargo/config.toml.
	export RUSTFLAGS="${RUSTFLAGS:+$RUSTFLAGS }-C target-feature=+crt-static"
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
if [[ ! -s "$ARCHIVE" ]]; then
	echo "cargo rustc did not produce $ARCHIVE" >&2
	exit 1
fi
if [[ ! -s "$HEADER" ]]; then
	echo "pdf_oxide.h is missing from the verified crate source" >&2
	exit 1
fi
if ! "$SYMBOL_TABLE_TOOL" -g --defined-only "$ARCHIVE" | grep 'pdf_document_extract_text_lines' >/dev/null; then
	echo "libpdf_oxide.a is missing pdf_document_extract_text_lines" >&2
	exit 1
fi

mkdir -p "$OUTPUT_DIR/lib" "$OUTPUT_DIR/include/pdf_oxide_c"
cp "$ARCHIVE" "$OUTPUT_DIR/lib/libpdf_oxide.a"
cp "$HEADER" "$OUTPUT_DIR/include/pdf_oxide_c/pdf_oxide.h"
cp "$SOURCE_DIR/Cargo.lock" "$OUTPUT_DIR/native-pdf-oxide.Cargo.lock"
printf 'version=%s\ntarget=%s\nfeatures=%s\ntarball_sha256=%s\nnative_lock_sha256=%s\nnative_archive_sha256=%s\nheader_sha256=%s\n' \
	"$VERSION" \
	"$TARGET" \
	"$FEATURES" \
	"$ACTUAL_SHA256" \
	"$NATIVE_LOCK_SHA256" \
	"$(sha256sum "$CACHED_ARCHIVE" | awk '{ print $1 }')" \
	"$(sha256sum "$CACHED_HEADER" | awk '{ print $1 }')" \
	> "$OUTPUT_DIR/build-info.txt"
echo "built and verified pdf_oxide $VERSION staticlib for $TARGET in $OUTPUT_DIR"
if [[ -n "${GITHUB_OUTPUT:-}" ]]; then
	printf 'result=built\n' >> "$GITHUB_OUTPUT"
fi
