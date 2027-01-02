# Export PDFs from cloud links or local files

`kpapers-extract` processes PDFs from Mail Cloud and Yandex Disk public links or from a local `.pdf` file, applies the application's existing PDF cleanup, and writes Markdown. It supports public folder links, direct provider PDF file links, and local PDF files. Subfolders and non-PDF files in cloud folders are ignored, and source PDF bytes are not kept in the output directory.

## Inputs and output paths

The second argument is either an output directory or an exact Markdown file path, depending on the input source:

| Input source | Accepted form | Second argument |
| --- | --- | --- |
| Mail Cloud folder | `https://cloud.mail.ru/public/<owner>/<token>` | Output directory |
| Yandex Disk folder | `https://disk.yandex.ru/d/<token>` when the shared root is a folder | Output directory |
| Mail Cloud PDF file | `https://cloud.mail.ru/public/<owner>/<token>/<filename.pdf>` | Exact Markdown file path |
| Yandex Disk PDF file share | `https://disk.yandex.ru/d/<token>` when the shared root is a PDF file | Exact Markdown file path |
| Yandex Disk file viewer | `https://disk.yandex.ru/d/<token>?path=/.../<filename.pdf>` | Exact Markdown file path |
| Local PDF | A path to an existing regular `.pdf` file | Exact Markdown file path |

For folder links, the command creates the output directory if needed and writes one Markdown file per successfully processed direct child PDF there, even when the folder contains only one PDF. Existing Markdown files with the same generated name are replaced on a later run. Each folder output file uses the upstream PDF's filename without its `.pdf` extension. Path separators and filesystem-reserved characters are replaced; if multiple files map to the same name, a stable suffix keeps their Markdown names distinct.

For direct provider PDF file links and local PDF files, the second argument is the exact Markdown output file path. Missing parent directories are created before writing. An existing output file is replaced only after extraction succeeds; if resolution, download, reading, or extraction fails, no Markdown file is written and the command exits unsuccessfully. A requested output path that is an existing directory or whose parent cannot be created or written is reported as a filesystem error.

Direct provider links are resolved through the provider APIs before downloading. Unsupported hosts or schemes, credentials, explicit ports, unexpected query parameters or fragments, and missing, non-PDF, or folder targets are rejected with an actionable error before PDF bytes are downloaded. Local inputs must be a single existing regular `.pdf` file within the configured size limit; local directories, globs, and multiple source arguments are not supported.

String inputs that begin with a URL scheme (`scheme://`) are interpreted as provider links; other strings are treated as local filesystem paths.

## Download a prebuilt binary

Maintainers can run the **Build extractor binaries** GitHub Actions workflow (`.github/workflows/build-extractor-binaries.yml`) manually from the Actions tab, selecting a branch or tag. Pushes, tags, pull requests, and schedules do not trigger it. It uploads one artifact per platform but does not create a GitHub Release: `kpapers-extract-linux-amd64` (linux amd64), `kpapers-extract-windows-amd64` (windows amd64, containing `kpapers-extract.exe`), and `kpapers-extract-macos-arm64` (macos arm64). Download the artifact, unzip it, and run the binary with the same arguments as the Docker image:

```sh
# macOS/Linux: make it executable, then run a local PDF
chmod +x kpapers-extract
./kpapers-extract ./downloads/article.pdf ./extracted/article.md
```

```powershell
# Windows PowerShell
.\kpapers-extract.exe .\downloads\article.pdf .\extracted\article.md
```

The Windows binary links its runtime statically and passes the non-system DLL check. Linux builds are fully static glibc binaries and have no dynamic loader or shared-library dependencies. macOS builds use system frameworks.

Vector-graphic regions are rendered in-process by the bundled `pdf_oxide` renderer, so no external PDF renderer (`poppler`/`pdftoppm`) is required.

## Build and run from a Go checkout

Use Go 1.27.5. The ordinary package build is:

```sh
go build -o kpapers-extract ./cmd/kpapers-extract
```

PDF extraction uses the native `pdf_oxide` bridge. On a glibc Linux host with Go 1.27.5, fetch the upstream 0.3.83 static archive; the script checks its committed SHA-256 pin before it is used:

