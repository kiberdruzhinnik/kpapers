# Design

## Context

See proposal.md for the motivation and scope. The existing `scripts/check-rust.sh` runs formatting checks, Clippy, and tests for both the application and fuzz crate. The requested pre-push path must stay separate so it can format and lint only the application crate.

## Goals / Non-Goals

**Goals:**

- Make the pre-push hook run application formatting before Clippy.
- Return a failing hook status if Clippy fails, which prevents Git from pushing.
- Provide a documented, per-clone way to enable the tracked hook.

**Non-Goals:**

- Run fuzz crate checks, Rust tests, or other project suites from the hook.
- Change the existing CI validation sequence.
- Configure Git hooks globally or install them without the developer opting in.

## Decisions

- Add a dedicated script for the local pre-push checks rather than changing `scripts/check-rust.sh`. The CI script remains the full validation entry point; the local script runs `cargo fmt --all` followed by `cargo clippy --all-targets --locked -- -D warnings` from the repository root.
- Add a tracked `.githooks/pre-push` hook that invokes the dedicated script. A nonzero Clippy result propagates to Git and blocks the push; formatting runs first and may update files in the working tree.
- Document `git config core.hooksPath .githooks` as the opt-in setup command. Git hook files are not activated by clone, and a repository-local config setting avoids changing a developer's global Git setup.

## Risks / Trade-offs

- [The first Clippy run may be slow while dependencies compile] → Subsequent runs reuse Cargo's normal build cache.
- [Formatting can modify files during a push attempt] → The hook formats before linting; developers can review the resulting working-tree diff and retry after Clippy passes.
- [A clone without the setup command will not run the hook] → Document the command next to the local Rust check instructions.
