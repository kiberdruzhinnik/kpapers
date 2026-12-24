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

root = pathlib.Path("src")
skip_files = set()


def mask_code(text: str) -> str:
    """Blank comments, strings, and char literals while preserving layout."""
    out = list(text)
    i = 0
    n = len(text)
    while i < n:
        c = text[i]
        if text.startswith("//", i):
            j = text.find("\n", i)
            if j == -1:
                j = n
            for k in range(i, j):
                out[k] = " "
            i = j
            continue
        if text.startswith("/*", i):
            depth = 1
            out[i] = " "
            out[i + 1] = " "
            i += 2
            while i < n and depth:
                if text.startswith("/*", i):
                    depth += 1
                    out[i] = " "
                    out[i + 1] = " "
                    i += 2
                elif text.startswith("*/", i):
                    depth -= 1
                    out[i] = " "
                    out[i + 1] = " "
                    i += 2
                else:
                    if text[i] != "\n":
                        out[i] = " "
                    i += 1
            continue
        raw = re.match(r'(?:b|c)?r(#*)"', text[i:])
        if raw:
            hashes = raw.group(1)
            start = i
            i += raw.end()
            end = text.find('"' + hashes, i)
            i = n if end == -1 else end + len(hashes) + 1
            for k in range(start, min(i, n)):
                if text[k] != "\n":
                    out[k] = " "
            continue
        if c == '"' or (c in "bc" and i + 1 < n and text[i + 1] == '"'):
            start = i
            if c in "bc":
                i += 1
            i += 1
            while i < n:
                if text[i] == "\\":
                    i += 2
                    continue
                if text[i] == '"':
                    i += 1
                    break
                i += 1
            for k in range(start, min(i, n)):
                if text[k] != "\n":
                    out[k] = " "
            continue
        if c == "'":
            char = re.match(
                r"'(?:\\(?:x[0-9a-fA-F]{2}|u\{[0-9a-fA-F]+\}|.)|[^\\'])'",
                text[i:],
            )
            if char:
                end = i + char.end()
                for k in range(i, end):
                    if text[k] != "\n":
                        out[k] = " "
                i = end
                continue
        i += 1
    return "".join(out)


test_mod = re.compile(
    r"#\s*\[\s*cfg\s*\(\s*test\s*\)\s*\]\s*"
    r"(?:pub(?:\s*\([^)]*\))?\s+)?mod\s+([A-Za-z_][A-Za-z0-9_]*)\s*([;{])"
)
subprocess_api = re.compile(r"\bCommand\s*::\s*new\b|\bprocess\s*::\s*Command\b")

files = sorted(root.rglob("*.rs"))
masked_by_file = {}
spans_by_file = {}

for path in files:
    text = path.read_text(encoding="utf-8")
    masked = mask_code(text)
    masked_by_file[path] = masked
    spans = []
    for match in test_mod.finditer(masked):
        name = match.group(1)
        if match.group(2) == ";":
            if path.stem in {"lib", "main"}:
                base = path.parent
            else:
                base = path.parent / path.stem
            for candidate in (base / f"{name}.rs", base / name / "mod.rs"):
                if candidate.exists():
                    skip_files.add(candidate)
            continue
        depth = 0
        end = len(masked)
        for pos in range(match.end() - 1, len(masked)):
            if masked[pos] == "{":
                depth += 1
            elif masked[pos] == "}":
                depth -= 1
                if depth == 0:
                    end = pos + 1
                    break
        spans.append((match.start(), end))
    spans_by_file[path] = spans

for path in files:
    if path in skip_files:
        continue
    text = path.read_text(encoding="utf-8")
    masked = masked_by_file[path]
    spans = spans_by_file[path]
    for match in subprocess_api.finditer(masked):
        if any(start <= match.start() < end for start, end in spans):
            continue
        line = text.count("\n", 0, match.start()) + 1
        print(
            f"{path}:{line}: subprocess spawn outside a #[cfg(test)] module",
            file=sys.stderr,
        )
        sys.exit(1)
PY
    then
        fail "src/ contains a subprocess spawn outside test modules"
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
