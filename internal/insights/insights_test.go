package insights

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/m4s-b3n/vimes/internal/baseline"
	"github.com/m4s-b3n/vimes/internal/facts"
	"github.com/m4s-b3n/vimes/internal/githubclient"
	"github.com/m4s-b3n/vimes/internal/policy"
)

func defaultSet(t *testing.T) *baseline.Set {
	t.Helper()
	set, err := baseline.Compile(t.Context(), baseline.Spec{})
	if err != nil {
		t.Fatal(err)
	}
	return set
}

func TestDefaultBranchFindings(t *testing.T) {
	available := func(data string) githubclient.Evidence {
		return githubclient.Evidence{Status: githubclient.EvidenceAvailable, Complete: true, Data: json.RawMessage(data)}
	}
	branch := "main"
	hidden := githubclient.Evidence{Status: githubclient.EvidenceNotFound}
	absent := githubclient.Evidence{Status: githubclient.EvidenceAbsent, Complete: true}
	cases := []struct {
		name                string
		rules, legacy, meta githubclient.Evidence
		want                policy.Status
	}{
		{"inherited active rule", available(`[{"type":"pull_request","ruleset_source_type":"Organization"}]`), hidden, githubclient.Evidence{}, policy.StatusPass},
		{"evaluate only or hidden legacy", available(`[]`), hidden, githubclient.Evidence{}, policy.StatusUnknown},
		{"confirmed unprotected", available(`[]`), hidden, available(`{"protected":false}`), policy.StatusFail},
		{"legacy confirmed absent", available(`[]`), absent, githubclient.Evidence{}, policy.StatusFail},
		{"denied active rules", githubclient.Evidence{Status: githubclient.EvidenceForbidden}, hidden, available(`{"protected":false}`), policy.StatusUnknown},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			report := Build(githubclient.Snapshot{RepositorySnapshots: []githubclient.RepositorySnapshot{{
				Repository:             githubclient.Repository{FullName: "example/repo", DefaultBranch: &branch},
				EffectiveBranchRules:   tt.rules,
				LegacyBranchProtection: tt.legacy,
				Rulesets:               available(`[{"enforcement":"evaluate"}]`),
				Branch:                 tt.meta,
			}}})
			report.Evaluate(t.Context(), defaultSet(t), time.Now())
			if got := report.Repositories[0].Result.Status; got != tt.want {
				t.Fatalf("status = %s, want %s", got, tt.want)
			}
		})
	}
}

func TestCarryForwardKeepsEarlierFindingAndAge(t *testing.T) {
	earlier := time.Now().Add(-time.Hour)
	previous := Report{
		Repositories: []Repository{{Name: "o/a", Result: policy.Result{Status: "pass"}, ObservedAt: earlier}},
		Jobs:         []Job{{Repository: "o/a", ID: 1}},
	}
	current := Report{
		Repositories: []Repository{
			{Name: "o/a", Result: policy.Result{Status: "unknown"}, ObservedAt: time.Now()},
			{Name: "o/b", Result: policy.Result{Status: "unknown"}, ObservedAt: time.Now()},
		},
		Jobs: []Job{{Repository: "o/a", ID: 2}, {Repository: "o/b", ID: 3}},
	}
	current.CarryForward(previous, map[string]bool{"o/a": true, "o/b": true})
	a, b := current.Repositories[0], current.Repositories[1]
	if a.Result.Status != "pass" || !a.CarriedForward || !a.ObservedAt.Equal(earlier) {
		t.Fatalf("o/a not carried forward: %+v", a)
	}
	if b.CarriedForward || b.Result.Status != "unknown" {
		t.Fatalf("o/b has no earlier finding and must stay unknown: %+v", b)
	}
	if current.CarriedForward != 1 || len(current.Jobs) != 2 || current.Jobs[1].ID != 1 {
		t.Fatalf("jobs or count not carried: %+v", current)
	}
	if got := current.LastCollected()["o/a"]; !got.Equal(earlier) {
		t.Fatalf("LastCollected must keep evidence age, got %v", got)
	}
}

func TestEvaluateReappliesCurrentPolicyToCarriedFacts(t *testing.T) {
	branch := "main"
	no := false
	report := Report{Repositories: []Repository{
		{Name: "o/a", CarriedForward: true, Facts: &facts.Repository{Name: "a", Visibility: "public", DefaultBranch: &branch,
			Branch: facts.Branch{ForcePushBlocked: &no}}},
		{Name: "o/old", CarriedForward: true, Result: policy.Result{Status: policy.StatusPass, Reason: "earlier"}},
	}}
	set, err := baseline.Compile(t.Context(), baseline.Spec{Exceptions: []baseline.Exception{{
		Control: "force-push-blocked", Repository: "a", Reason: "migration", Expires: baseline.Date{Time: time.Now().AddDate(0, 1, 0)},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	report.Evaluate(t.Context(), set, time.Now())
	var forcePush baseline.Finding
	for _, finding := range report.Repositories[0].Findings {
		if finding.Control == "force-push-blocked" {
			forcePush = finding
		}
	}
	if forcePush.Status != baseline.StatusExcepted || forcePush.Exception == nil || !forcePush.Exception.Active {
		t.Fatalf("carried facts must be re-evaluated with the current exceptions: %+v", forcePush)
	}
	if old := report.Repositories[1]; len(old.Findings) != 1 || old.Findings[0].Status != policy.StatusPass {
		t.Fatalf("a report without facts keeps its earlier result: %+v", old.Findings)
	}
}
