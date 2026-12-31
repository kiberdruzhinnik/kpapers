#!/usr/bin/env python3
"""Exercise the TrueNAS Compose deployment with a large RSS feed."""

from __future__ import annotations

import os
import secrets
import shutil
import socket
import subprocess
import tempfile
import urllib.error
import urllib.request
import uuid
import xml.etree.ElementTree as ET
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
API_IMAGE = os.environ.get("TRUENAS_E2E_API_IMAGE", "kpapers-api:e2e")
WEB_IMAGE = os.environ.get("TRUENAS_E2E_WEB_IMAGE", "kpapers-web:e2e")
API_REPOSITORY = "ghcr.io/kiberdruzhinnik/kpapers-api"
WEB_REPOSITORY = "ghcr.io/kiberdruzhinnik/kpapers-web"
ITEM_COUNT = 142
FEED_ID = str(uuid.uuid4())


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
        raise RuntimeError(f"command failed ({result.returncode}): {' '.join(command)}\n{result.stdout}")
    return result.stdout.strip()


def compose_command(
    project: str,
    env_file: Path,
    compose_file: Path,
    port_override: Path,
    temp_override: Path | None = None,
) -> list[str]:
    command = [
        "docker",
        "compose",
        "--env-file",
        str(env_file),
        "--project-name",
        project,
        "--file",
        str(compose_file),
        "--file",
        str(port_override),
    ]
    if temp_override:
        command.extend(["--file", str(temp_override)])
    return command


def request(url: str) -> tuple[int, bytes]:
    opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))
    try:
        with opener.open(url, timeout=30) as response:
            return response.status, response.read()
    except urllib.error.HTTPError as error:
        return error.code, error.read()


def seed_large_feed(data_dir: Path) -> None:
    seed_script = r"""
import os
import sqlite3
from datetime import datetime, timedelta, timezone

feed_id = os.environ["FEED_ID"]
database = sqlite3.connect("/data/kpapers.sqlite", timeout=30)
database.execute("PRAGMA busy_timeout=30000")
database.execute(
    "INSERT INTO feeds (id, slug, display_name, description) VALUES (?, ?, ?, ?)",
    (feed_id, "truenas-rss-temp-e2e", "TrueNAS RSS temp E2E", "fixture"),
)
database.execute(
    "INSERT INTO feed_years (feed_id, year) VALUES (?, 2026)", (feed_id,)
)
month_id = "truenas-rss-temp-e2e-month"
next_refresh = (datetime.now(timezone.utc) + timedelta(days=365)).isoformat()
database.execute(
    "INSERT INTO feed_months (id, feed_id, year, month, provider, source_url, next_refresh_at) "
    "VALUES (?, ?, 2026, 12, 'yandex_disk', 'https://disk.yandex.ru/d/e2e', ?)",
    (month_id, feed_id, next_refresh),
)
content = "<p>" + ("large rss temporary storage fixture. " * 900) + "</p>"
for index in range(142):
    document_id = f"truenas-rss-temp-e2e-{index:03}"
    filename = f"article-{index:03}.pdf"
    fingerprint = f"fixture-{index:03}"
    database.execute(
        "INSERT INTO source_documents "
        "(id, month_id, source_path, filename, source_url, content_fingerprint, size_bytes) "
        "VALUES (?, ?, ?, ?, 'https://disk.yandex.ru/d/e2e', ?, 1)",
        (document_id, month_id, f"/{filename}", filename, fingerprint),
    )
    database.execute(
        "INSERT INTO cached_content "
        "(document_id, content_fingerprint, extracted_text, first_page_text, sanitized_html, page_count) "
        "VALUES (?, ?, 'fixture', 'fixture', ?, 1)",
        (document_id, fingerprint, content),
    )
database.commit()
database.close()
"""
    run(
        [
            "docker",
            "run",
            "--pull",
            "missing",
            "--rm",
            "--interactive",
            "--network",
            "none",
            "--user",
            "568:568",
            "--volume",
            f"{data_dir}:/data",
            "--env",
            f"FEED_ID={FEED_ID}",
            "python:3.13-alpine",
            "python",
            "-",
        ],
        input_text=seed_script,
    )


def prepare_data_directory(data_dir: Path) -> None:
    run(
        [
            "docker",
            "run",
            "--pull",
            "missing",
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
            "import os; os.chown('/data', 568, 568); os.chmod('/data', 0o750)",
        ]
    )


