# cloud-drive-pdf-export Specification

## Purpose

Lets a user export readable Markdown from PDFs in a supported public Mail Cloud or Yandex Disk folder, shared as a specific provider PDF file link, or provided as a local PDF file, without operating the web application.

## Requirements

### Requirement: Accept supported public folder links and an output directory
The CLI SHALL accept a public folder URL on `cloud.mail.ru` or `disk.yandex.ru` and a destination directory for Markdown output.

#### Scenario: Run with a Mail Cloud folder
- **WHEN** the user supplies a valid supported Mail Cloud public folder URL and an output directory
- **THEN** the CLI lists and processes eligible PDFs from that folder

#### Scenario: Run with a Yandex Disk folder
- **WHEN** the user supplies a valid supported Yandex Disk public folder URL and an output directory
- **THEN** the CLI lists and processes eligible PDFs from that folder

#### Scenario: Reject an unsupported or malformed URL
- **WHEN** the user supplies a URL that does not match any supported Mail Cloud or Yandex Disk folder or PDF file link format
- **THEN** the CLI reports an actionable input error and does not fetch files

### Requirement: Process only direct child PDFs
The CLI SHALL process PDF files directly inside the shared folder and SHALL NOT traverse subfolders.

#### Scenario: Folder contains direct PDFs and a subfolder
- **WHEN** the provider folder contains PDF files and a subfolder
- **THEN** the CLI processes the direct PDF files and ignores the subfolder and its contents

#### Scenario: Folder contains non-PDF files
- **WHEN** the provider folder contains direct non-PDF files
- **THEN** the CLI ignores those files

### Requirement: Write one Markdown extraction per PDF
For each successfully downloaded or read PDF, the CLI SHALL write a Markdown file using the existing PDF text cleanup and formatting behavior. Folder sources SHALL write each PDF into the destination directory; single-PDF sources SHALL write to the requested Markdown output file path.

#### Scenario: Extract a text PDF
- **WHEN** a PDF source contains usable extractable text
- **THEN** the CLI writes its cleaned text as a Markdown file at the output location selected for the source

#### Scenario: PDF has no usable text
- **WHEN** a PDF contains no usable native text or cannot be extracted
- **THEN** the CLI reports that file as failed and does not write an empty Markdown file for it

#### Scenario: Output names collide or contain path separators
- **WHEN** provider filenames for a folder source would collide or contain characters that could address paths outside the destination directory
- **THEN** the CLI writes collision-safe Markdown filenames that remain within the destination directory

### Requirement: Create the output directory when needed
The CLI SHALL create the requested destination directory for a folder source, including missing parent directories, before writing Markdown files.

#### Scenario: Output directory does not exist
- **WHEN** the requested destination directory is absent and can be created
- **THEN** the CLI creates it and continues processing

#### Scenario: Output path cannot be created
- **WHEN** the destination path cannot be created or is not writable
- **THEN** the CLI reports the filesystem error and exits unsuccessfully

### Requirement: Continue processing after an individual PDF failure
The CLI SHALL report failures per file, continue processing other listed PDFs, and exit unsuccessfully if any file fails.

#### Scenario: One PDF fails among several
- **WHEN** a listed PDF fails to download or extract while other PDFs remain
- **THEN** the CLI reports the failed filename and reason, processes the remaining PDFs, and returns a failure exit status

#### Scenario: All listed PDFs process successfully
- **WHEN** every listed PDF downloads and extracts successfully
- **THEN** the CLI reports successful completion and exits successfully

### Requirement: Protect provider downloads
The CLI SHALL use the existing safe download policy for provider files, requiring HTTPS and public destination addresses and validating each redirect destination before connecting. It SHALL return redirects from each HTTP request to the validation loop rather than following them automatically.

#### Scenario: Provider returns a private download destination
- **WHEN** a PDF download URL or redirect resolves to a private or otherwise non-public address
- **THEN** the CLI rejects that download and reports a per-file failure without connecting to that address

#### Scenario: Provider redirects to an allowed public CDN
- **WHEN** a provider-issued HTTPS download URL redirects to another HTTPS destination that resolves to public addresses
- **THEN** the CLI validates the redirect target before connecting, then downloads the PDF from that destination
- **AND** the redirect does not fail because the previous hop's pinned dialer is still active

### Requirement: Run in a container with mounted output
The extractor container SHALL accept the same source inputs (folder link, provider PDF file link, or mounted local PDF path) and output destination (directory for folder links, Markdown file path for single-PDF sources) as the CLI and SHALL write results under mounted paths.

#### Scenario: Run the container with a mounted destination
- **WHEN** the container is given a supported folder URL, an output directory under a host-mounted path, and permissions to write there
- **THEN** it performs the export and the Markdown files are available on the host

#### Scenario: Run the container with a mounted local PDF
- **WHEN** the container is given a mounted local PDF path, a Markdown output file path under a host-mounted path, and permissions to write there
- **THEN** it extracts the PDF and the Markdown file is available on the host

#### Scenario: Container cannot write to the mounted destination
- **WHEN** the container process lacks write permission for the output destination
- **THEN** it reports the filesystem error and exits unsuccessfully

### Requirement: Accept supported provider PDF file links
The CLI SHALL accept a supported specific PDF file link from Mail Cloud or Yandex Disk as a single-PDF source and resolve exactly that PDF through provider APIs. It SHALL reject unsupported, malformed, non-PDF, or unresolved links with an actionable input error before downloading PDF bytes.

#### Scenario: Mail Cloud file link
- **WHEN** the user supplies a Mail Cloud URL of the form `https://cloud.mail.ru/public/<owner>/<token>/<filename>` naming a PDF file in a public folder
- **THEN** the CLI resolves and processes that exact PDF only

