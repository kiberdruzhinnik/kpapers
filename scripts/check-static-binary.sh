#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

fail() {
    printf 'check-static-binary: %s\n' "$*" >&2
    exit 1
}

check_source_guard() {
    if ! python3 - <<'PY'
import pathlib
import re
import sys

root = pathlib.Path(".")
import_spec = re.compile(r'(?:(?:[A-Za-z_]\w*|\.)\s*)?["`]([^"`]+)["`]')

for path in sorted(root.rglob("*.go")):
    if path.name.endswith("_test.go") or any(
        part in {".git", ".tmp", "node_modules", "target", "vendor"}
        for part in path.parts
    ):
        continue
    text = path.read_text(encoding="utf-8")
    text = re.sub(r"/\*.*?\*/", "", text, flags=re.S)
    text = re.sub(r"//[^\n]*", "", text)
    lines = text.splitlines()
    i = 0
    while i < len(lines):
        stripped = lines[i].strip()
        if stripped.startswith("import (") or stripped == "import(":
            i += 1
            while i < len(lines) and lines[i].strip() != ")":
                match = import_spec.search(lines[i])
                if match and match.group(1) == "os/exec":
                    print(f"{path}:{i + 1}: os/exec is forbidden in production Go source", file=sys.stderr)
                    sys.exit(1)
                i += 1
        elif stripped.startswith("import "):
            match = import_spec.search(stripped[len("import "):])
            if match and match.group(1) == "os/exec":
                print(f"{path}:{i + 1}: os/exec is forbidden in production Go source", file=sys.stderr)
                sys.exit(1)
        i += 1
PY
    then
        fail "production Go source imports os/exec"
    fi
}

check_elf() {
    local binary="$1"
    local dynamic
    dynamic="$(readelf -d "$binary" 2>/dev/null || true)"
    if printf '%s\n' "$dynamic" | grep -q 'NEEDED'; then
        printf 'check-static-binary: %s has dynamic dependencies:\n' "$binary" >&2
        printf '%s\n' "$dynamic" | grep 'NEEDED' >&2
        return 1
    fi
    if readelf -l "$binary" 2>/dev/null | grep -q 'Requesting program interpreter'; then
        fail "$binary requires a dynamic program interpreter"
    fi
}

check_pe() {
    local binary="$1"
    local tool=""
    if command -v objdump >/dev/null 2>&1; then
        tool="objdump"
    elif command -v llvm-objdump >/dev/null 2>&1; then
        tool="llvm-objdump"
    else
        fail "objdump is required to inspect $binary"
    fi

    local output
    output="$("$tool" -p "$binary")"
    local dlls
    dlls="$(printf '%s\n' "$output" \
        | sed -n 's/^[[:space:]]*DLL Name:[[:space:]]*//p' \
        | tr '[:upper:]' '[:lower:]')"
    while IFS= read -r dll; do
        [[ -n "$dll" ]] || continue
        case "$dll" in
            # Windows system CRT; the separate MinGW runtime DLLs below remain rejected.
            msvcrt.dll)
                ;;
            vcruntime* | msvcp* | msvcr* | ucrtbase.dll | api-ms-win-crt-* | \
                libgcc* | libstdc++* | libwinpthread*)
                fail "$binary depends on non-system runtime $dll"
                ;;
            kernel32.dll | kernelbase.dll | ntdll.dll | advapi32.dll | \
                bcrypt.dll | bcryptprimitives.dll | crypt32.dll | userenv.dll | \
                ws2_32.dll | wsock32.dll | iphlpapi.dll | secur32.dll | \
                user32.dll | gdi32.dll | shell32.dll | ole32.dll | \
                oleaut32.dll | rpcrt4.dll | psapi.dll | dbghelp.dll | \
                version.dll | winmm.dll | shlwapi.dll | netapi32.dll | \
                wintrust.dll | powrprof.dll | cfgmgr32.dll | api-ms-win-*)
                ;;
            *)
                fail "$binary depends on unexpected DLL $dll"
                ;;
        esac
    done <<<"$dlls"
}

check_binary() {
    local binary="$1"
    [[ -f "$binary" ]] || fail "binary not found: $binary"
    local elf_magic pe_magic
    elf_magic="$(head -c 4 "$binary" | od -An -tx1 | tr -d ' \n')"
    pe_magic="$(head -c 2 "$binary" | od -An -tx1 | tr -d ' \n')"
    if [[ "$elf_magic" == "7f454c46" ]]; then
        check_elf "$binary"
    elif [[ "$pe_magic" == "4d5a" ]]; then
        check_pe "$binary"
    else
        fail "unsupported binary format: $binary"
    fi
}

check_source_guard

if [[ "$#" -eq 0 ]]; then
    set -- \
        target/x86_64-unknown-linux-musl/release/kpapers-api \
        target/x86_64-unknown-linux-musl/release/kpapers-extract
fi

for binary in "$@"; do
    check_binary "$binary"
done

printf 'check-static-binary: ok (%s)\n' "$*"
