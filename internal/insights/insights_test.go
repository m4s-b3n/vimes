package insights

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/m4s-b3n/vimes/internal/githubclient"
	"github.com/m4s-b3n/vimes/internal/policy"
)

func TestDefaultBranchFindings(t *testing.T) {
	available := func(data string) githubclient.Evidence {
		return githubclient.Evidence{Status: githubclient.EvidenceAvailable, Complete: true, Data: json.RawMessage(data)}
	}
	branch := "main"
	cases := []struct {
		name        string
		rules, meta githubclient.Evidence
		want        policy.Status
	}{
		{"inherited active rule", available(`[{"type":"pull_request","ruleset_source_type":"Organization"}]`), githubclient.Evidence{}, policy.StatusPass},
		{"evaluate only or hidden legacy", available(`[]`), githubclient.Evidence{}, policy.StatusUnknown},
		{"confirmed unprotected", available(`[]`), available(`{"protected":false}`), policy.StatusFail},
		{"denied active rules", githubclient.Evidence{Status: githubclient.EvidenceForbidden}, available(`{"protected":false}`), policy.StatusUnknown},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			report, err := Build(t.Context(), githubclient.Snapshot{RepositorySnapshots: []githubclient.RepositorySnapshot{{
				Repository:             githubclient.Repository{FullName: "example/repo", DefaultBranch: &branch},
				EffectiveBranchRules:   tt.rules,
				LegacyBranchProtection: githubclient.Evidence{Status: githubclient.EvidenceNotFound},
				Rulesets:               available(`[{"enforcement":"evaluate"}]`),
				Branch:                 tt.meta,
			}}})
			if err != nil {
				t.Fatal(err)
			}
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
