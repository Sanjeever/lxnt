# Continuous development

[简体中文](development.zh-CN.md) · [Home](../README.md) · [Agent instructions](../AGENTS.md)

## Resume from the repository

Start each [maintainer session](../README.md#coding-agent-prompts) with Git status, recent diffs and relevant CI jobs. Preserve local edits. Read the [roadmap](roadmap.md#official-images), [progress](../PROGRESS.md), implementation, tests and actual run results. Check the revision, inputs and assertions behind claimed passes. Reconcile discrepancies and choose the first gap independently under [AGENTS.md](../AGENTS.md). A suite name or green badge cannot tell you which workload ran.

## Establish the reference

For a new upstream project, record the source revision, original configuration, resolved image digests, commands, user operation and expected results before the first fix. Keep these with the reproducible check and link it from [progress](../PROGRESS.md). Reuse the roadmap or an existing reference script where it already defines them. A broken Linux setup leaves the comparison pending. A Windows failure with a working Linux reference sets the target for subsequent sessions.

Check host and guest identities separately. Verify ordinary Windows execution using the LXNT process token's elevation status and effective group membership. Record the result without credentials. A runner label, account name or guest UID cannot establish host privileges. Compare the image user, entrypoint, command, environment and mounts against Linux.

## Work through the roadmap

1. Reproduce the target on Windows against the pinned Linux reference. If evidence is missing, obtain it first. Preserve the command, inputs, last passing step and first exact diagnostic or output difference. Distinguish setup failures from guest failures.
2. Reduce the failure to a focused regression test. For a critical unknown, state which observation would distinguish the alternatives and how each outcome changes the fix. Compare with Linux, isolate the cause and try another approach if needed. Change the hypothesis or experiment when a run adds no information.
3. Fix general behavior in the owning layer. Adjust the architecture if it prevents a correct solution. Exercise failure paths. For execution, memory, process or isolation changes, separately review the specification and seek counterexamples beyond the tests.
4. Run focused tests and retry the original workload after each fix. Compare with the previous result. Keep a blocked rerun pending, even if the reduced case passes. Resume at the next actual failure until the [milestone passes](roadmap.md#official-images).

### Before claiming a pass

Compare the passing run with the original failure, including the diff of inputs, assertions, limits and CI conditions. Explain any change in what ran. Keep evidence for the old settings when raising a budget and distinguish results with explicit options from default behavior. Justify limits from measured needs and resource costs. Check a different valid input or boundary when a fix could depend on a sample value, service count or startup order.

Verify every step against the original user operation. Separate checks of individual services cannot establish that a host request passed through the application to its database. Report partial results and continue from the earliest missing evidence.

### When blocked

- **Technical difficulty.** Stay on the failure. Try a smaller reproducer, trace, alternative implementation or necessary design change. Stop repeating an investigation when it can no longer distinguish possible causes.
- **External dependency or CI.** Identify the missing resource or run and retry condition. Try available alternatives that preserve the check. While waiting, work only on a proven prerequisite of the same milestone. Resume the original check as soon as the dependency clears.
- **User decision.** Ask for the smallest decision or authorization only when the choice exceeds the existing mandate. Resolve routine engineering choices independently.

If no useful experiment, fix or necessary prerequisite remains, report the blocker, attempts and condition for resuming, then stop. Wait for active required CI at normal handoff. An unavailable check stays pending.

## Verify and commit

Check `go env GOHOSTOS GOHOSTARCH` and select the [local verifier](testing.md) before each code commit. For maintainer sessions also check the upstream, Git push access and `gh auth status`.

- **Windows x64** (`windows/amd64`) — Run `.\verify.ps1` locally. Use `-Full` for application changes and milestone acceptance.
- **macOS** (`darwin`) — Run `./verify.sh` locally. A pass permits committing and pushing under the maintainer goal. Push as soon as a fix needs Windows evidence, even below the batch threshold. Track full Windows verification as pending until the Windows job passes on that revision. Cross-compilation and macOS execution provide local feedback only.

Use the Windows x64 runner for every target reproduction, including the initial baseline and each retry from a Mac. If the standard jobs omit the workload, run a dedicated check on the same revision. Add one when missing and authorized by the goal. Inspect the actual inputs, streams, diagnostics and exit codes before accepting a milestone. Resume outstanding runs from the previous session before choosing new work.

Reuse matching Linux observations. For new ABI behavior or changed reference inputs, run focused tests and get [fresh Linux results](testing.md#linux-reference-on-github-actions) on an authorized branch or fork before integrating snapshots. Compare the same ELF on Windows. Missing, stale or skipped checks stay pending.

Review affected docs and the staged diff, including changes to assertions, pins and skips. In authorized maintainer work, commit independently verified changes locally with their tests and docs using English Conventional Commits. For documentation alone, check the content, links and bilingual consistency. Contributors stay on their branch and follow their publishing instructions. Never force-push or overwrite another person's work.

## Push and follow CI

For authorized continuous work on `Sanjeever/lxnt`, these thresholds govern delivery of existing commits. They set no production quota.

- Push at five unpublished commits, 15 minutes after the first unpublished commit, or a significant working feature or CI change, whichever comes first. At normal handoff push any remaining commits. Check `origin`, `main` and upstream changes before each push. Integrate compatible upstream work without rewriting published history and rerun affected checks.
- Track each pushed SHA on `origin/main`. Check `gh run list --commit <sha>` before the next commit and at handoff. Inspect failing jobs with `gh run view <id> --log-failed` and prioritize repairs. CI covers the batch tip. Local verification covers every commit.
- For a missing required run, check path filters and dispatch the workflow on the matching authorized ref if needed. Confirm `headSha` and individual job conclusions with `gh run view <id> --json headSha,jobs`. Follow active runs with `gh run watch <id> --exit-status`. Record unresolved SHAs, run IDs and retry conditions at interruption.
- Before milestone acceptance or normal handoff, confirm all applicable checks for the last relevant pushes. Check [workflow filters](../.github/workflows/linux-reference.yml) before concluding no run was expected. Missing, cancelled or failed required runs leave verification open.

## Handoff

Update [PROGRESS.md](../PROGRESS.md) and its translation when the evidence, gap or next action changes. Replace stale entries and leave history in Git. Keep the current milestone, verified scope, unmet checks, reproducer and most important blocker easy to find. Link relevant tests or runs and note outstanding CI SHAs on interruption. Separate observations, code inferences, hypotheses and pending checks. Retain failed approaches that would otherwise be repeated, what they ruled out and the next command or experiment with its reason.

Lead the session report with the user operation, the previous and current last successful steps, the first remaining failure and the next experiment. If both runs stopped at the same step, say which explanation the evidence ruled out, if any. Report the [evidence](compatibility.md) separately for Linux, Windows and Docker clients. Identify host, backend, fixtures and [security limits](security.md). If nothing changed, say so without creating a status commit.

## Decisions and limits

Choose implementation details, dependencies and refactors autonomously within the project goals. Document consequential tradeoffs in the relevant design page. For a decision that will be hard to reverse, add a short numbered record under `docs/adr/` with options, evidence, consequences and when to revisit it. See [the first decision](adr/0001-execution-backend.md).

Keep the MIT license, product constraints and host security settings intact. Seek separate authorization for changes to those boundaries, paid services, driver installation, destructive operations, releases or tags. A scoped review or contribution ends at its requested outcome.