def main() -> None:
    tag = f"truenas-rss-e2e-{os.getpid()}"
    api_tag = f"{API_REPOSITORY}:{tag}"
    web_tag = f"{WEB_REPOSITORY}:{tag}"
    project = f"kpapers-truenas-rss-e2e-{os.getpid()}"
    network_created = False
    temporary_directory = tempfile.TemporaryDirectory(prefix="kpapers-truenas-rss-e2e-")
    base_compose: list[str] | None = None
    try:
        run(["docker", "image", "tag", API_IMAGE, api_tag])
        run(["docker", "image", "tag", WEB_IMAGE, web_tag])

        network_created = subprocess.run(
            ["docker", "network", "inspect", "npm"],
            stdout=subprocess.DEVNULL,
            stderr=subprocess.DEVNULL,
            check=False,
        ).returncode != 0
        if network_created:
            run(["docker", "network", "create", "npm"])

        deployment = Path(temporary_directory.name)
        compose_file = deployment / "compose.yaml"
        shutil.copyfile(ROOT / "deploy/truenas/compose.yaml", compose_file)
        data_dir = deployment / "kpapers_data"
        data_dir.mkdir()
        prepare_data_directory(data_dir)

        with socket.socket() as server_socket:
            server_socket.bind(("127.0.0.1", 0))
            port = server_socket.getsockname()[1]

        env_file = deployment / ".env"
        env_file.write_text(
            "\n".join(
                [
                    f"IMAGE_TAG={tag}",
                    "OPERATOR_USERNAME=e2e",
                    "OPERATOR_PASSWORD_HASH=placeholder",
                    f"SESSION_SIGNING_KEY={secrets.token_hex(32)}",
                    "COOKIE_SECURE=false",
                    "KPAPERS_PROXY_URL=",
                    "PUBLIC_BASE_URL=http://localhost",
                ]
            )
            + "\n"
        )
        env_file.chmod(0o600)

        port_override = deployment / "test-port.yaml"
        port_override.write_text(
            "services:\n  kpapers-web:\n    ports:\n"
            f'      - "127.0.0.1:{port}:80"\n'
        )
        bad_temp_override = deployment / "missing-temp-dir.yaml"
        bad_temp_override.write_text(
            "services:\n  kpapers-api:\n"
            "    read_only: true\n"
            "    tmpfs:\n      - /tmp:ro,mode=1777,size=64m\n"
            "    environment:\n"
            "      SQLITE_TMPDIR: /nonexistent-kpapers-tmp\n"
            "      TMPDIR: /nonexistent-kpapers-tmp\n"
        )

        base_compose = compose_command(project, env_file, compose_file, port_override)
        bad_temp_compose = compose_command(
            project, env_file, compose_file, port_override, bad_temp_override
        )
        url = f"http://127.0.0.1:{port}/feeds/{FEED_ID}"

        print("Starting TrueNAS Compose services with missing SQLite temp directories and read-only /tmp")
        run(bad_temp_compose + ["up", "--detach", "--pull", "never", "--wait", "--wait-timeout", "90"])
        api_container = run(bad_temp_compose + ["ps", "--quiet", "kpapers-api"])
        api_user = run(["docker", "inspect", "--format", "{{.Config.User}}", api_container])
        if api_user != "568:568":
            raise AssertionError(f"TrueNAS API container user is {api_user!r}, expected '568:568'")
        if (data_dir.stat().st_uid, data_dir.stat().st_gid) != (568, 568):
            raise AssertionError("TrueNAS data bind mount is not owned by UID:GID 568:568")

        seed_large_feed(data_dir)
        status, _ = request(url)
        if status != 500:
            raise AssertionError(
                f"large RSS fixture did not reproduce the missing-temp-directory failure: HTTP {status}"
            )

        print("Recreating the TrueNAS API service with its image default SQLite temp dirs=/data")
        run(
            base_compose
            + ["up", "--detach", "--force-recreate", "--no-deps", "--pull", "never", "--wait", "--wait-timeout", "90", "kpapers-api"]
        )
        api_container = run(base_compose + ["ps", "--quiet", "kpapers-api"])
        api_user = run(["docker", "inspect", "--format", "{{.Config.User}}", api_container])
        api_env = run(["docker", "inspect", "--format", "{{json .Config.Env}}", api_container])
        if (
            api_user != "568:568"
            or "SQLITE_TMPDIR=/data" not in api_env
            or "TMPDIR=/data" not in api_env
        ):
            raise AssertionError(
                f"TrueNAS API runtime configuration mismatch: user={api_user!r}, env={api_env}"
            )

        status, body = request(url)
        if status != 200:
            raise AssertionError(f"large RSS request through the TrueNAS web proxy returned HTTP {status}")
        channel = ET.fromstring(body)
        items = channel.findall("./channel/item")
        if len(items) != ITEM_COUNT:
            raise AssertionError(f"expected {ITEM_COUNT} RSS items, received {len(items)}")
        print(f"TrueNAS Compose RSS E2E passed: UID:GID 568:568, {len(items)} RSS items")
    finally:
        if base_compose:
            subprocess.run(
                base_compose + ["down", "--volumes", "--remove-orphans"],
                stdout=subprocess.DEVNULL,
                stderr=subprocess.DEVNULL,
                check=False,
            )
        data_dir = Path(temporary_directory.name) / "kpapers_data"
        if data_dir.exists():
            subprocess.run(
                [
                    "docker",
                    "run",
                    "--pull",
                    "missing",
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
                    f"import os; os.chown('/data', {os.getuid()}, {os.getgid()}); os.chmod('/data', 0o700)",
                ],
                stdout=subprocess.DEVNULL,
                stderr=subprocess.DEVNULL,
                check=False,
            )
        temporary_directory.cleanup()
        subprocess.run(
            ["docker", "image", "rm", api_tag, web_tag],
            stdout=subprocess.DEVNULL,
            stderr=subprocess.DEVNULL,
            check=False,
        )
        if network_created:
            subprocess.run(
                ["docker", "network", "rm", "npm"],
                stdout=subprocess.DEVNULL,
                stderr=subprocess.DEVNULL,
                check=False,
            )


if __name__ == "__main__":
    main()
