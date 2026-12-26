# Design

## Context

The application resolves a patched pdf_oxide 0.3.78 through a Cargo path override. The stock 0.3.81 trial with updated dependencies failed four PDF integration tests and one PDF unit test. Failures covered synthetic bold, image fixture output, page extraction, and malformed ToUnicode handling. The Russian List fixture reached its Markdown comparison after passing the chart placement and size assertions. The malformed UTF-8 object header regression passed.

## Goals / Non-Goals

- Upgrade the vendored crate from an identifiable upstream release and retain the behavior of every local patch.
- Keep Cargo dependencies current within the supported toolchain and manifest constraints.
- Require zero regressions against the existing PDF corpus and the application test suite. Preserve the existing publication rules and expected fixture outputs.

## Decisions

### Refresh the vendor tree from upstream and replay local changes

Use the published crate as the base and retain the Cargo path override. Start with 0.3.81 and repeat the same process for subsequent releases. Record the upstream version and package checksum and keep the local delta reviewable as a patch series with a replay order and regression references. Compare the current vendor snapshot against pristine upstream 0.3.78 so the inventory includes changes introduced in the original import and manifest adjustments as well as later commits.

Port synthetic bold handling, the image parser fallback, and the UTF-8 object header fix to the corresponding paths in the new release. If upstream has replaced a patched path, document how the replacement preserves the behavior and verify it with a focused regression before retiring the obsolete hunk. Keep the fix local wherever upstream behavior still differs.

### Restore extraction behavior through targeted compatibility patches

The first patch replay left 20 golden mismatches across six PDFs. Treat changes in raw extraction as separate from changes in publication formatting. Compare the baseline and candidate at the page, span, word, and final output boundaries to find where each difference begins.

Start with font decoding. On the Old Money FAQ fixture, 0.3.81 returns a replacement character where 0.3.78 extracts the second digit of the reading duration at the same coordinates. Disabling prefix span deduplication did not restore the digit. Preserve distinct source glyphs through decoding and layout. Compare corresponding content pages by their content or object identity because 0.3.81 enumerates the leading advertisement before the first article page in this fixture while 0.3.78 starts with the article. Compare word segmentation, page order, and image positions after text is stable. Keep malformed ToUnicode rejection and synthetic bold covered by their focused tests. Record each compatibility patch, what upstream behavior it changes, and the fixture that demonstrates the need. Keep byte comparisons and existing assertions for the corpus. The approved Russian List correction may update its expected text, HTML, and Markdown after checking the visible spacing against the source and the wrapped URL against its embedded target. Preserve the other fixture expectations. The Russian List chart keeps its content, dimensions, and inline placement. The upgraded renderer changes its JPEG bytes, and the reviewed fixture captures the new rasterization.

### Separate the crate upgrade from the full dependency refresh

Compare the current branch, the patched crate upgrade with only resolution changes required by that crate, and the patched crate with the full compatible Cargo update. Run comparisons with the same Rust toolchain, fonts, and fixtures. This sequence helps distinguish PDF parser changes from changes in shared dependencies such as renderers and image codecs. Check the final lockfile for remaining compatible updates before compiling with it.

### Check dependency freshness before managed builds

The Rust checks verify both manifests before compilation. The extractor release workflow and Docker compile steps verify the application manifest. The gate uses `cargo update --locked` to consult the registry and fail when Cargo would change the lockfile. Run the gate with the same stable Rust toolchain used to compile: CI uses the stable toolchain and Docker uses `rust:1-bookworm`. If that toolchain finds a newer compatible resolution, update both lockfiles with it, rerun the regression suite, and verify freshness before compiling. Dependency refresh remains an explicit `cargo update` followed by review of the diff. For direct local builds, run `./scripts/check-cargo-freshness.sh` before invoking Cargo.

### Gate completion on the baseline

Run the PDF unit tests, integration tests, golden extraction comparisons, and full application suite on the final locked graph. Compare text, HTML, Markdown, page order, image placement and rendering, and malformed input behavior. Use the existing goldens and assertions, with the approved Russian List corrections, as the acceptance baseline. Add focused coverage for any local patch whose behavior is not already isolated by a regression test. Trace and fix every candidate mismatch before declaring the upgrade complete.

## Risks / Trade-offs

- Upstream parser and layout changes can alter output even after patches are replayed. Use the failing fixtures from the stock trial to drive targeted fixes.
- Dependency updates can alter image bytes or rendering. Compare results at each upgrade stage and fix differences against the baseline.
- A newer release may require a newer Rust toolchain. Record the supported toolchain and resolve compatible versions before compiling.

## Migration Plan

Land the vendor refresh, patch series, manifest, and lockfile together after the validation gate passes. Evaluate cache behavior and bump the extraction pipeline revision if the upgrade changes how previously cached documents should be processed. Revert the upgrade as a unit if it causes a production regression, restoring the vendor tree, manifest, lockfile, and cache revision policy together.
