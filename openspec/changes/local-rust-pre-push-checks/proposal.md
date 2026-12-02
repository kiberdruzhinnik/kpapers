# Proposal

## Why

Rust formatting and Clippy failures are currently discovered in GitHub Actions after changes have been pushed. Catching them locally before a push shortens feedback and avoids spending CI time on issues that can be fixed automatically or corrected immediately.

## What Changes

- Add an enabled local pre-push check that formats the main Rust crate automatically, runs Clippy for that crate, and blocks the push when Clippy reports warnings.
- Keep the check limited to the main crate: do not run fuzz checks or tests.
- Document how developers enable the local Git hook.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

None. This is a local development tooling change and does not change product behavior.

## Impact

The Rust validation scripts, a tracked Git hook or hook installer, and local development documentation may be affected. No application API or dependency changes are expected.
