# Working on LXNT

[简体中文](AGENTS.zh-CN.md) · [Project overview](README.md)

## Start a task

Read the [Phase 0 plan](docs/phase-0.md), inspect the current tree and Git status, and identify the first unverified behavior in scope. If the user asks to start Phase 0, begin with the Linux reference fixture. A fresh checkout currently has no build system.

## Implementation

- Target Windows x86-64 hosts and Linux x86-64 guests first. Keep WSL, hypervisors, drivers and administrator privileges out of the baseline runtime.
- Use Go for the runtime and Linux semantics. Isolate any necessary native code behind a small execution interface. Check dependency licensing, redistribution terms and Windows build requirements before adopting a backend.
- Keep guest addresses, descriptors, error numbers and process IDs distinct from host values. Validate guest ranges before access. Use the [architecture](docs/architecture.md) to decide which layer owns a change.
- Preserve the exact failure. Never claim success for an unsupported operation, fake a fixture's output or add executable-specific behavior. Keep runtime diagnostics separate from guest output.
- Work in small, testable steps. Add packages and abstractions as concrete behaviors need them. Keep temporary artifacts in `.tmp/`.

## Verification and handoff

Use the [testing strategy](docs/testing.md). For ABI changes, capture the Linux result and compare the same ELF on Windows. Report which host, backend and fixtures actually ran, and which checks remain pending. Keep [security limits](docs/security.md) explicit.

Update English and Simplified Chinese docs together when behavior changes. Use English Conventional Commits when commits are requested. In the handoff, identify the next unverified behavior and any concrete blocker.
