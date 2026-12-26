# pdf_oxide vendor inventory

Comparison base is the published crates.io package for 0.3.78. The candidate base is the published 0.3.81 package, SHA-256 `0a0648796be9de4ed84b54edac9377b97320562607951778a5aeaff0de2d320a`.

| Local delta | Origin | Verification |
| --- | --- | --- |
| Decode ToUnicode destination chunks without indexing through UTF-8 characters | Initial vendor import (`d932bd2a`) | `malformed_tounicode_cmap_does_not_panic` checks graceful rejection |
| Compare the object keyword prefix as bytes | `87de1019` | `malformed_pdf_with_utf8_object_header_does_not_panic` checks the app entry point |
| Prefer the general content parser when extracting images and keep the specialized parser as a fallback | `6f9630b5` | PDF image fixture tests plus a focused fixture for an image operator adjacent to a text operator |
| Treat narrowly stroked fill-and-stroke glyphs as bold | `2c130d2f` | The PDF bold formatting fixture and the vendor stroke ratio unit test |
| Omit bench targets and declare the cargo-machete ignore list | `539b5e0f` | Inspect Cargo metadata and run the repository dependency quality gate |
| Omit packaging metadata, vendor lockfile, README, notices, benches, and headers from the source snapshot | Initial vendor import | Compare the file inventory against the package and verify the root lockfile and vendored manifest build together |

The manifest also has a whitespace-only difference after the package version.

## Locked baseline

Rust 1.93.1 on Linux with DejaVu Sans as the default font (`fc-match`).
Ran `cargo test --locked --lib --test pdf_bold_formatting --test pdf_page_leaks --test pdf_image_examples --test extraction_golden --no-fail-fast` with debug symbols and incremental compilation disabled.
All 225 library tests, four PDF fixture tests, and two extraction golden tests passed.

## 0.3.81 compatibility trial

A temporary build with the synthetic bold and image parser changes replayed, plus the vendor manifest adjustments, resolved 0.3.81 through the path override. The trial used only the dependency changes needed to resolve the new crate.

The trial passed 224 of 225 library tests and one of four PDF fixture tests. Remaining failures cover malformed ToUnicode rejection, bold italic quotation formatting, Russian List Markdown, and raw page text for the misplaced promotion fixture. The extraction golden comparison reported 20 mismatches spanning six PDFs. These include changes to plain text and first-page text beyond the original patch sites. The baseline passed those same checks with the existing fixtures.

The trial remains isolated. Preserving the baseline requires identifying and restoring the affected extraction behavior before the full dependency refresh can pass the regression gate.

## Dependency refresh with pdf_oxide 0.3.78

The unrestricted compatible lockfile refresh changed the bytes of an inline JPEG in the Crimean Bridge HTML and Markdown fixtures. Isolating zune-jpeg 0.5.15 on the same graph restored both image examples and the extraction corpus. The manifest now explicitly keeps that decoder version for output compatibility. Cargo's verbose update dry run found zero further compatible updates. The full locked suite on 0.3.78 passed 272 checks with that constraint.

## Compatibility findings for 0.3.81

- Indirect arrays of page references caused the earlier reader to fall back to object order in encrypted fixtures. The compatibility trial restores that ordering for encrypted flat trees with indirect arrays. The page leak fixture passes.
- The old reader recovered explicitly unmapped glyphs using an embedded TrueType cmap from another subset in the same family. Restoring this fallback on Identity fonts without their own usable cmap recovers the previously extracted digits.
- Keeping span boundaries in text line word grouping restores the bold italic quotation test.
- The malformed ToUnicode fixture also has an invalid page tree root. The newer parser drops the malformed dictionary entry during recovery. Validating the root /Kids entry before extraction restores rejection. All 225 library tests passed with that change.
- Porting the old split decimal reconstruction restores the Russian List first page golden. The remaining differences in this fixture are still under test.

