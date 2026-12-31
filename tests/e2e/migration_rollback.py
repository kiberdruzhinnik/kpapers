#!/usr/bin/env python3
"""Verify Go upgrade and Rust rollback against a SQLx-created SQLite volume."""

from __future__ import annotations

import hashlib
import json
import os
import shutil
import socket
import subprocess
import tempfile
import time
import urllib.error
import urllib.request
import uuid
from datetime import datetime, timezone
from pathlib import Path
from xml.etree import ElementTree

ROOT = Path(__file__).resolve().parents[2]
BASELINE_DATABASE = ROOT / "testdata/baseline/rust-migrated.sqlite"
PDF_PATH = ROOT / "fuzz/corpus/pdf_bytes/article-alpha.pdf"
API_IMAGE = os.environ.get("MIGRATION_E2E_GO_API_IMAGE", "kpapers-api:e2e")
RUST_API_IMAGE = os.environ.get(
    "MIGRATION_E2E_RUST_API_IMAGE",
    "ghcr.io/kiberdruzhinnik/kpapers-api:sha-e5db18f",
)
FOLDER = "migration"
MONTH_ID = "baseline-month"
DOCUMENT_ID = "baseline-document"


def run(command: list[str], *, input_text: str | None = None) -> str:
    result = subprocess.run(
        command,
        input=input_text,
        text=True,
        stdout=subprocess.PIPE,
        stderr=subprocess.STDOUT,
        check=False,
    )
    if result.returncode != 0:
        raise RuntimeError(
            f"command failed ({result.returncode}): {' '.join(command)}\n{result.stdout[-12000:]}"
        )
    return result.stdout.strip()


def database_query(data_dir: Path, script: str) -> object:
    output = run(
        [
            "docker",
            "run",
            "--rm",
            "--network",
            "none",
            "--user",
            "0:0",
            "--volume",
            f"{data_dir}:/data",
            "python:3.13-alpine",
            "python",
            "-c",
            script,
        ]
    )
    return json.loads(output)


def migration_state(data_dir: Path) -> list[list[object]]:
    state = database_query(
        data_dir,
        "import json,sqlite3; c=sqlite3.connect('/data/kpapers.sqlite'); "
        "print(json.dumps(c.execute('SELECT version,description,hex(checksum),success "
        "FROM _sqlx_migrations ORDER BY version').fetchall()))",
    )
    if not isinstance(state, list):
        raise AssertionError(f"migration state was not a list: {state!r}")
    return state


def prepare_database(data_dir: Path, fixture_dir: Path, digest: str) -> None:
    now = datetime.now(timezone.utc)
    sql = """
import json, os, sqlite3
c = sqlite3.connect('/data/kpapers.sqlite', timeout=30)
c.execute('PRAGMA busy_timeout=30000')
c.execute(
    "UPDATE feed_years SET year=? WHERE feed_id='baseline-feed' AND year=2026",
    (int(os.environ['YEAR']),),
)
c.execute(
    "UPDATE feed_months SET source_url='fixture://migration/',year=?,month=?,"
    "last_attempt_at=NULL,next_refresh_at=NULL,last_result=NULL,last_error=NULL WHERE id=?",
    (int(os.environ['YEAR']), int(os.environ['MONTH']), os.environ['MONTH_ID']),
)
c.execute(
    "UPDATE source_documents SET provider_file_id=?,source_path=?,filename=?,"
    "source_url=?,content_fingerprint=?,size_bytes=?,extraction_status='success',last_error=NULL "
    "WHERE id=?",
    (os.environ['PDF_NAME'], os.environ['PDF_NAME'], os.environ['PDF_NAME'],
     'https://fixture.invalid/migration/' + os.environ['PDF_NAME'],
     os.environ['PDF_DIGEST'], int(os.environ['PDF_SIZE']), os.environ['DOCUMENT_ID']),
)
c.execute(
    "UPDATE cached_content SET content_fingerprint=?,extracted_text='Rust v59 cached text',"
    "first_page_text='Rust v59 first page',sanitized_html='<p>Rust v59 cached content</p>',"
    "page_count=2 WHERE document_id=?",
    ('pdf-text-v59:pdf_oxide:' + os.environ['PDF_DIGEST'], os.environ['DOCUMENT_ID']),
)
c.commit()
print(json.dumps({'feed_months': c.total_changes}))
c.close()
"""
    env = [
        "--env",
        f"YEAR={now.year}",
        "--env",
        f"MONTH={now.month}",
        "--env",
        f"MONTH_ID={MONTH_ID}",
        "--env",
        f"DOCUMENT_ID={DOCUMENT_ID}",
        "--env",
        f"PDF_NAME={PDF_PATH.name}",
        "--env",
        f"PDF_DIGEST={digest}",
        "--env",
        f"PDF_SIZE={PDF_PATH.stat().st_size}",
    ]
    run(
        [
            "docker",
            "run",
            "--rm",
            "--network",
            "none",
            "--user",
            "0:0",
            "--volume",
            f"{data_dir}:/data",
            *env,
            "python:3.13-alpine",
            "python",
            "-c",
            sql,
        ]
    )
    folder = fixture_dir / FOLDER
    folder.mkdir(parents=True)
    shutil.copyfile(PDF_PATH, folder / PDF_PATH.name)
    for path in (fixture_dir, folder, folder / PDF_PATH.name):
        path.chmod(0o755 if path.is_dir() else 0o644)
    run(
        [
            "docker",
            "run",
            "--rm",
            "--network",
            "none",
            "--user",
            "0:0",
            "--volume",
            f"{data_dir}:/data",
            "python:3.13-alpine",
            "python",
            "-c",
            "import os; os.chown('/data',568,568); os.chown('/data/kpapers.sqlite',568,568)",
        ]
    )


