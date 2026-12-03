package plan

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/babarot/gh-desk/internal/model"
)

func checkRun(name string, run model.RunStatus, conclusion model.CheckState) model.Check {
	st := conclusion
	if run != model.RunCompleted {
		st = model.CheckPending
	}
	return model.Check{Name: name, State: st, Kind: model.KindCheckRun, Run: run}
}

func status(name string, st model.CheckState, required bool) model.Check {
	return model.Check{Name: name, State: st, Required: required, Kind: model.KindStatus}
}

func workflowRun(name string, st model.RunStatus, conclusion model.CheckState) model.WorkflowRun {
	return model.WorkflowRun{Name: name, Status: st, Conclusion: conclusion}
}

const (
	inProgress model.RunStatus = "IN_PROGRESS"
	queued     model.RunStatus = "QUEUED"
)

// Jobs are told from check runs and workflow runs, required or not; a
// commit status is not a job.
func TestJobs(t *testing.T) {
	now := time.Date(2026, 11, 5, 0, 0, 0, 0, time.UTC)
	tests := []struct {
		name    string
		mi      model.MergeInfo
		trigger Trigger
		running bool
		names   []string
		failed  []string
	}{
		{
			// A repository with no required check, its tests still at
			// work, as gh-desk#47 was merged.
			name: "jobs at work, none required",
			mi: model.MergeInfo{RunsRead: true,
				Checks: []model.Check{checkRun("lint", model.RunCompleted, model.CheckSuccess), checkRun("test (ubuntu-latest)", inProgress, ""), checkRun("site", queued, "")},
				Runs:   []model.WorkflowRun{workflowRun("Test", inProgress, "")}},
			running: true, names: []string{"test (ubuntu-latest)", "site"},
		},
		{
			// Between a job and the one that needs it: every check run is
			// completed, the workflow run is not.
			name: "between a job and the one that needs it",
			mi: model.MergeInfo{RunsRead: true,
				Checks: []model.Check{checkRun("Plan", model.RunCompleted, model.CheckSuccess)},
				Runs:   []model.WorkflowRun{workflowRun("Plan", inProgress, ""), workflowRun("Lint", model.RunCompleted, model.CheckSuccess)}},
			running: true, names: []string{"Plan"},
		},
		{
			// A policy bot's pending status waits for the approval itself.
			name: "only a commit status pending",
			mi: model.MergeInfo{RunsRead: true,
				Checks: []model.Check{checkRun("test", model.RunCompleted, model.CheckSuccess), status("policy-bot: main", model.CheckPending, true)},
				Runs:   []model.WorkflowRun{workflowRun("Test", model.RunCompleted, model.CheckSuccess)}},
		},
		{
			name: "a job waiting for its environment",
			mi: model.MergeInfo{RunsRead: true,
				Checks: []model.Check{checkRun("deploy", model.RunWaiting, "")},
				Runs:   []model.WorkflowRun{workflowRun("Deploy", model.RunWaiting, "")}},
		},
		{
			// Every job is in a workflow run, all read.
			name: "checks not all read, runs all read",
			mi:   model.MergeInfo{RunsRead: true, ChecksPartial: true, Runs: []model.WorkflowRun{workflowRun("Test", model.RunCompleted, model.CheckSuccess)}},
		},
		{
			name:    "checks not all read, runs not all read",
			mi:      model.MergeInfo{RunsRead: true, RunsPartial: true, ChecksPartial: true},
			running: true,
		},
		{
			name:    "checks not all read, runs not read",
			mi:      model.MergeInfo{ChecksPartial: true},
			running: true,
		},
		{
			name: "runs not all read, checks all read",
			mi:   model.MergeInfo{RunsRead: true, RunsPartial: true, Checks: []model.Check{checkRun("test", model.RunCompleted, model.CheckSuccess)}},
		},
		{
			// Actions off, or the token may not read runs: the check runs
			// tell.
			name: "runs not read",
			mi:   model.MergeInfo{Checks: []model.Check{checkRun("test", model.RunCompleted, model.CheckSuccess)}},
		},
		{
			name:    "the user's yes, no run yet",
			mi:      model.MergeInfo{RunsRead: true},
			trigger: Trigger{At: now.Add(-10 * time.Second)},
			running: true,
		},
		{
			name:    "the user's yes, runs there",
			mi:      model.MergeInfo{RunsRead: true, Runs: []model.WorkflowRun{workflowRun("Test", model.RunCompleted, model.CheckSuccess)}},
			trigger: Trigger{At: now.Add(-10 * time.Second)},
		},
		{
			name:    "the user's yes, runs not read",
			mi:      model.MergeInfo{},
			trigger: Trigger{At: now.Add(-10 * time.Second)},
			running: true,
		},
		{
			// Marked ready by gh-desk: a workflow run for ready for review
			// is still to come, beside the runs of the opening.
			name:    "ready, older runs there",
			mi:      model.MergeInfo{RunsRead: true, Runs: []model.WorkflowRun{workflowRun("Test", model.RunCompleted, model.CheckSuccess)}},
			trigger: Trigger{At: now.Add(-10 * time.Second), Always: true},
			running: true,
		},
		{
			name:    "quiet time over",
			mi:      model.MergeInfo{RunsRead: true},
			trigger: Trigger{At: now.Add(-Quiet), Always: true},
		},
		{
			name: "a job failed",
			mi: model.MergeInfo{RunsRead: true,
				Checks: []model.Check{checkRun("lint", model.RunCompleted, model.CheckFailure), checkRun("skip", model.RunCompleted, model.CheckSkipped), checkRun("n", model.RunCompleted, model.CheckNeutral)},
				Runs:   []model.WorkflowRun{workflowRun("Test", model.RunCompleted, model.CheckFailure)}},
			failed: []string{"lint"},
		},
		{
			// A workflow that could not start has no job.
			name: "a workflow that could not start",
			mi: model.MergeInfo{RunsRead: true,
				Runs: []model.WorkflowRun{workflowRun("Broken", model.RunCompleted, "STARTUP_FAILURE")}},
			failed: []string{"Broken"},
		},
		{
			// A required status that failed is Failing's, not a job.
			name: "a failed commit status",
			mi:   model.MergeInfo{RunsRead: true, Checks: []model.Check{status("ci/jenkins", model.CheckFailure, true)}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := JobsRunning(tt.mi, tt.trigger, now); got != tt.running {
				t.Errorf("JobsRunning = %v; want %v", got, tt.running)
			}
			if got := RunningJobs(tt.mi); !slices.Equal(got, tt.names) {
				t.Errorf("RunningJobs = %q; want %q", got, tt.names)
			}
			if got := FailedJobs(tt.mi); !slices.Equal(got, tt.failed) {
				t.Errorf("FailedJobs = %q; want %q", got, tt.failed)
			}
		})
	}
}

