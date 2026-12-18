# Continuous development

[简体中文](development.zh-CN.md) · [Home](../README.md) · [Agent instructions](../AGENTS.md)

## Resume from the repository

[PROGRESS.md](../PROGRESS.md) is the single working record. Its Chinese translation mirrors the same facts. Keep the current objective, verified results, pending checks, blockers and next actions short. Link the relevant test, commit or CI run. Git holds the history. A new session should be able to start without a chat transcript or issue tracker.

## Work through the roadmap

1. Reconcile the record with the checkout and recent CI. Preserve local edits. Choose the smallest behavior that resolves an important uncertainty or unlocks the next workload.
2. Define an observable result. For an uncertain ABI behavior, reproduce it on Linux. For a design choice, compare plausible options under the same constraints. For a performance change, take a baseline first.
3. Implement the change, exercise failure paths and inspect the diff. For execution, memory, process or isolation changes, make a separate review pass against the specification and seek counterexamples beyond the implementation's own tests.
4. Update tests and affected docs. Record evidence and any remaining gaps. A passing Linux fixture alone leaves Windows verification pending.
5. Use the [Windows checks](testing.md) and review the staged diff. In authorized maintainer work, commit each independently verified behavior locally. Keep the tests and documentation for a behavior together. Contributors use their own branch and publish only as authorized.
6. After a phase passes, update the working record and start the next phase without waiting for routine approval. When interrupted, leave a reproducible next step. If blocked, report what failed, the evidence and the smallest decision or resource needed.

## Push and follow CI

These rules apply to authorized continuous maintainer work.

- Push at five unpublished commits, 15 minutes after the first unpublished commit, or a significant working feature or CI change, whichever comes first. At normal handoff push any remaining commits. Check `origin`, `main` and upstream changes before each push. Integrate compatible upstream work without rewriting published history and rerun affected checks.
- Record each pushed SHA. Check `gh run list --commit <sha>` before the next commit and at handoff. Continue independent work while runs are pending. Inspect failing jobs with `gh run view <id> --log-failed` and prioritize repairs. CI covers the batch tip. Local verification covers every commit.
- For changed reference inputs, run focused tests and obtain [fresh Linux results](testing.md#linux-reference-on-github-actions) on a branch or fork before integrating the updated snapshot. Keep dependent claims pending. A Linux VM and SSH are optional research tools.
- At a phase boundary or normal handoff, confirm all applicable checks for the last relevant pushes. Check workflow path filters before concluding that no run was expected. A missing, cancelled or failed required run leaves verification open. On interruption, leave outstanding SHAs, runs and next steps in the progress record.

## Decisions and limits

Choose implementation details, dependencies and refactors autonomously within the project goals. Document consequential tradeoffs in the relevant design page. For a decision that will be hard to reverse, add a short numbered record under `docs/adr/` with options, evidence, consequences and when to revisit it. See [the first decision](adr/0001-execution-backend.md).

Keep the MIT license, product constraints and host security settings intact. Seek separate authorization for changes to those boundaries, paid services, driver installation, destructive operations or a release. A scoped review or contribution ends at its requested outcome.
