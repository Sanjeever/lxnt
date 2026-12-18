# Continuous development

[简体中文](development.zh-CN.md) · [Home](../README.md) · [Agent instructions](../AGENTS.md)

## Resume from the repository

[PROGRESS.md](../PROGRESS.md) is the single working record. Mirror it in Chinese. Keep the active milestone, pinned input, last passing step, first failure, pending CI and next command at the top. Link the test or run with the exact diagnostic. Replace stale instructions as the failure moves. Git holds the history. Each session should be able to resume with the same [maintainer prompt](../README.md#coding-agent-prompts).

## Work through the roadmap

1. Reconcile the checkout, recent CI and progress with the first unmet [acceptance check](roadmap.md#official-images). Preserve local edits. Resume the recorded reproducer or establish one using the pinned workload. Distinguish source inspection from an observed failure.
2. Identify the earliest failing step on Windows. Compare the same input on Linux. Isolate the missing behavior in a focused regression test and define the observable result that would unblock the workload.
3. Fix the general behavior in the owning layer. Refactor when the current design prevents a correct implementation. Exercise failure paths and review the diff. For execution, memory, process or isolation changes, separately check the specification and seek counterexamples beyond the tests.
4. Run focused tests and retry the original workload. Record what now succeeds and the next exact failure. When the full rerun is blocked, keep it pending. Apply the [evidence criteria](compatibility.md) separately to Linux, Windows and Docker clients.
5. Run the [Windows checks](testing.md), update affected docs and review the staged diff. Commit each verified behavior with its tests and docs in authorized maintainer work. Continue through the remaining checks and advance automatically once the milestone passes.

### When blocked

Investigate the cause and try another way to reproduce or fix it. While waiting on a specific dependency, pursue another necessary part of the same milestone. Record how it advances the acceptance check and when to retry the blocked step. Prioritize regressions and required CI failures. Defer unrelated IDE, desktop, SDK, packaging, Docker API and performance work. Measure any suspected performance blocker first.

If no work on the goal can continue, leave the reproducer, attempts, evidence and smallest missing decision or resource in the progress record. Ask for that input. Resume the blocked check as soon as it becomes available.

## Push and follow CI

These rules apply to authorized continuous maintainer work.

- Push at five unpublished commits, 15 minutes after the first unpublished commit, or a significant working feature or CI change, whichever comes first. At normal handoff push any remaining commits. Check `origin`, `main` and upstream changes before each push. Integrate compatible upstream work without rewriting published history and rerun affected checks.
- Record each pushed SHA. Check `gh run list --commit <sha>` before the next commit and at handoff. Continue work on the milestone while runs are pending. Inspect failing jobs with `gh run view <id> --log-failed` and prioritize repairs. CI covers the batch tip. Local verification covers every commit.
- For changed reference inputs, run focused tests and obtain [fresh Linux results](testing.md#linux-reference-on-github-actions) on a branch or fork before integrating the updated snapshot. Keep dependent claims pending. A Linux VM and SSH are optional research tools.
- At a phase boundary or normal handoff, confirm all applicable checks for the last relevant pushes. Check workflow path filters before concluding that no run was expected. A missing, cancelled or failed required run leaves verification open. On interruption, leave outstanding SHAs, runs and next steps in the progress record.

## Decisions and limits

Choose implementation details, dependencies and refactors autonomously within the project goals. Document consequential tradeoffs in the relevant design page. For a decision that will be hard to reverse, add a short numbered record under `docs/adr/` with options, evidence, consequences and when to revisit it. See [the first decision](adr/0001-execution-backend.md).

Keep the MIT license, product constraints and host security settings intact. Seek separate authorization for changes to those boundaries, paid services, driver installation, destructive operations or a release. A scoped review or contribution ends at its requested outcome.