// A merge waits for the jobs at work, required or not, and leaves a pull
// request whose job failed; GitHub's auto-merge, which waits only for the
// required ones, is not turned on while they are at work.
func TestForMergeWaitsForJobs(t *testing.T) {
	human := model.PR{Author: "alice"}
	mine := model.PR{Author: "me"}
	at := func(state model.MergeState, checks ...model.Check) model.MergeInfo {
		mi := info(state)
		mi.Checks, mi.RunsRead = checks, true
		mi.Runs = []model.WorkflowRun{workflowRun("CI", model.RunCompleted, model.CheckSuccess)}
		return mi
	}
	atWork := checkRun("test (ubuntu-latest)", inProgress, "")
	tests := []struct {
		name   string
		mi     model.MergeInfo
		pr     model.PR
		step   Step
		reason string
		admin  bool
	}{
		// gh-desk#47: no required check, the tests at work.
		{"unstable, a job at work", at(model.MergeUnstable, atWork), human, StepWait, "wait for checks → merge", false},
		{"clean, a job at work", at(model.MergeClean, atWork), human, StepWait, "wait for checks → merge", false},
		{"clean, jobs done", at(model.MergeClean, checkRun("test", model.RunCompleted, model.CheckSuccess)), human, StepMerge, "merge now", false},
		{"a job not required failed", at(model.MergeUnstable, checkRun("lint", model.RunCompleted, model.CheckFailure)), human, StepSkip, "a job failed: lint", false},
		{"blocked, auto-merge allowed, a job at work", func() model.MergeInfo {
			mi := at(model.MergeBlocked, atWork)
			mi.Repo.AutoMerge = true
			return mi
		}(), human, StepWait, "wait for checks → merge", false},
		{"blocked, auto-merge allowed, jobs done", func() model.MergeInfo {
			mi := at(model.MergeBlocked)
			mi.Repo.AutoMerge = true
			return mi
		}(), human, StepAutoMerge, "turn on auto-merge", false},
		// A policy bot's status waits for the approval: not a job.
		{"only a status pending", at(model.MergeBlocked, status("policy-bot: main", model.CheckPending, true)), human, StepWait, "wait for checks → merge", false},
		{"admin, a job at work", func() model.MergeInfo {
			mi := at(model.MergeBlocked, atWork)
			mi.AdminMerge = true
			return mi
		}(), mine, StepWait, "wait for checks → merge as admin", false},
		// An admin merge goes past GitHub's wait for required checks, so a
		// required status that failed still stops it.
		{"admin, a required status failed", func() model.MergeInfo {
			mi := at(model.MergeBlocked, status("ci/jenkins", model.CheckFailure, true))
			mi.AdminMerge = true
			return mi
		}(), mine, StepSkip, "checks failing", false},
		{"admin, all done", func() model.MergeInfo {
			mi := at(model.MergeBlocked, checkRun("test", model.RunCompleted, model.CheckSuccess))
			mi.AdminMerge = true
			return mi
		}(), mine, StepMerge, "merge as admin", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := ForMerge(tt.mi, tt.pr, "me", set, false)
			if d.Step != tt.step || d.Reason != tt.reason || d.Admin != tt.admin {
				t.Errorf("ForMerge = %+v; want step %s, reason %q, admin %v", d, tt.step, tt.reason, tt.admin)
			}
		})
	}
}