def free_port() -> int:
    with socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        return int(sock.getsockname()[1])


def request(url: str) -> tuple[int, bytes]:
    opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))
    try:
        with opener.open(url, timeout=3) as response:
            return response.status, response.read()
    except urllib.error.HTTPError as error:
        return error.code, error.read()


def start_api(
    image: str,
    container_name: str,
    data_dir: Path,
    port: int,
    password_hash: str,
    signing_key: str,
    fixture_dir: Path | None = None,
) -> None:
    command = [
        "docker",
        "run",
        "--detach",
        "--name",
        container_name,
        "--publish",
        f"127.0.0.1:{port}:8080",
        "--volume",
        f"{data_dir}:/data",
        "--env",
        "DATABASE_URL=sqlite:///data/kpapers.sqlite?mode=rwc",
        "--env",
        "SQLITE_TMPDIR=/data",
        "--env",
        "TMPDIR=/data",
        "--env",
        "OPERATOR_USERNAME=migration-e2e",
        "--env",
        f"OPERATOR_PASSWORD_HASH={password_hash}",
        "--env",
        f"SESSION_SIGNING_KEY={signing_key}",
        "--env",
        "COOKIE_SECURE=false",
    ]
    if fixture_dir is not None:
        command.extend(
            [
                "--volume",
                f"{fixture_dir}:/fixtures:ro",
                "--env",
                "E2E_FIXTURE_MODE=true",
                "--env",
                "E2E_FIXTURE_DIR=/fixtures",
            ]
        )
    command.append(image)
    run(command)


def wait_for_healthy(container_name: str, port: int) -> None:
    deadline = time.monotonic() + 120
    health = "starting"
    while time.monotonic() < deadline:
        status = run(
            [
                "docker",
                "inspect",
                "--format",
                "{{if .State.Health}}{{.State.Health.Status}}{{else}}none{{end}}",
                container_name,
            ]
        )
        health = status
        try:
            code, _ = request(f"http://127.0.0.1:{port}/healthz")
            if code == 200 and health == "healthy":
                return
        except (urllib.error.URLError, TimeoutError):
            pass
        time.sleep(2)
    logs = run(["docker", "logs", container_name])
    raise AssertionError(f"container {container_name} did not become healthy ({health})\n{logs[-12000:]}")


def stop_api(container_name: str) -> None:
    subprocess.run(["docker", "stop", "--time", "15", container_name], check=False, capture_output=True)
    subprocess.run(["docker", "rm", container_name], check=False, capture_output=True)


def refresh_state(data_dir: Path) -> dict[str, object]:
    script = """
import json, sqlite3
c = sqlite3.connect('/data/kpapers.sqlite')
c.row_factory = sqlite3.Row
cache = c.execute(
    'SELECT content_fingerprint,sanitized_html FROM cached_content WHERE document_id=?',
    ('baseline-document',),
).fetchone()
doc = c.execute(
    'SELECT extraction_status,last_error FROM source_documents WHERE id=?',
    ('baseline-document',),
).fetchone()
month = c.execute(
    'SELECT last_result,last_error FROM feed_months WHERE id=?', ('baseline-month',)
).fetchone()
job = c.execute(
    'SELECT status FROM refresh_jobs WHERE month_id=? ORDER BY requested_at DESC LIMIT 1',
    ('baseline-month',),
).fetchone()
print(json.dumps({
    'fingerprint': cache['content_fingerprint'], 'html': cache['sanitized_html'],
    'document_status': doc['extraction_status'], 'document_error': doc['last_error'],
    'month_result': month['last_result'], 'month_error': month['last_error'],
    'job_status': job['status'] if job else None,
}))
c.close()
"""
    state = database_query(data_dir, script)
    if not isinstance(state, dict):
        raise AssertionError(f"refresh state was not an object: {state!r}")
    return state


