#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

export KPAPERS_BASELINE_HTTP_OUTPUT="$ROOT/testdata/baseline/http-response-corpus.json"
cargo test --locked --bin kpapers-api -- --ignored capture_http_response_corpus

python3 - <<'PY'
import json
import re
from pathlib import Path
from urllib.parse import urlsplit

baseline = Path("testdata/baseline")
golden = Path("tests/fixtures/golden")
snapshot = baseline / "pdf"
source_files = sorted(p.relative_to(golden) for p in golden.rglob("*") if p.is_file())
snapshot_files = sorted(p.relative_to(snapshot) for p in snapshot.rglob("*") if p.is_file())
if source_files != snapshot_files:
    raise SystemExit("PDF baseline snapshot does not match tests/fixtures/golden")

corpus_path = baseline / "http-response-corpus.json"
records = json.loads(corpus_path.read_text(encoding="utf-8"))
if not records:
    raise SystemExit("HTTP response corpus is empty")
for record in records:
    if not all(key in record for key in ("method", "path", "status", "headers", "body_base64")):
        raise SystemExit(f"incomplete HTTP response record: {record.get('id')}")
if not any(200 <= record["status"] < 300 for record in records):
    raise SystemExit("HTTP corpus has no successful response")
if not any(400 <= record["status"] < 500 for record in records):
    raise SystemExit("HTTP corpus has no client-error response")
if not any("query-secret" in record["path"] for record in records):
    raise SystemExit("HTTP corpus is missing the query-secret path probe")

paths = [(record["method"], urlsplit(record["path"]).path) for record in records]
route_source = Path("src/main.rs").read_text(encoding="utf-8")
route_literals = re.findall(r'\.route\(\s*"([^"]+)"', route_source)
missing = []
for route in route_literals:
    pieces = re.split(r"(\{[^}]+\})", route)
    expression = "".join("[^/]+" if part.startswith("{") else re.escape(part) for part in pieces)
    if not any(re.fullmatch(expression, path) for _, path in paths):
        missing.append(route)
if missing:
    raise SystemExit("HTTP corpus does not cover route literals: " + ", ".join(missing))

contract_source = Path("src/router_contract.rs").read_text(encoding="utf-8")
start = contract_source.index("let routes = [", contract_source.index("async fn every_management_route_requires_a_valid_session"))
end = contract_source.index("\n    ];", start)
route_cases = re.findall(
    r'\(\s*Method::(GET|POST|PUT|DELETE|PATCH)\s*,\s*"([^"]+)"\s*\)',
    contract_source[start:end],
    re.DOTALL,
)
missing_cases = [(method, path) for method, path in route_cases if (method, path) not in paths]
if missing_cases:
    formatted = ", ".join(f"{method} {path}" for method, path in missing_cases)
    raise SystemExit("HTTP corpus does not cover router_contract cases: " + formatted)

print(f"capture-baseline: {len(source_files)} PDF golden files and {len(records)} HTTP responses verified")
PY
