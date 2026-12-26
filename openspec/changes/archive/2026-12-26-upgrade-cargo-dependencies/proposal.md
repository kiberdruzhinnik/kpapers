# Proposal

## Why

The application currently compiles against a locally vendored `pdf_oxide` 0.3.78 even though upstream 0.3.81 is available. Refreshing the vendored crate from upstream brings in upstream fixes while preserving local PDF extraction behavior. The dependency lockfile should also be current when the project is compiled.

## What Changes

- Upgrade the vendored `pdf_oxide` to an upstream release starting with 0.3.81, carry forward local patches, and document how to repeat the upgrade for subsequent releases.
- Bring all Cargo packages to the newest versions compatible with the project constraints and Rust toolchain before compilation, and record the resolved versions in `Cargo.lock`.
- Preserve PDF extraction behavior covered by the existing regression corpus, including behavior supplied by local vendored patches.

## Capabilities

### New Capabilities

- `dependency-management`: Keep Cargo package versions current and locked for compilation.

### Modified Capabilities

None.

## Impact

Cargo dependency declarations and `Cargo.lock`; the vendored `vendor/pdf_oxide` tree; PDF extraction regression coverage. No application API change is intended.
