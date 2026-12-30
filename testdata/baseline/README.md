# Rust baseline verification

Baseline source commit: `e5db18fc39a275adae7086ad6836e1388df03d8f`.

Verification was performed by GitHub Actions for PR #83 on 2026-12-30. The
`Build and test` run [52713470198](https://github.com/kiberdruzhinnik/kpapers/actions/runs/52713470198)
passed its `Rust checks` job and ran `./scripts/check-rust.sh`; that script
ends with `cargo test --all-targets --locked`. The same run's `Browser and RSS
integration` job passed its `check-static-binary.sh` step for the API and
extractor binaries. The CI checkout was the PR merge tree that became the
baseline commit above.

The Actions runner resolved the stable Rust toolchain to `rustc 1.101.0`
(`4fe83d837`, dated 2026-12-22). The workflow did not print the exact Cargo
version. No local test result is used as baseline evidence.

`scripts/capture-baseline.sh` runs in GitHub Actions to generate the exact HTTP
response corpus, Rust URL/proxy/auth ground-truth vectors, and a SQLx-migrated
SQLite fixture. The workflow uploads those generated fixtures as the
`rust-http-baseline` artifact. The same script checks the PDF snapshot coverage,
fixture contents, and the locked `pdf_oxide` 0.3.81 crate archive checksum.
The recorded fixtures were generated and uploaded by [GitHub Actions run
52732098860](https://github.com/kiberdruzhinnik/kpapers/actions/runs/52732098860);
its Rust checks, capture validation, checksum check, and artifact upload passed.
