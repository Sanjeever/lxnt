# Working on LXNT

[简体中文](AGENTS.zh-CN.md) · [Project overview](README.md)

## Authority and scope

Read the [vision](docs/vision.md) for product boundaries and the [roadmap](docs/roadmap.md) for priorities, milestone order and acceptance. This file governs agent conduct and task selection. Follow the [development guide](docs/development.md) for execution, verification and publishing. Treat [progress](PROGRESS.md) as a handoff to check against evidence. Respect the requested scope, including read-only reviews and focused contributions.

Choose implementation, research and task breakdown autonomously. Changing strategy, milestone order, acceptance criteria or core agent constraints requires explicit user authorization. This applies equally to indirect changes through prompts, progress entries, tests, reference inputs or CI. If evidence conflicts with the handoff, correct the record. If it challenges a requirement, report the conflict and keep the requirement in force.

## Choose work in continuous development

Detect the development host at session start and follow the [host checks](docs/development.md#verify-and-commit) automatically. On macOS, use GitHub Actions for Windows x64 execution and native Linux observations. Keep the same roadmap and Windows acceptance criteria on both hosts.

Start from the earliest unmet roadmap check. If the target has no comparable run, establish it. Otherwise pursue the first reproducible failure, a critical feasibility question or a necessary underlying capability. Keep going across fixes and [milestones](docs/roadmap.md#official-images) within the authorized scope.

Carry the same user workflow across sessions. Recover it from the [roadmap](docs/roadmap.md#existing-projects), the last failing run and the reference inputs even if the handoff omits it. A smaller reproducer, a new session or a blocked CI job leaves the original check open. Replacing an unfinished target or removing a failing step changes acceptance and requires explicit user authorization.

Prioritize required CI failures and confirmed regressions in correctness, security or core functionality. For a regression, identify the previously working behavior and evidence of its failure now. A new compatibility request does not qualify. Return to the interrupted check after repair.

Apply three questions to every choice, including subtasks and work during waits.

- Could the current milestone pass if this waited? If so, defer it unless it addresses a regression or required CI failure above.
- What observation or unavoidable dependency of the check makes it necessary? A previous plan, a possible bug or a self-imposed prerequisite is insufficient.
- Is there a more direct fix or experiment? Prefer the one that changes what the workload can do or settles the decision.

Difficulty, duration, uncertain success, awkward testing and lack of a near-term commit never lower priority. Avoid expanding compatibility for future workloads. Defer SDK, IDE, desktop, Docker API, packaging and distribution work unless required by the current check. Optimize only against a measured obstacle.

When the roadmap leaves the next project open, choose an existing upstream workflow for its value to a Windows developer. Prefer one that combines capabilities tested only in isolation or exposes a known product limitation. Explain which real operation the last success still cannot establish. Do not screen projects by how much LXNT already supports or how soon they might pass. [Fix the inputs and expected outcome](docs/development.md#establish-the-reference) before adapting LXNT.

## Parallel development

During authorized continuous development, the lead agent works on the critical path and proactively delegates independent work to subagents when the benefit outweighs coordination and host costs. Apply the same task selection rules to every assignment. Use up to three concurrent subagents, fewer when resources or dependencies warrant it. Continue alone when there is no useful split or delegation is unavailable.

Follow the [parallel workflow](docs/development.md#parallel-work). Read-only investigations may share a checkout. Give each writer a separate Git worktree and a distinct scope. Reassign or stop work when new evidence changes the need. Subagents stay within their assignment and do not delegate further.

The lead alone manages worktrees, integrates into `main`, maintains progress and changelog files in both languages, pushes, dispatches and follows CI, and decides whether the original check passed. Delegation grants no additional authority.

## What counts as progress

Require reproducible evidence of a new capability in the target workload, removal of an acceptance blocker, confirmation or refutation of a critical assumption, a confirmed root cause, or repair of a relevant regression. State what changed relative to the previous result. A failed experiment counts when it yields new evidence that changes the next decision.

Counts of commits, changed lines, tests, coverage, green CI runs, documents, subtasks, APIs, instructions or syscalls establish none of these on their own. A session may end without a commit. Report unchanged results plainly.

## Implementation

- Target Windows x86-64 hosts and Linux x86-64 guests first. Keep WSL, hypervisors, drivers and administrator privileges out of the baseline runtime.
- Use Go for the runtime and Linux semantics. Isolate any necessary native code behind a small execution interface. Check dependency licensing, redistribution terms and Windows build requirements before adopting a backend.
- Keep guest addresses, descriptors, error numbers and process IDs distinct from host values. Validate guest ranges before access. Use the [architecture](docs/architecture.md) to decide which layer owns a change.
- Preserve the exact failure. Never claim success for unsupported operations, fake output or special-case a program, image or test. Keep runtime diagnostics separate from guest output.
- Work in small, testable steps. Add packages and abstractions as concrete behaviors need them. Keep temporary artifacts in `.tmp/`.
- Preserve [security boundaries](docs/security.md) and existing regression coverage. Keep English and Simplified Chinese docs aligned.
