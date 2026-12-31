#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
LOCK_FILE="${PDF_OXIDE_LOCK_FILE:-$ROOT/scripts/native-pdf-oxide.lock}"
OUTPUT_DIR="${PDF_OXIDE_OUTPUT_DIR:-$ROOT/.tmp/pdf-oxide-native}"

fail() {
	echo "fetch-pdf-oxide-native: $*" >&2
	exit 1
}

lock_value() {
	local key="$1" file="$2"
	awk -F= -v key="$key" '
		$1 == key {
			count++
			value = substr($0, index($0, "=") + 1)
		}
		END {
			if (count != 1) exit 1
			print value
		}
	' "$file"
}

sha256_file() {
	if command -v sha256sum >/dev/null 2>&1; then
		sha256sum "$1" | awk '{ print $1 }'
	elif command -v shasum >/dev/null 2>&1; then
		shasum -a 256 "$1" | awk '{ print $1 }'
	else
		fail "sha256sum or shasum is required"
	fi
}

host_platform() {
	local os arch
	os="$(uname -s)"
	arch="$(uname -m)"
	case "$os/$arch" in
		Linux/x86_64|Linux/amd64) printf 'linux-amd64\n' ;;
		Darwin/arm64|Darwin/aarch64) printf 'darwin-arm64\n' ;;
		Darwin/x86_64|Darwin/amd64) printf 'darwin-amd64\n' ;;
		MINGW*/x86_64|MSYS*/x86_64|CYGWIN*/x86_64) printf 'windows-amd64\n' ;;
		*) fail "unsupported host platform: $os/$arch; set PDF_OXIDE_PLATFORM" ;;
	esac
}

if [[ ! -f "$LOCK_FILE" ]]; then
	fail "pin file not found: $LOCK_FILE"
fi
VERSION="$(lock_value version "$LOCK_FILE")" || fail "pin file must contain one version"
TAG="$(lock_value tag "$LOCK_FILE")" || fail "pin file must contain one tag"
[[ "$TAG" == "v$VERSION" ]] || fail "release tag $TAG does not match version $VERSION"

PLATFORM="${PDF_OXIDE_PLATFORM:-$(host_platform)}"
case "$PLATFORM" in
	linux-amd64|windows-amd64|darwin-arm64|darwin-amd64) ;;
	*) fail "unsupported PDF_OXIDE_PLATFORM: $PLATFORM" ;;
esac

ASSET="$(lock_value "${PLATFORM}_asset" "$LOCK_FILE")" || fail "pin file has no unique asset for $PLATFORM"
EXPECTED_SHA256="$(lock_value "${PLATFORM}_sha256" "$LOCK_FILE")" || fail "pin file has no unique SHA-256 for $PLATFORM"
[[ "$EXPECTED_SHA256" =~ ^[[:xdigit:]]{64}$ ]] || fail "invalid SHA-256 pin for $PLATFORM"
[[ "$ASSET" == "pdf_oxide-go-ffi-${PLATFORM}.tar.gz" ]] || fail "unexpected asset name for $PLATFORM: $ASSET"

OUTPUT_NAME="$(basename -- "$OUTPUT_DIR")"
OUTPUT_PARENT="$(dirname -- "$OUTPUT_DIR")"
[[ "$OUTPUT_NAME" != "." && "$OUTPUT_NAME" != ".." && "$OUTPUT_NAME" != "/" ]] || fail "unsafe output directory: $OUTPUT_DIR"
mkdir -p "$OUTPUT_PARENT"
OUTPUT_PARENT="$(cd -- "$OUTPUT_PARENT" && pwd -P)"
if [[ "$OUTPUT_PARENT" == "/" ]]; then
	OUTPUT_DIR="/$OUTPUT_NAME"
else
	OUTPUT_DIR="$OUTPUT_PARENT/$OUTPUT_NAME"
fi

WORK_DIR="$(mktemp -d)"
STAGING_DIR=""
BACKUP_DIR=""
cleanup() {
	rm -rf "$WORK_DIR"
	if [[ -n "$STAGING_DIR" && -d "$STAGING_DIR" ]]; then
		rm -rf "$STAGING_DIR"
	fi
	if [[ -n "$BACKUP_DIR" && -d "$BACKUP_DIR" && ! -e "$OUTPUT_DIR" ]]; then
		mv "$BACKUP_DIR" "$OUTPUT_DIR"
	fi
}
trap cleanup EXIT

ARCHIVE="$OUTPUT_DIR/archive.tar.gz"
LIBRARY="$OUTPUT_DIR/lib/libpdf_oxide.a"
HEADER="$OUTPUT_DIR/include/pdf_oxide_c/pdf_oxide.h"
BUILD_INFO="$OUTPUT_DIR/build-info.txt"

info_value() {
	local key="$1" file="$2"
	lock_value "$key" "$file"
}

has_required_symbol() {
	local archive="$1"
	if ! command -v nm >/dev/null 2>&1; then
		echo "fetch-pdf-oxide-native: nm unavailable; skipping archive symbol check" >&2
		return 0
	fi
	if ! nm -g "$archive" > "$WORK_DIR/archive-symbols.txt" 2>/dev/null; then
		return 1
	fi
	grep -Fq 'pdf_document_extract_text_lines' "$WORK_DIR/archive-symbols.txt"
}

