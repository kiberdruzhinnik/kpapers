# Deployment with Docker Compose

The deployment runs one Go API and scheduler, plus an Nginx web container. Only the web container publishes a host port. The API is available to Nginx on a private Compose network and stores SQLite and extracted content in the named `kpapers_data` volume. Gin serves the API from a statically linked Go binary. The API and extractor use `scratch` runtime images; TLS roots are embedded in the binary. PDF text extraction and vector-region rendering run in-process through the `pdfoxide` Go cgo bindings for upstream's prebuilt `pdf_oxide` 0.3.82 static library.

## Configure and start

Install Docker Engine and the Docker Compose plugin, then from the repository directory:

```sh
cp .env.example .env
```

Before generating the hash, edit `.env` and replace the blank values with temporary nonempty values so Compose can build and run the helper. These values are only for the build/hash command; do not start the stack until you replace them:

```dotenv
OPERATOR_PASSWORD_HASH=helper
SESSION_SIGNING_KEY=01234567890123456789012345678901
```

Then build the API image:

```sh
docker compose build api
```

Generate the Argon2 hash without echoing the password in the terminal:

```sh
read -r -s -p 'Operator password: ' operator_password; printf '\n'
printf '%s\n' "$operator_password" | docker compose run --rm --no-deps -T -i api /usr/local/bin/kpapers-api --hash-password
unset operator_password
```

Replace the temporary `OPERATOR_PASSWORD_HASH` in `.env` with the resulting hash as a single-quoted value, for example `OPERATOR_PASSWORD_HASH='$argon2id$...'`; the quotes keep Compose from treating the hash's dollar signs as variable references. Generate a signing key with `openssl rand -hex 32` and replace the temporary `SESSION_SIGNING_KEY` in `.env`. The generated key is 32 bytes; shorter values make the API reject startup. Compose checks that both secrets are nonempty before creating containers. Keep `.env` private and out of source control. Set `PUBLIC_BASE_URL` to the externally visible base URL; for HTTPS use `COOKIE_SECURE=true`. For local HTTP development only, set `COOKIE_SECURE=false`.

Start or update the stack:

```sh
docker compose up --build -d
docker compose ps
```

Both services have container health checks. Compose waits for the API health check before starting the web service. The app is available on `http://localhost:${WEB_PORT:-8080}/manage/`. Sign in with the username and password used to create the hash. Configure feeds and month links using the [operator guide](operator-guide.md).

## Local human testing

For a disposable local environment, run:

```sh
./scripts/quickstart.sh
```

The script generates and prints a random operator password, binds the web service to all host interfaces on port `18081`, and uses its own `.env.quickstart`, Compose project, and named data volume. Open `http://localhost:18081/manage/` on the host, or use the host's IP address from another device on the network. This environment is non-production and does not share the deployment's `.env` or database. To remove the test stack and permanently delete its database, cached files, local images, and generated credentials, run:

```sh
./scripts/quickstart-down.sh
```

## Runtime image

The API and extractor runtime images use `scratch` and contain only their static binaries, the upstream PDF library license texts, and pre-created data directories. Linux binaries are statically linked against glibc; the images contain no shell, package manager, shared libraries, or CA certificate package. Processes run as UID:GID `568:568`. Mount `/data` for the API and `/output` for the extractor, and preserve ownership for UID:GID `568:568`. The API uses `/data` for SQLite files and temporary spill storage. TLS roots are embedded, so HTTPS provider access works without a CA package in the image. For diagnostics, use the API healthcheck command (`docker exec <api-container> /usr/local/bin/kpapers-api --healthcheck`) and the API's structured operational logs and Gin access logs on stdout; the application containers have no shell.

## Optional fetch proxy

Set `KPAPERS_PROXY_URL` in `.env` to route inherited feeds through a deployment-wide HTTP or SOCKS5 proxy, for example `KPAPERS_PROXY_URL=socks5://proxy.example:1080` or `KPAPERS_PROXY_URL=http://user:password@proxy.example:8080`. The application validates this value at startup and rejects unsupported schemes or malformed URLs without printing credentials. Omit it to use a direct connection when no GUI proxy is set.

Per-feed custom proxy settings take precedence, followed by the global GUI setting, then `KPAPERS_PROXY_URL`, then direct access. A feed set to **Connect directly** bypasses all proxy settings. GUI proxy URLs are stored in the application SQLite database; limit access to the data volume and its backups. Keep `.env` private because an environment proxy URL may also contain credentials. Proxy URLs do not change the application's public folder URL validation or download safety limits.

## PDF text extraction

The API extracts each PDF page with `pdfoxide` bindings backed by `pdf_oxide` 0.3.82. Vector regions are rendered in-process by the bundled engine, with Go cropping and image post-processing; no `poppler` or `pdftoppm` runtime is used. Extraction runs without OCR or an auxiliary worker. Scanned-only PDFs without an extractable text layer are reported as failures; the last successful cached content remains available. See [PDF extraction behavior](pdf-behavior.md) for image and cache details.

## Backup

Stop the single API instance first so SQLite has no active writes and its WAL is checkpointed. This example archives the entire named volume, including database and cached content:

```sh
docker compose stop
mkdir -p backups
docker run --rm \
  -v "${COMPOSE_PROJECT_NAME:-kpapers}_kpapers_data:/data:ro" \
  -v "$PWD/backups:/backup" \
  alpine:3.20 \
  tar -czf /backup/kpapers-data-$(date -u +%Y%m%dT%H%M%SZ).tar.gz -C /data .
docker compose start
```

Compose names the volume `<project>_kpapers_data`; by default the project name is the repository directory (`kpapers`). If `COMPOSE_PROJECT_NAME` is set, use its value in the volume name. Store backups securely because they contain operator-managed feed data and extracted article text.

## Restore

Stop the deployment. Preserve the current volume first if it contains data you may need. Remove and recreate the named volume, then extract the archive into it:

```sh
docker compose down
docker volume rm "${COMPOSE_PROJECT_NAME:-kpapers}_kpapers_data"
docker volume create "${COMPOSE_PROJECT_NAME:-kpapers}_kpapers_data"
docker run --rm \
  -v "${COMPOSE_PROJECT_NAME:-kpapers}_kpapers_data:/data" \
  -v "$PWD/backups:/backup:ro" \
  alpine:3.20 \
  sh -c 'tar -xzf /backup/CHOOSE-BACKUP.tar.gz -C /data && chown -R 568:568 /data'
docker compose up -d
docker compose ps
```

Replace `CHOOSE-BACKUP.tar.gz` with the selected archive filename. The API runs migrations at startup; verify that the operator can sign in and that configured public feeds return their cached entries.