// Including failing ones lets a merge past jobs that failed without being
// checks GitHub blocks on, a workflow that could not start among them, but
// not past a required check that failed (ADR-132).
func TestForMergeIncludingFailing(t *testing.T) {
	human := model.PR{Author: "alice"}
	at := func(state model.MergeState, checks []model.Check, runs ...model.WorkflowRun) model.MergeInfo {
		mi := info(state)
		mi.Checks, mi.RunsRead, mi.Runs = checks, true, runs
		return mi
	}
	passed := []model.Check{checkRun("test", model.RunCompleted, model.CheckSuccess)}
	tests := []struct {
		name     string
		mi       model.MergeInfo
		step     Step
		reason   string
		onlyJobs bool
	}{
		{"a job not required failed", at(model.MergeUnstable, []model.Check{checkRun("lint", model.RunCompleted, model.CheckFailure)}),
			StepMerge, "merge now", true},
		// A workflow that could not start has no check run: GitHub says the
		// pull request can be merged.
		{"a workflow could not start", at(model.MergeClean, passed,
			workflowRun("CI", model.RunCompleted, model.CheckSuccess), workflowRun("PR Labeler", model.RunCompleted, "STARTUP_FAILURE")),
			StepMerge, "merge now", true},
		{"a job failed, another at work", at(model.MergeUnstable, []model.Check{
			checkRun("lint", model.RunCompleted, model.CheckFailure), checkRun("test", inProgress, "")}),
			StepWait, "wait for checks → merge", true},
		{"a required check failed", at(model.MergeBlocked, []model.Check{{Name: "test", State: model.CheckFailure, Required: true, Kind: model.KindCheckRun, Run: model.RunCompleted}}),
			StepSkip, "checks failing", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if d := ForMerge(tt.mi, human, "me", set, true); d.Step != tt.step || d.Reason != tt.reason {
				t.Errorf("ForMerge = %+v; want step %s, reason %q", d, tt.step, tt.reason)
			}
			if got := OnlyJobsFailed(tt.mi); got != tt.onlyJobs {
				t.Errorf("OnlyJobsFailed = %v; want %v", got, tt.onlyJobs)
			}
			if tt.onlyJobs {
				if d := ForMerge(tt.mi, human, "me", set, false); d.Step != StepSkip || !strings.HasPrefix(d.Reason, "a job failed: ") {
					t.Errorf("ForMerge without including failing = %+v; want a skip for the failed job", d)
				}
			}
		})
	}
}

// An approval asked to wait waits while jobs are at work, and is left
// when one failed unless failing ones were let in; a skip stays a skip.
func TestAfterJobs(t *testing.T) {
	approve := Decision{Approve: true, Reason: "approve"}
	at := func(checks ...model.Check) model.MergeInfo {
		return model.MergeInfo{Checks: checks, RunsRead: true, Runs: []model.WorkflowRun{workflowRun("CI", model.RunCompleted, model.CheckSuccess)}}
	}
	tests := []struct {
		name    string
		d       Decision
		mi      model.MergeInfo
		include bool
		step    Step
		reason  string
	}{
		{"jobs at work", approve, at(checkRun("test", inProgress, "")), false, StepWait, "wait for checks → approve"},
		{"jobs done", approve, at(checkRun("test", model.RunCompleted, model.CheckSuccess)), false, "", "approve"},
		{"a job failed", approve, at(checkRun("lint", model.RunCompleted, model.CheckFailure)), false, StepSkip, "a job failed: lint"},
		{"a job failed, let in", approve, at(checkRun("lint", model.RunCompleted, model.CheckFailure)), true, "", "approve"},
		{"already skipped", Decision{Step: StepSkip, Reason: "already approved"}, at(checkRun("test", inProgress, "")), false, StepSkip, "already approved"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := AfterJobs(tt.d, tt.mi, Trigger{}, time.Time{}, tt.include)
			if d.Step != tt.step || d.Reason != tt.reason {
				t.Errorf("AfterJobs = %+v; want step %q, reason %q", d, tt.step, tt.reason)
			}
		})
	}
}