The workspace lock refresh also leaves argon2, base64, generic-array, hmac, libwebp-sys, matchit, rand, reqwest, sha2, and sqlx on their Cargo-compatible version lines. Cargo reports that the newer sqlx line also requires Rust 1.94.0. Repeat the dry run after updating the vendored parser because that change will alter the graph.

Restoring the older horizontal advance calculation for all sheared spans increased the candidate from three golden file differences to nine. It collapsed ordinary word boundaries in two unrelated PDFs, so the experiment was reverted in staging. The better candidate still differs from the Russian List expectations in the extracted text, HTML, and Markdown. The remaining differences include whitespace and the literal order of characters in a URL fragment.

## Russian List source comparison

The PDF's linked Yahoo article has an embedded URI whose path ends in `proposal-0055-161418750.html`. The 0.3.78 golden interleaves the extension letters with the final digits. The staged 0.3.81 output preserves the order of those digits and letters, although both extractors introduce gaps in the displayed link text. Poppler's layout extraction independently preserves the digit and extension order and includes the space before the bracket in the quotation. The current golden requirements still treat these differences as mismatches.

The staged vendor delta applies cleanly to the pristine 0.3.81 package. The refreshed candidate lockfile resolves the path override at 0.3.81, and Cargo reports zero further updates under its current constraints.

## Updating the vendored crate

1. Download the published crates.io package and verify its checksum against the registry. For 0.3.81 the expected SHA-256 is recorded above.
2. Unpack the package, then run `patch -p1 < /path/to/pdf-oxide-0.3.81.patch` from its root. The patch applies the manifest adjustments, document compatibility changes, text extraction changes, and a whitespace cleanup in that order. On newer releases, rebase the hunks and record any upstream replacements.
3. Copy the patched package to `vendor/pdf_oxide`, omitting its independent lockfile, generated package metadata, original manifest, and benches. Keep the build script, source, and license materials.
4. Update both application and fuzz manifests and lockfiles. Check the path override with `cargo tree --locked -i pdf_oxide`, run the corpus and full locked suite, and check both lockfiles for further compatible updates.

The 0.3.81 parser no longer uses the UTF-8 object header helper that the local patch fixed, and the malformed UTF-8 fixture still passes. The updated parser's CMap tokenizer handles invalid digits without slicing through UTF-8 code points. The application additionally rejects an invalid page tree root before extraction, preserving the malformed ToUnicode fixture's rejection behavior.

## Approved Russian List corrections

The extracted Yahoo URL now matches the PDF annotation. The repair requires adjacent lines, matching link rectangles, and a close match between the printed text and the URL. It preserves adjacent prose and emits only visible URL text. The three Russian List expectations and the manual Markdown example capture the reviewed text and spacing differences.

The chart still measures 1033 × 458 and remains between its introduction and legend. The 0.3.81 raster differs by a mean absolute channel value of about 1.4 on a 0–255 scale. Side-by-side review confirmed that the plotted series, labels, and crop are present. Rendering the full page and cropping produced the same JPEG, so the application continues using the region API. Other fixture goldens match byte for byte.

## Final verification

The workspace resolves the patched 0.3.81 path dependency. `cargo test --locked --all-targets --no-fail-fast` passed all 272 tests, including the approved Russian List output, chart placement, bold emphasis, malformed PDF handling, the complete extraction golden corpus, and cache reprocessing with last-success retention. The extraction pipeline revision is 55. Application and fuzz Clippy checks passed.

The managed Docker build uses the current stable Rust image, which selected `proc-macro2` 1.0.109 while the earlier lockfiles had been resolved on Rust 1.93.1. Both lockfiles were refreshed with Rust 1.100.1, the CI/Docker stable toolchain at verification time. The freshness gate reported zero further compatible updates for the app and fuzz manifests, and `scripts/check-rust.sh` passed on Rust 1.100.1 with all 272 tests passing.
