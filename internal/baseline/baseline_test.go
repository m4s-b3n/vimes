package baseline

import (
	"strings"
	"testing"
	"time"

	"github.com/m4s-b3n/vimes/internal/facts"
	"github.com/m4s-b3n/vimes/internal/policy"
)

func ptr[T any](value T) *T { return &value }

func enableAll() Spec {
	spec := Spec{Controls: map[string]ControlSpec{}}
	for _, control := range Catalog() {
		spec.Controls[control.ID] = ControlSpec{Enabled: ptr(true)}
	}
	return spec
}

func statuses(findings []Finding) map[string]policy.Status {
	result := map[string]policy.Status{}
	for _, finding := range findings {
		result[finding.Control] = finding.Status
	}
	return result
}

func TestCatalogControlsCompileAndEvaluate(t *testing.T) {
	set, err := Compile(t.Context(), enableAll())
	if err != nil {
		t.Fatal(err)
	}
	if len(set.Controls()) != len(Catalog()) {
		t.Fatalf("enabled %d of %d controls", len(set.Controls()), len(Catalog()))
	}
	branch := "main"
	known := facts.Repository{Name: "r", Visibility: "public", DefaultBranch: &branch,
		Branch: facts.Branch{ActiveRules: ptr(3), PullRequestRequired: ptr(true), RequiredApprovals: ptr(0),
			CodeOwnerReview: ptr(false), DismissStaleReviews: ptr(true), StatusChecksRequired: ptr(true),
			ForcePushBlocked: ptr(true), DeletionBlocked: ptr(false), SignedCommitsRequired: ptr(true), LinearHistoryRequired: ptr(false)},
		Actions: facts.Actions{Enabled: ptr(true), AllowedActions: ptr("selected"), SHAPinningRequired: ptr(false)}}
	got := statuses(set.Evaluate(t.Context(), known, time.Now()))
	want := map[string]policy.Status{
		"default-branch-protected": "pass", "pull-request-required": "pass", "approvals-required": "fail",
		"code-owner-review-required": "fail", "stale-reviews-dismissed": "pass", "status-checks-required": "pass",
		"force-push-blocked": "pass", "deletion-blocked": "fail", "signed-commits-required": "pass",
		"linear-history-required": "fail", "actions-allowed-restricted": "pass", "actions-sha-pinning-required": "fail",
	}
	for id, status := range want {
		if got[id] != status {
			t.Errorf("%s = %q, want %q", id, got[id], status)
		}
	}
	for id, status := range statuses(set.Evaluate(t.Context(), facts.Repository{Name: "r", DefaultBranch: &branch}, time.Now())) {
		if status != policy.StatusUnknown {
			t.Errorf("%s without facts = %q, want unknown", id, status)
		}
	}
}

func TestSelectorsParametersAndExceptions(t *testing.T) {
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	spec := Spec{
		Controls: map[string]ControlSpec{
			"approvals-required": {Parameters: map[string]int{"minApprovals": 2}},
			"force-push-blocked": {Repositories: Selector{Exclude: []string{"sandbox-*"}}},
			"deletion-blocked":   {Repositories: Selector{Visibility: []string{"private"}}},
		},
		Exceptions: []Exception{
			{Control: "approvals-required", Repository: "app", Reason: "solo", Expires: Date{now}},
			{Control: "status-checks-required", Repository: "app", Reason: "old", Expires: Date{now.AddDate(0, 0, -1)}},
		},
	}
	set, err := Compile(t.Context(), spec)
	if err != nil {
		t.Fatal(err)
	}
	branch := "main"
	repository := func(name string, archived bool) facts.Repository {
		return facts.Repository{Name: name, Visibility: "public", Archived: archived, DefaultBranch: &branch,
			Branch: facts.Branch{RequiredApprovals: ptr(1), StatusChecksRequired: ptr(false), ForcePushBlocked: ptr(false)}}
	}
	app := set.Evaluate(t.Context(), repository("app", false), now)
	got := statuses(app)
	if got["approvals-required"] != StatusExcepted || got["status-checks-required"] != policy.StatusFail {
		t.Fatalf("exception handling: %v", got)
	}
	for _, finding := range app {
		if finding.Control == "status-checks-required" && (finding.Exception == nil || finding.Exception.Active) {
			t.Fatalf("expired exception must be reported inactive: %+v", finding)
		}
	}
	if _, ok := got["deletion-blocked"]; ok {
		t.Fatal("visibility selector must skip public repositories")
	}
	if _, ok := statuses(set.Evaluate(t.Context(), repository("sandbox-1", false), now))["force-push-blocked"]; ok {
		t.Fatal("exclude selector must skip sandbox repositories")
	}
	for id, status := range statuses(set.Evaluate(t.Context(), repository("old", true), now)) {
		if status != policy.StatusNotApplicable {
			t.Errorf("archived %s = %q", id, status)
		}
	}
}

func TestCustomControlAndRuntimeError(t *testing.T) {
	set, err := Compile(t.Context(), Spec{
		Controls: map[string]ControlSpec{"default-branch-protected": {Enabled: ptr(false)}},
		Custom: []CustomControl{
			{ID: "private-only", Title: "Private only", Severity: "low", Rego: `package vimes.main
result := {"status": "pass", "reason": "private"} if input.repository.visibility == "private"
else := {"status": "fail", "reason": sprintf("%s is public", [input.repository.name])}`},
			{ID: "broken", Title: "Broken", Severity: "low", Rego: "package vimes.main\nresult := {\"status\": \"maybe\", \"reason\": \"x\"}"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	got := statuses(set.Evaluate(t.Context(), facts.Repository{Name: "r", Visibility: "public"}, time.Now()))
	if got["private-only"] != policy.StatusFail || got["broken"] != policy.StatusError {
		t.Fatalf("custom findings: %v", got)
	}
	if _, ok := got["default-branch-protected"]; ok {
		t.Fatal("disabled control evaluated")
	}
}

func TestValidateReportsEveryProblem(t *testing.T) {
	problems := Validate(t.Context(), Spec{
		Controls: map[string]ControlSpec{
			"nope":               {},
			"approvals-required": {Parameters: map[string]int{"minApprovals": 99, "other": 1}},
			"force-push-blocked": {Repositories: Selector{Include: []string{"["}, Visibility: []string{"secret"}}},
		},
		Custom:     []CustomControl{{ID: "force-push-blocked", Severity: "huge", Rego: "package x\nresult := "}},
		Exceptions: []Exception{{Control: "missing", Repository: "o/r", Reference: "http://x"}},
	})
	var fields []string
	for _, problem := range problems {
		fields = append(fields, problem.Field)
	}
	for _, want := range []string{
		"policy.controls.nope", "policy.controls.approvals-required.parameters.minApprovals",
		"policy.controls.approvals-required.parameters.other", "policy.controls.force-push-blocked.repositories",
		"policy.controls.force-push-blocked.repositories.visibility", "policy.custom[0].id", "policy.custom[0].title",
		"policy.custom[0].severity", "policy.custom[0].rego", "policy.exceptions[0].control",
		"policy.exceptions[0].repository", "policy.exceptions[0].reason", "policy.exceptions[0].expires",
		"policy.exceptions[0].reference",
	} {
		if !strings.Contains(strings.Join(fields, " "), want) {
			t.Errorf("missing problem for %s in %v", want, fields)
		}
	}
}