#### Scenario: Yandex Disk single-file share link
- **WHEN** the user supplies a `https://disk.yandex.ru/d/<token>` link whose provider root resource is a PDF file
- **THEN** the CLI resolves and processes that PDF

#### Scenario: Yandex Disk file viewer link
- **WHEN** the user supplies a Yandex Disk `https://disk.yandex.ru/d/<token>?path=/...pdf` link naming a PDF file in the shared folder
- **THEN** the CLI resolves and processes that exact PDF

#### Scenario: File link target is not a PDF
- **WHEN** a supported provider file link resolves to a non-PDF file, a folder, or a missing path
- **THEN** the CLI reports an actionable input error and does not download or extract a PDF

#### Scenario: File link uses unsupported or malformed URL
- **WHEN** the user supplies a URL with an unsupported host, scheme, credentials, port, query parameter, or fragment for a single-PDF link
- **THEN** the CLI reports an actionable input error and does not make provider requests

### Requirement: Accept a local PDF file path
The CLI SHALL accept a path to an existing regular local `.pdf` file as its input source and process it with the existing PDF extraction and cleanup behavior. The CLI SHALL reject missing paths, directories, non-PDF files, and files exceeding the configured size limit with an actionable error before writing Markdown.

#### Scenario: Extract a local PDF
- **WHEN** the user supplies a path to an existing regular `.pdf` file
- **THEN** the CLI reads and extracts that PDF and writes its cleaned Markdown output

#### Scenario: Local path is missing or not a PDF file
- **WHEN** the user supplies a path that does not exist, is not a regular file, or does not have a `.pdf` extension
- **THEN** the CLI reports an actionable input error and writes no Markdown file

#### Scenario: Local PDF exceeds configured size limit
- **WHEN** a local PDF file is larger than `MAX_PDF_BYTES`
- **THEN** the CLI reports a size-limit failure and writes no Markdown file

### Requirement: Select output shape from input source kind
For a folder link, the CLI SHALL treat the second positional argument as a destination directory and write one Markdown file per successful PDF there, even when the folder contains exactly one PDF. For a direct provider PDF file link or local PDF path, the CLI SHALL treat the second positional argument as the exact Markdown output file path, create missing parent directories, and write only that file.

#### Scenario: Folder link contains one PDF
- **WHEN** a supported folder link resolves to exactly one PDF and the user supplies an output directory
- **THEN** the CLI creates the output directory and writes one Markdown file inside it

#### Scenario: Folder link contains multiple PDFs
- **WHEN** a supported folder link resolves to multiple PDFs and the user supplies an output directory
- **THEN** the CLI writes one Markdown file per successful PDF inside that directory

#### Scenario: Single provider PDF link writes requested file
- **WHEN** the user supplies a supported provider PDF file link and an output file path
- **THEN** the CLI writes the extracted Markdown to that exact output file path

#### Scenario: Local PDF writes requested file
- **WHEN** the user supplies a local PDF path and an output file path
- **THEN** the CLI writes the extracted Markdown to that exact output file path

#### Scenario: Missing parent directories for single output file
- **WHEN** the parent directories of the requested single Markdown output file path do not exist and can be created
- **THEN** the CLI creates them before writing the file

#### Scenario: Single output file path cannot be written
- **WHEN** the requested Markdown output file path is an existing directory or its parent cannot be created or written
- **THEN** the CLI reports the filesystem error and exits unsuccessfully

#### Scenario: Single PDF source fails extraction
- **WHEN** extraction fails for a direct file link or local PDF
- **THEN** the CLI reports the failure, writes no Markdown file, and exits unsuccessfully

### Requirement: Build standalone extractor binaries on demand
The project SHALL provide a GitHub Actions workflow that builds the `kpapers-extract` CLI as a standalone binary for `linux/amd64`, `windows/amd64`, and `macos/arm64`. The workflow SHALL run only when manually dispatched and SHALL publish each platform's binary as a separate workflow artifact. It SHALL NOT run on pushes, tags, schedules, or pull requests, and SHALL NOT create a release.

#### Scenario: Manually dispatch the binary build
- **WHEN** a maintainer manually runs the binary build workflow
- **THEN** the workflow builds the extractor for linux amd64, windows amd64, and macos arm64 and attaches one artifact per platform to the run

#### Scenario: No automatic trigger
- **WHEN** a commit is pushed, a tag is created, a pull request is opened, or a schedule elapses
- **THEN** the binary build workflow does not run

#### Scenario: One platform fails
- **WHEN** the build for one platform fails
- **THEN** the remaining platforms still build and upload their artifacts

### Requirement: Render vector-graphic regions in-process
The extractor SHALL rasterize vector-graphic regions with the PDF renderer compiled into the binary. It SHALL NOT require an external rasterizer on `PATH`, and it SHALL render these regions on every supported platform rather than skipping them when a rendering tool is absent.

#### Scenario: Extract on a host with no rendering tools
- **WHEN** a user runs a standalone binary on a host where no external PDF rasterizer is installed and passes a supported source and output path
- **THEN** extraction completes and Markdown is written with vector-graphic regions rendered

#### Scenario: Vector rendering matches across distributions
- **WHEN** the same PDF is extracted by the container image and by a standalone binary
- **THEN** vector-graphic regions are rendered by the same embedded renderer in both cases

#### Scenario: Document the rendering behavior
- **WHEN** a user reads the extractor CLI guide
- **THEN** it states that vector-graphic regions are rendered in-process and lists no external rasterizer prerequisite
