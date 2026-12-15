package insights

import (
	"encoding/json"
	"testing"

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