cached_output_is_valid() {
	[[ -s "$ARCHIVE" && -s "$LIBRARY" && -s "$HEADER" && -s "$BUILD_INFO" ]] || return 1
	for license in LICENSE-MIT LICENSE-APACHE NOTICE; do
		[[ -s "$OUTPUT_DIR/$license" ]] || return 1
	done
	[[ "$(info_value version "$BUILD_INFO")" == "$VERSION" ]] || return 1
	[[ "$(info_value platform "$BUILD_INFO")" == "$PLATFORM" ]] || return 1
	[[ "$(info_value asset "$BUILD_INFO")" == "$ASSET" ]] || return 1
	[[ "$(info_value archive_sha256 "$BUILD_INFO")" == "$EXPECTED_SHA256" ]] || return 1
	[[ "$(sha256_file "$ARCHIVE")" == "$EXPECTED_SHA256" ]] || return 1
	[[ "$(info_value library_sha256 "$BUILD_INFO")" == "$(sha256_file "$LIBRARY")" ]] || return 1
	[[ "$(info_value header_sha256 "$BUILD_INFO")" == "$(sha256_file "$HEADER")" ]] || return 1
	has_required_symbol "$LIBRARY"
}

if cached_output_is_valid; then
	echo "reused checksum-verified pdf_oxide $VERSION archive and static library for $PLATFORM from $OUTPUT_DIR"
	exit 0
fi

ARCHIVE_URL="https://github.com/yfedoseev/pdf_oxide/releases/download/$TAG/$ASSET"
DOWNLOADED_ARCHIVE="$WORK_DIR/$ASSET"
curl --fail --location --silent --show-error --retry 5 --retry-all-errors --retry-delay 2 \
	"$ARCHIVE_URL" --output "$DOWNLOADED_ARCHIVE"
ACTUAL_SHA256="$(sha256_file "$DOWNLOADED_ARCHIVE")"
if [[ "$ACTUAL_SHA256" != "$EXPECTED_SHA256" ]]; then
	fail "SHA-256 mismatch for $ASSET: got $ACTUAL_SHA256, expected $EXPECTED_SHA256"
fi

while IFS= read -r member; do
	member="${member#./}"
	case "$member" in
		""|/*|..|../*|*/../*|*/..) fail "unsafe archive member path: $member" ;;
	esac
done < <(tar -tzf "$DOWNLOADED_ARCHIVE")

EXTRACT_DIR="$WORK_DIR/extracted"
mkdir -p "$EXTRACT_DIR"
tar -xzf "$DOWNLOADED_ARCHIVE" -C "$EXTRACT_DIR"
case "$PLATFORM" in
	linux-amd64) archive_platform="linux_amd64" ;;
	windows-amd64) archive_platform="windows_amd64" ;;
	darwin-arm64) archive_platform="darwin_arm64" ;;
	darwin-amd64) archive_platform="darwin_amd64" ;;
esac
SOURCE_LIBRARY="$EXTRACT_DIR/lib/$archive_platform/libpdf_oxide.a"
SOURCE_HEADER="$EXTRACT_DIR/include/pdf_oxide.h"
[[ -s "$SOURCE_LIBRARY" ]] || fail "release archive does not contain $SOURCE_LIBRARY"
[[ -s "$SOURCE_HEADER" ]] || fail "release archive does not contain $SOURCE_HEADER"

STAGING_DIR="$(mktemp -d "$OUTPUT_PARENT/.${OUTPUT_NAME}.stage.XXXXXX")"
mkdir -p "$STAGING_DIR/lib" "$STAGING_DIR/include/pdf_oxide_c"
cp "$DOWNLOADED_ARCHIVE" "$STAGING_DIR/archive.tar.gz"
cp "$SOURCE_LIBRARY" "$STAGING_DIR/lib/libpdf_oxide.a"
cp "$SOURCE_HEADER" "$STAGING_DIR/include/pdf_oxide_c/pdf_oxide.h"
for license in LICENSE-MIT LICENSE-APACHE NOTICE; do
	license_path="$(find "$EXTRACT_DIR" -type f -name "$license" -print -quit)"
	[[ -n "$license_path" ]] || fail "release archive does not contain $license"
	cp "$license_path" "$STAGING_DIR/$license"
done

has_required_symbol "$STAGING_DIR/lib/libpdf_oxide.a" || fail "libpdf_oxide.a is missing pdf_document_extract_text_lines"
printf 'version=%s\nplatform=%s\nasset=%s\narchive_sha256=%s\nlibrary_sha256=%s\nheader_sha256=%s\n' \
	"$VERSION" \
	"$PLATFORM" \
	"$ASSET" \
	"$ACTUAL_SHA256" \
	"$(sha256_file "$STAGING_DIR/lib/libpdf_oxide.a")" \
	"$(sha256_file "$STAGING_DIR/include/pdf_oxide_c/pdf_oxide.h")" \
	> "$STAGING_DIR/build-info.txt"

if [[ -e "$OUTPUT_DIR" ]]; then
	BACKUP_DIR="$OUTPUT_PARENT/.${OUTPUT_NAME}.backup.$$"
	[[ ! -e "$BACKUP_DIR" ]] || fail "temporary backup path already exists: $BACKUP_DIR"
	mv "$OUTPUT_DIR" "$BACKUP_DIR"
fi
if mv "$STAGING_DIR" "$OUTPUT_DIR"; then
	STAGING_DIR=""
	if [[ -n "$BACKUP_DIR" ]]; then
		rm -rf "$BACKUP_DIR"
		BACKUP_DIR=""
	fi
else
	fail "could not install verified output at $OUTPUT_DIR"
fi

echo "downloaded and verified pdf_oxide $VERSION static library for $PLATFORM in $OUTPUT_DIR"
