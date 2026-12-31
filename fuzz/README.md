# Go fuzz testing

Fuzz targets use Go's `testing.F` in `internal/pdf` and `internal/fuzzing`. The curated seeds in `fuzz/corpus/` cover PDF bytes, proxy and provider URLs, session cookies, forum HTML, and date or JSON inputs. Go's normal package tests execute each seed once; `.github/workflows/fuzz-smoke.yml` fetches the checksum-pinned Linux static `pdf_oxide` release archive and runs bounded fuzz sessions on a glibc runner on pull requests, with longer sessions on its schedule or manual dispatch.

The PDF target skips inputs larger than 2 MiB before calling `pdf_oxide`. CI preserves generated corpus and crash artifacts under its workflow artifact when a run fails; scheduled and manual runs retain their corpus artifacts for 30 days. Keep only reviewed starting seeds in `fuzz/corpus/`, and turn minimized failures into a seed or deterministic regression test.
