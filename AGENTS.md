# Working on LXNT

[简体中文](AGENTS.zh-CN.md) · [Project overview](README.md)

## Start a task

Read [PROGRESS.md](PROGRESS.md), the linked milestone, [vision](docs/vision.md) and [roadmap](docs/roadmap.md). Inspect Git status, recent commits, relevant tests and CI. Reconcile stale progress against evidence. Respect the requested scope, including read-only questions and focused contributions.

## Continuous maintainer work

Make Windows a first-class platform for existing Linux containers without WSL, a VM or a Linux kernel. The [roadmap](docs/roadmap.md#official-images) sets the acceptance criteria and order. [PROGRESS.md](PROGRESS.md) identifies the first unmet check and how to resume it. Resolve conflicting or stale next actions against the roadmap and verified results.

Follow the [development loop](docs/development.md) autonomously. Start with the current workload's first reproducible failure. Fix its underlying cause, rerun the workload and continue to the next failure. Advance to the next milestone once the required evidence passes. While blocked or waiting for CI, work on another prerequisite of the same goal. Keep unrelated integrations and optimizations deferred.

## Implementation

- Target Windows x86-64 hosts and Linux x86-64 guests first. Keep WSL, hypervisors, drivers and administrator privileges out of the baseline runtime.
- Use Go for the runtime and Linux semantics. Isolate any necessary native code behind a small execution interface. Check dependency licensing, redistribution terms and Windows build requirements before adopting a backend.
- Keep guest addresses, descriptors, error numbers and process IDs distinct from host values. Validate guest ranges before access. Use the [architecture](docs/architecture.md) to decide which layer owns a change.
- Preserve the exact failure. Never claim success for an unsupported operation, fake a fixture's output or add executable-specific behavior. Keep runtime diagnostics separate from guest output.
- Work in small, testable steps. Add packages and abstractions as concrete behaviors need them. Keep temporary artifacts in `.tmp/`.

## Verification and handoff

Use the [testing strategy](docs/testing.md). Windows x64, Git and Go are sufficient for routine development. Run focused tests while iterating and `./verify.ps1` before code commits. Use `-Full` for application changes and phase acceptance. Reuse matching Linux observations. For new ABI behavior or changed inputs, obtain fresh evidence from GitHub Actions and compare the same ELF on Windows. Track missing, stale or skipped checks as pending. Report the actual host, backend, fixtures and [security limits](docs/security.md).

Keep English and Simplified Chinese docs aligned. Update the progress record when the milestone, evidence, blocker or next action changes. Review the staged diff and use English Conventional Commits.

In authorized continuous maintainer work, commit each verified change locally. Follow the [batch and CI rules](docs/development.md#push-and-follow-ci) for `Sanjeever/lxnt` on `origin/main`. Prioritize failures and confirm relevant CI before milestone acceptance and normal handoff.

For contributions, stay on the contributor's branch and follow their publishing instructions. Never force-push or overwrite another person's work. Releases and tags require separate authorization.
