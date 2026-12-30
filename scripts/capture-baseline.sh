#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

export KPAPERS_BASELINE_HTTP_OUTPUT="$ROOT/testdata/baseline/http-response-corpus.json"
export KPAPERS_BASELINE_GROUND_TRUTH_OUTPUT="$ROOT/testdata/baseline/ground-truth.json"
export KPAPERS_BASELINE_SQLITE_OUTPUT="$ROOT/testdata/baseline/rust-migrated.sqlite"
cargo test --locked --bin kpapers-api -- --ignored capture_http_response_corpus

python3 - <<'PY'
import json
import re
import sqlite3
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

ground_truth_path = baseline / "ground-truth.json"
ground_truth = json.loads(ground_truth_path.read_text(encoding="utf-8"))
for key, minimum in {
    "url": 5,
    "proxy_sanitized": 3,
    "axum_rejections": 6,
    "argon2_phc_hashes": 3,
    "signed_kpapers_session_cookies": 3,
}.items():
    values = ground_truth.get(key)
    if not isinstance(values, list) or len(values) < minimum:
        raise SystemExit(f"ground-truth vector {key!r} is missing or incomplete")
expected_rejections = {
    "path_i64_invalid",
    "query_bool_invalid",
    "oversized_json_body",
    "trailing_slash",
    "wrong_method",
    "unknown_path",
}
actual_rejections = {record.get("id") for record in ground_truth["axum_rejections"]}
if actual_rejections != expected_rejections:
    raise SystemExit("ground-truth axum rejection probes do not match the required cases")
if any(
    "body_base64" not in record or not isinstance(record["body_base64"], str)
    for record in ground_truth["axum_rejections"]
):
    raise SystemExit("ground-truth axum rejection body field is missing or invalid")
if any(not item.get("phc", "").startswith("$argon2id$") for item in ground_truth["argon2_phc_hashes"]):
    raise SystemExit("ground-truth Argon2 hashes must be Argon2id PHC strings")
if any(not item.get("cookie", "").startswith("kpapers_session=") for item in ground_truth["signed_kpapers_session_cookies"]):
    raise SystemExit("ground-truth signed session cookie is empty or malformed")

sqlite_path = baseline / "rust-migrated.sqlite"
if not sqlite_path.is_file() or sqlite_path.stat().st_size == 0:
    raise SystemExit("Rust-migrated SQLite fixture is missing or empty")
with sqlite3.connect(sqlite_path) as connection:
    if connection.execute("PRAGMA integrity_check").fetchone()[0] != "ok":
        raise SystemExit("Rust-migrated SQLite fixture failed integrity_check")
    migrations = connection.execute("SELECT version FROM _sqlx_migrations ORDER BY version").fetchall()
    if len(migrations) != 8:
        raise SystemExit(f"expected 8 Rust SQLx migrations, found {len(migrations)}")
    if connection.execute("SELECT count(*) FROM feeds WHERE id='baseline-feed'").fetchone()[0] != 1:
        raise SystemExit("SQLite fixture is missing the baseline feed row")
    if connection.execute("SELECT count(*) FROM cached_content WHERE document_id='baseline-document'").fetchone()[0] != 1:
        raise SystemExit("SQLite fixture is missing the baseline cached-content row")

print("capture-baseline: URL, proxy, rejection, Argon2, session, and migrated SQLite vectors verified")
PY

python3 - <<'PY'
import hashlib
import tomllib
import urllib.request
from pathlib import Path

metadata = {}
for line in Path("scripts/native-pdf-oxide.lock").read_text(encoding="utf-8").splitlines():
    line = line.strip()
    if line and not line.startswith("#"):
        key, value = line.split("=", 1)
        metadata[key.strip()] = value.strip()

lock = tomllib.loads(Path("Cargo.lock").read_text(encoding="utf-8"))
packages = [package for package in lock["package"] if package["name"] == "pdf_oxide"]
if len(packages) != 1:
    raise SystemExit(f"expected one pdf_oxide Cargo.lock entry, found {len(packages)}")
package = packages[0]
if (
    package["version"] != metadata["baseline_cargo_lock_version"]
    or package["checksum"] != metadata["baseline_cargo_lock_checksum"]
):
    raise SystemExit("native-pdf-oxide.lock baseline provenance does not match Cargo.lock")
if metadata["features"] != "jpeg2000,rendering":
    raise SystemExit("native pdf_oxide feature list changed unexpectedly")
if metadata["registry"] != "crates.io" or metadata["registry_checksum"] != metadata["tarball_sha256"]:
    raise SystemExit("native pdf_oxide target archive metadata does not match the crates.io checksum")

url = f"https://static.crates.io/crates/pdf_oxide/pdf_oxide-{metadata['version']}.crate"
with urllib.request.urlopen(url, timeout=60) as response:
    digest = hashlib.sha256(response.read()).hexdigest()
if digest != metadata["tarball_sha256"] or digest != metadata["registry_checksum"]:
    raise SystemExit("downloaded pdf_oxide target archive SHA-256 does not match the crates.io checksum")
print(
    "capture-baseline: pdf_oxide baseline "
    f"{package['version']} provenance and target {metadata['version']} crates.io checksum verified"
)
PY
