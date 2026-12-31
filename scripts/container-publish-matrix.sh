#!/usr/bin/env bash
set -euo pipefail

case "${1:-}" in
  push)
    printf '%s\n' '{"include":[{"image":"kpapers-api","cache_scope":"api","context":".","file":"Dockerfile.api"},{"image":"kpapers-web","cache_scope":"web","context":"./web","file":"./web/Dockerfile"}]}'
    ;;
  workflow_dispatch)
    printf '%s\n' '{"include":[{"image":"kpapers-extractor","cache_scope":"extractor","context":".","file":"Dockerfile.extractor"}]}'
    ;;
  *)
    echo "unsupported container publish event: ${1:-<empty>}" >&2
    exit 64
    ;;
esac
