# Tasks

## 1. Baseline and patch inventory

- [x] 1.1 Run the existing PDF unit, integration, and golden fixture checks on the current locked build. Record the toolchain, fonts, commands, and results for comparison.
- [x] 1.2 Diff the current vendor tree against the pristine 0.3.78 package and reconcile the diff with Git history. Record every local change, its purpose, and the check that protects it.

## 2. Upgrade pdf_oxide and preserve behavior

- [x] 2.1 Refresh the vendor tree from upstream 0.3.81 and update the manifest. Record the upstream checksum and verify with `cargo tree -i pdf_oxide` that the patched vendor copy resolves at the intended version.
- [x] 2.2 Replay the local changes, including synthetic bold, image extraction fallback, UTF-8 object header handling, and any other deltas from the inventory. Document the replay order for future releases and verify each patch with its focused regression check. Record equivalent upstream behavior and passing evidence for any obsolete hunk.
- [x] 2.3 Run the PDF regression set with only the dependency changes required by the crate upgrade. Isolate raw glyph, span, and word differences before changing publication formatting. Resolve differences in bold styling, image output, page extraction, malformed ToUnicode rejection, and any additional failures against the captured baseline.

## 3. Refresh all compatible dependencies

- [x] 3.1 Run `cargo update` across the dependency graph with the stable Rust toolchain used by CI and Docker. Record the resolution in both lockfiles and confirm with the pre-build freshness gate that zero further compatible updates are pending. Document any packages held back by constraints.
- [x] 3.2 Rerun the PDF regression set with the refreshed lockfile and compare it with the crate-only upgrade. Fix any new differences and verify existing fixture expectations still pass.

- [x] 3.3 Gate managed builds on Cargo lockfile freshness. Verify both current manifests with the CI/Docker toolchain and confirm a temporary stale lockfile fails without being modified.

## 4. Acceptance

- [x] 4.1 Run `cargo test --locked` and the complete golden fixture comparison on the final lockfile. Record zero failures and zero unexplained output differences. Resolve every regression before marking this task complete.
- [x] 4.2 Verify that cached PDF extraction follows the existing revision policy. If a revision bump is needed, check that stale entries are reprocessed and that refresh failures retain the last successful extraction.
