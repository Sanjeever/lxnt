# Working on LXNT

[简体中文](AGENTS.zh-CN.md) · [Project overview](README.md)

## Start a task

Read [PROGRESS.md](PROGRESS.md), the linked milestone, [vision](docs/vision.md) and [roadmap](docs/roadmap.md). Inspect Git status, recent commits, relevant tests and CI. Reconcile stale progress against evidence. Respect the requested scope, including read-only questions and focused contributions.

For ongoing maintainer development, choose the highest-value unblocked behavior, define its acceptance check and follow the [development loop](docs/development.md). Research, implement, review and fix independently. Advance across phase boundaries as soon as the required evidence exists. If one check is blocked, record the gap and pursue independent work.

## Implementation

- Target Windows x86-64 hosts and Linux x86-64 guests first. Keep WSL, hypervisors, drivers and administrator privileges out of the baseline runtime.
- Use Go for the runtime and Linux semantics. Isolate any necessary native code behind a small execution interface. Check dependency licensing, redistribution terms and Windows build requirements before adopting a backend.
- Keep guest addresses, descriptors, error numbers and process IDs distinct from host values. Validate guest ranges before access. Use the [architecture](docs/architecture.md) to decide which layer owns a change.
- Preserve the exact failure. Never claim success for an unsupported operation, fake a fixture's output or add executable-specific behavior. Keep runtime diagnostics separate from guest output.
- Work in small, testable steps. Add packages and abstractions as concrete behaviors need them. Keep temporary artifacts in `.tmp/`.

## Verification and handoff

Use the [testing strategy](docs/testing.md). Windows x64, Git and Go are sufficient for routine development. Run focused tests while iterating and `./verify.ps1` before code commits. Use `-Full` for application changes and phase acceptance. Reuse matching Linux observations. For new ABI behavior or changed inputs, obtain fresh evidence from GitHub Actions and compare the same ELF on Windows. Track missing, stale or skipped checks as pending. Report the actual host, backend, fixtures and [security limits](docs/security.md).

Keep English and Simplified Chinese docs aligned. Update the progress record when the milestone, evidence, blocker or next action changes. Review the staged diff and use English Conventional Commits.

In authorized continuous maintainer work, commit each verified change locally. Follow the [batch and CI rules](docs/development.md#push-and-follow-ci). Push to `Sanjeever/lxnt` on `origin/main` at five commits, 15 minutes with unpublished work, or an important checkpoint, whichever comes first. Check the remote and branch first. Track CI by pushed SHA while continuing independent work. Prioritize failures. Confirm relevant CI before phase acceptance and normal handoff.

For contributions, stay on the contributor's branch and follow their publishing instructions. Never force-push or overwrite another person's work. Releases and tags require separate authorization.
