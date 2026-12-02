# Tasks

## 1. Add the local Rust pre-push check

- [x] 1.1 Add a repository-root-aware script that runs `cargo fmt --all` and then `cargo clippy --all-targets --locked -- -D warnings` for the main crate only; verify the script runs both commands in order and does not invoke tests or fuzz checks.
- [x] 1.2 Add a tracked `.githooks/pre-push` hook that invokes the local check script and propagates its exit status; verify a simulated Clippy failure causes the hook to return nonzero.
- [x] 1.3 Document how to enable the hook with `git config core.hooksPath .githooks` and what the hook runs; verify the command and scope in the docs match the script.

## 2. Verify hook behavior

- [x] 2.1 Run the local check script and verify formatting is applied before Clippy, with no fuzz or test commands executed.
- [x] 2.2 Verify Git blocks a push when Clippy fails and allows it when the checks pass, using a local test remote or equivalent controlled setup.
