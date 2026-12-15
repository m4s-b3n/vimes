package facts

import (
	"encoding/json"
	"testing"

	"github.com/m4s-b3n/vimes/internal/githubclient"
)

func evidence(data string) githubclient.Evidence {
	return githubclient.Evidence{Status: githubclient.EvidenceAvailable, Complete: true, Data: json.RawMessage(data)}
}

func show[T any](value *T) any {
	if value == nil {
		return nil
	}
	return *value
}

func TestBranchFactsCombineRulesetsAndLegacyProtection(t *testing.T) {
	branch := "main"
	absent := githubclient.Evidence{Status: githubclient.EvidenceAbsent, Complete: true}
	hidden := githubclient.Evidence{Status: githubclient.EvidenceNotFound}
	rules := evidence(`[{"type":"non_fast_forward"},{"type":"pull_request","parameters":{"required_approving_review_count":1}},
		{"type":"pull_request","parameters":{"required_approving_review_count":2,"require_code_owner_review":true}}]`)
	legacy := evidence(`{"required_pull_request_reviews":{"required_approving_review_count":3},
		"allow_force_pushes":{"enabled":true},"allow_deletions":{"enabled":false},"required_linear_history":{"enabled":true}}`)
	cases := []struct {
		name          string
		rules, legacy githubclient.Evidence
		want          map[string]any
	}{
		{"rulesets only", rules, absent, map[string]any{
			"pr": true, "approvals": 2, "owners": true, "force": true, "delete": false, "checks": false, "linear": false, "legacy": false}},
		{"legacy only", evidence(`[]`), legacy, map[string]any{
			"pr": true, "approvals": 3, "owners": false, "force": false, "delete": true, "checks": false, "linear": true, "legacy": true}},
		{"both sources", rules, legacy, map[string]any{
			"pr": true, "approvals": 3, "owners": true, "force": true, "delete": true, "linear": true}},
		{"hidden legacy keeps only proven settings", rules, hidden, map[string]any{
			"pr": true, "approvals": nil, "force": true, "delete": nil, "checks": nil, "legacy": nil}},
		{"nothing readable", githubclient.Evidence{Status: githubclient.EvidenceForbidden}, hidden, map[string]any{
			"pr": nil, "approvals": nil, "force": nil, "rules": nil}},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			got := FromSnapshot(githubclient.RepositorySnapshot{
				Repository:           githubclient.Repository{FullName: "o/r", Name: "r", Private: true, DefaultBranch: &branch},
				EffectiveBranchRules: tt.rules, LegacyBranchProtection: tt.legacy,
			})
			b := got.Branch
			actual := map[string]any{
				"pr": show(b.PullRequestRequired), "approvals": show(b.RequiredApprovals), "owners": show(b.CodeOwnerReview),
				"force": show(b.ForcePushBlocked), "delete": show(b.DeletionBlocked), "checks": show(b.StatusChecksRequired),
				"linear": show(b.LinearHistoryRequired), "legacy": show(b.LegacyProtection), "rules": show(b.ActiveRules),
			}
			for key, want := range tt.want {
				if actual[key] != want {
					t.Errorf("%s = %v, want %v", key, actual[key], want)
				}
			}
			if got.Visibility != "private" || got.APIVersion != APIVersion {
				t.Errorf("repository facts: %+v", got)
			}
		})
	}
}

func TestActionsFacts(t *testing.T) {
	got := actionsFacts(evidence(`{"enabled":true,"allowed_actions":"all","sha_pinning_required":false}`))
	if show(got.Enabled) != true || show(got.AllowedActions) != "all" || show(got.SHAPinningRequired) != false {
		t.Fatalf("actions facts: %+v", got)
	}
	if denied := actionsFacts(githubclient.Evidence{Status: githubclient.EvidenceForbidden}); denied.Enabled != nil || denied.Evidence != "forbidden_or_plan_limited" {
		t.Fatalf("denied actions facts must stay unknown: %+v", denied)
	}
}