```sh
PDF_OXIDE_PLATFORM=linux-amd64 \
PDF_OXIDE_OUTPUT_DIR=.tmp/pdf-oxide-native \
./scripts/fetch-pdf-oxide-native.sh
PDF_OXIDE_NATIVE_DIR="$PWD/.tmp/pdf-oxide-native"
CGO_ENABLED=1 \
CGO_CFLAGS="-I$PDF_OXIDE_NATIVE_DIR/include" \
CGO_LDFLAGS="-Wl,--start-group $PDF_OXIDE_NATIVE_DIR/lib/libpdf_oxide.a -lm -lpthread -ldl -lrt -lutil -Wl,--end-group" \
CGO_LDFLAGS_ALLOW='-Wl,.*' \
go build -trimpath -tags pdf_oxide_native,netgo,osusergo \
  -ldflags='-linkmode external -extldflags "-static -lstdc++"' \
  -o kpapers-extract ./cmd/kpapers-extract
./scripts/check-static-binary.sh ./kpapers-extract
./kpapers-extract \
  tests/fixtures/pdf-stroke-bold-join/20250518-labor-epoch-comparison.pdf \
  .tmp/labor-epoch-comparison.md
```

Then pass a source followed by the output path:

```sh
# Mail Cloud or Yandex Disk folder URL -> output directory
./kpapers-extract \
  'https://disk.yandex.ru/d/<public-token>' ./extracted

# Provider PDF file link -> exact Markdown file
./kpapers-extract \
  'https://cloud.mail.ru/public/<owner>/<token>/<filename.pdf>' \
  ./extracted/article.md

# Yandex Disk PDF file in a shared folder -> exact Markdown file
./kpapers-extract \
  'https://disk.yandex.ru/d/<public-token>?path=/<folder>/<filename.pdf>' \
  ./extracted/article.md

# Local PDF file -> exact Markdown file
./kpapers-extract \
  ./downloads/article.pdf ./extracted/article.md
```

For command usage, run `kpapers-extract --help`.

## Configuration and failures

- `KPAPERS_PROXY_URL` optionally routes provider requests through an `http://` or `socks5://` proxy with an explicit port. Malformed proxy configuration stops provider-source runs before provider requests. Local PDF inputs do not validate or use proxy configuration.
- `MAX_PDF_BYTES` sets the maximum PDF size for provider downloads and local PDF files. It defaults to 25 MiB, matching application ingestion.
- Folder listing or output-directory creation errors stop the run. Individual folder PDF download, extraction, and write failures are reported separately; the command continues with other PDFs and exits unsuccessfully if any file fails.
- For a single provider file link or local PDF, resolution or local-file validation errors stop the run before output is written. Download, extraction, or write failures are reported and exit unsuccessfully without leaving a partial or empty Markdown file.
- Scanned-only PDFs are not OCR processed; they are reported as failures.

## Run the published Docker image

The release workflow publishes `kpapers-extractor` to GitHub Container Registry for `linux/amd64` only. The entrypoint takes the same two positional arguments as the local CLI: a source and an output directory or Markdown file path. Replace `<OWNER>` with the repository owner and mount writable host output at `/output`.

For a cloud folder link:

```sh
mkdir -p ./extracted
docker run --rm \
  --user "$(id -u):$(id -g)" \
  -v "$PWD/extracted:/output" \
  ghcr.io/<OWNER>/kpapers-extractor:latest \
  'https://disk.yandex.ru/d/<public-token>' /output
```

For a direct provider PDF file link, use the exact Markdown output path under `/output`:

```sh
mkdir -p ./extracted
docker run --rm \
  --user "$(id -u):$(id -g)" \
  -v "$PWD/extracted:/output" \
  ghcr.io/<OWNER>/kpapers-extractor:latest \
  'https://cloud.mail.ru/public/<owner>/<token>/<filename.pdf>' \
  /output/article.md
```

For a mounted local PDF, mount the PDF read-only and mount a writable host directory for the Markdown output:

```sh
mkdir -p ./extracted
docker run --rm \
  --user "$(id -u):$(id -g)" \
  -v "$PWD/downloads/article.pdf:/input/article.pdf:ro" \
  -v "$PWD/extracted:/output" \
  ghcr.io/<OWNER>/kpapers-extractor:latest \
  /input/article.pdf /output/article.md
```

The container runs as UID:GID `568:568` by default. The examples override that with the invoking host user so the generated files are writable without changing host-directory ownership. Alternatively, grant write permission on the mounted output directory to UID:GID `568:568`. When a provider requires a proxy, pass it with `-e KPAPERS_PROXY_URL=...`; `MAX_PDF_BYTES` can also be set with `-e MAX_PDF_BYTES=...`.