def wait_for_refresh(data_dir: Path, expected: str) -> dict[str, object]:
    deadline = time.monotonic() + 120
    last: dict[str, object] = {}
    while time.monotonic() < deadline:
        last = refresh_state(data_dir)
        if expected == "success" and last.get("job_status") == "completed":
            if str(last.get("fingerprint", "")).startswith("pdf-text-v60:pdf_oxide:") and last.get(
                "month_result"
            ) == "success":
                return last
            raise AssertionError(f"Go refresh completed without v60 cache fingerprint: {last!r}")
        if expected == "failure" and last.get("month_result") == "failure":
            return last
        time.sleep(2)
    raise AssertionError(f"timed out waiting for {expected} refresh; last state={last!r}")


def point_month_at_missing_fixture(data_dir: Path) -> None:
    database_query(
        data_dir,
        "import sqlite3; c=sqlite3.connect('/data/kpapers.sqlite'); "
        "c.execute(\"UPDATE feed_months SET source_url='fixture://missing/',next_refresh_at=NULL,"
        "last_attempt_at=NULL,last_result=NULL,last_error=NULL WHERE id=?\",('baseline-month',)); "
        "c.commit(); c.close(); print('{}')",
    )


def main() -> None:
    if not BASELINE_DATABASE.is_file() or not PDF_PATH.is_file():
        raise FileNotFoundError("the Rust SQLite baseline or native PDF fixture is missing")
    digest = hashlib.sha256(PDF_PATH.read_bytes()).hexdigest()
    password_hash = run(
        [
            "docker",
            "run",
            "--rm",
            "--interactive",
            "--network",
            "none",
            "--entrypoint",
            "/usr/local/bin/kpapers-api",
            API_IMAGE,
            "--hash-password",
        ],
        input_text="migration-e2e-password\n",
    )
    signing_key = uuid.uuid4().hex + uuid.uuid4().hex
    go_name = f"kpapers-migration-go-{uuid.uuid4().hex[:8]}"
    rust_name = f"kpapers-migration-rust-{uuid.uuid4().hex[:8]}"
    with tempfile.TemporaryDirectory(prefix="kpapers-migration-e2e-") as temporary:
        root = Path(temporary)
        root.chmod(0o755)
        data_dir = root / "data"
        fixture_dir = root / "fixtures"
        data_dir.mkdir(mode=0o750)
        fixture_dir.mkdir(mode=0o755)
        shutil.copyfile(BASELINE_DATABASE, data_dir / "kpapers.sqlite")
        prepare_database(data_dir, fixture_dir, digest)
        before = migration_state(data_dir)
        if len(before) != 8:
            raise AssertionError(f"expected 8 SQLx migrations in Rust volume, got {before!r}")

        go_port = free_port()
        start_api(API_IMAGE, go_name, data_dir, go_port, password_hash, signing_key, fixture_dir)
        try:
            wait_for_healthy(go_name, go_port)
            if migration_state(data_dir) != before:
                raise AssertionError("Go startup changed the SQLx migration history")
            success = wait_for_refresh(data_dir, "success")
            if success["document_status"] != "success" or success["month_result"] != "success":
                raise AssertionError(f"Go refresh did not succeed: {success!r}")
        finally:
            stop_api(go_name)

        point_month_at_missing_fixture(data_dir)
        failure_port = free_port()
        start_api(API_IMAGE, go_name, data_dir, failure_port, password_hash, signing_key, fixture_dir)
        try:
            wait_for_healthy(go_name, failure_port)
            failure = wait_for_refresh(data_dir, "failure")
            if failure["fingerprint"] != success["fingerprint"] or failure["html"] != success["html"]:
                raise AssertionError("failed refresh did not preserve the last successful cached content")
            if failure["month_result"] != "failure":
                raise AssertionError(f"missing fixture did not produce the expected failure: {failure!r}")
        finally:
            stop_api(go_name)

        rust_port = free_port()
        start_api(RUST_API_IMAGE, rust_name, data_dir, rust_port, password_hash, signing_key)
        try:
            wait_for_healthy(rust_name, rust_port)
            status, body = request(f"http://127.0.0.1:{rust_port}/feeds/baseline-feed")
            channel = ElementTree.fromstring(body) if status == 200 else None
            title = channel.findtext("./channel/title") if channel is not None else None
            if status != 200 or title != "Baseline feed":
                raise AssertionError(
                    f"Rust rollback RSS check failed: HTTP {status}, body={body[:2000]!r}"
                )
        finally:
            stop_api(rust_name)

        if migration_state(data_dir) != before:
            raise AssertionError("Rust rollback changed the SQLx migration history")
        summary = (
            "### Go database upgrade and Rust rollback\n\n"
            f"- Existing SQLx migration rows: {len(before)}; unchanged through both startups.\n"
            f"- Go refresh wrote cache fingerprint `{success['fingerprint']}`.\n"
            "- A subsequent provider failure preserved the successful cache bytes.\n"
            f"- Rust baseline API returned RSS HTTP {status} from the same volume.\n"
        )
        print(summary)
        summary_path = os.environ.get("GITHUB_STEP_SUMMARY")
        if summary_path:
            with Path(summary_path).open("a", encoding="utf-8") as output:
                output.write(summary)


if __name__ == "__main__":
    main()
