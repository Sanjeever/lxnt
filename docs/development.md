# Continuous development

[简体中文](development.zh-CN.md) · [Home](../README.md) · [Agent instructions](../AGENTS.md)

## Resume from the repository

[PROGRESS.md](../PROGRESS.md) is the single working record. Its Chinese translation mirrors the same facts. Keep the current objective, verified results, pending checks, blockers and next actions short. Link the relevant test, commit or CI run. Git holds the history. A new session should be able to start without a chat transcript or issue tracker.

## Work through the roadmap

1. Reconcile the record with the checkout and recent CI. Preserve local edits. Choose the smallest behavior that resolves an important uncertainty or unlocks the next workload.
2. Define an observable result. For an uncertain ABI behavior, reproduce it on Linux. For a design choice, compare plausible options under the same constraints. For a performance change, take a baseline first.
3. Implement the change, exercise failure paths and inspect the diff. For execution, memory, process or isolation changes, make a separate review pass against the specification and seek counterexamples beyond the implementation's own tests.
4. Update tests and affected docs. Record evidence and any remaining gaps. A passing Linux fixture alone leaves Windows verification pending.
5. In authorized maintainer work, commit a coherent change and push `main` to the canonical repository. Check for remote changes first. Integrate compatible upstream changes without rewriting published history and rerun affected checks. Follow the matching CI run when a workflow is triggered.
6. After a phase passes, update the working record and start the next phase without waiting for routine approval. When interrupted, leave a reproducible next step. If blocked, report what failed, the evidence and the smallest decision or resource needed.

## Decisions and limits

Choose implementation details, dependencies and refactors autonomously within the project goals. Document consequential tradeoffs in the relevant design page. For a decision that will be hard to reverse, add a short numbered record under `docs/adr/` with options, evidence, consequences and when to revisit it. See [the first decision](adr/0001-execution-backend.md).

Keep the MIT license, product constraints and host security settings intact. Seek separate authorization for changes to those boundaries, paid services, driver installation, destructive operations or a release. A scoped review or contribution ends at its requested outcome.
