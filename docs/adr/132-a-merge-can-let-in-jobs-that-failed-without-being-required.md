# ADR-132: A merge can let in jobs that failed without being required

## Status

Accepted

## Context

ADR-068 made a job that ended without passing, required or not, stop a merge, and made a merge that has to approve approve only once the jobs ended and none failed. It reads the workflow runs of the head beside its check runs, so a workflow that could not start, which has no job and so no check run, stops the merge too.

That is stricter than GitHub. GitHub blocks a merge only on the checks the base branch requires, and its page shows check runs only: a workflow run that ended in a startup failure shows nowhere on the pull request, and GitHub says it can be merged. babarot/claude-recall#172 was such a pull request: its tests passed, GitHub showed "Ready to merge", and gh-desk skipped it with "a job failed: PR Labeler", a `pull_request_target` workflow of the base branch that GitHub refused to start. Nothing gh-desk showed let the user merge it anyway.

The strictness is worth keeping by default. A pull request that breaks its own CI workflow so that it cannot start has run no tests, and GitHub still says it can be merged; a job that is not required can still be one the user cares about. But some failures are known to the user to say nothing about the head: a workflow of the base branch, a labeler that a pull request from a fork cannot run with its read-only token, a job known to be flaky. Approvals already have the way out: the user lets in pull requests whose checks failed (ADR-069).

## Decision

These replace, in ADR-068, "A job that ended without passing, required or not, stops the merge." and "When a merge has to approve, it approves only once the jobs ended and none failed.", for a merge the user let in with failing ones.

- A job that failed still stops a merge unless the user lets failing ones in, in the merge's confirm popup. The popup offers it only when it would change something: when a pull request is stopped by failed jobs alone, none of them a check that GitHub blocks on. Failed jobs are told apart neither by their event nor by where their workflow comes from; whether a failure matters is the user's to say, with the job named.
- Letting failing ones in never goes past a failing check that GitHub blocks on, the required checks, nor past one where the single checks could not be read and the combined state failed. GitHub refuses such a merge; going past it is the admin merge of ADR-048, which still stops on it.
- A merge let in with failing ones also goes past a job that fails while it waits, and approves when it has to approve, as an approval that waits does (ADR-069). Jobs at work are still waited for.
- It is recorded with the merge while it waits, and holds at the next launch.
- It is the same action as letting failing ones in for an approval, not a new one: one action means one thing in the confirm popup (ADR-004).
- Rejected: leaving out, without asking, the failed workflow runs that come from the base branch (`pull_request_target`). It covers only a pull request that changes how such a workflow is triggered, which happens once, and not the failures that come back, such as a labeler on a fork's pull request.
- Rejected: following GitHub and ignoring what GitHub does not show. A pull request whose CI workflow cannot start would be merged with no test run.
- Rejected: a second confirm key, such as an upper-case `Y`, to merge past failed jobs. It tells nothing of what is let in, and one key's case is all that keeps it from the plain yes.
- [`internal/plan/jobs.go`](../../internal/plan/jobs.go) decides what letting failing ones in goes past; [`internal/plan/jobs_test.go`](../../internal/plan/jobs_test.go), [`internal/runner/jobs_test.go`](../../internal/runner/jobs_test.go) and [`internal/tui/tui_test.go`](../../internal/tui/tui_test.go) hold the cases above.

## Consequences

- The record of pending merges carries whether failing ones were let in, for merges as for approvals.
- A pull request let in with failing ones may be approved by gh-desk while a job of it failed. The user said yes to that, with the failed job named in the popup.
- A failing job that GitHub blocks on cannot be merged past here; a later need to do so is the admin merge's to decide.
