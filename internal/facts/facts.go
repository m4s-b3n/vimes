// Package facts defines the versioned, typed repository facts that policies
// evaluate. A nil pointer means the fact is unknown; it is never a default.
package facts

import (
	"encoding/json"

	"github.com/m4s-b3n/vimes/internal/githubclient"
)

const APIVersion = "vimes.dev/facts/v1alpha1"

type Repository struct {
	APIVersion    string  `json:"apiVersion"`
	Repository    string  `json:"repository"`
	Name          string  `json:"name"`
	Visibility    string  `json:"visibility"`
	Archived      bool    `json:"archived"`
	DefaultBranch *string `json:"default_branch"`
	Branch        Branch  `json:"branch"`
	Actions       Actions `json:"actions"`
}

// Branch holds effective default-branch protection: a setting is enforced if
// either repository rulesets or legacy branch protection enforce it.
type Branch struct {
	RulesEvidence         string `json:"rules_evidence"`
	LegacyEvidence        string `json:"legacy_evidence"`
	ActiveRules           *int   `json:"active_rules"`
	LegacyProtection      *bool  `json:"legacy_protection"`
	Protected             *bool  `json:"protected"`
	PullRequestRequired   *bool  `json:"pull_request_required"`
	RequiredApprovals     *int   `json:"required_approvals"`
	CodeOwnerReview       *bool  `json:"code_owner_review"`
	DismissStaleReviews   *bool  `json:"dismiss_stale_reviews"`
	StatusChecksRequired  *bool  `json:"status_checks_required"`
	ForcePushBlocked      *bool  `json:"force_push_blocked"`
	DeletionBlocked       *bool  `json:"deletion_blocked"`
	SignedCommitsRequired *bool  `json:"signed_commits_required"`
	LinearHistoryRequired *bool  `json:"linear_history_required"`
}

type Actions struct {
	Evidence           string  `json:"evidence"`
	Enabled            *bool   `json:"enabled"`
	AllowedActions     *string `json:"allowed_actions"`
	SHAPinningRequired *bool   `json:"sha_pinning_required"`
}

type rule struct {
	Type       string `json:"type"`
	Parameters struct {
		RequiredApprovals   *int  `json:"required_approving_review_count"`
		CodeOwnerReview     *bool `json:"require_code_owner_review"`
		DismissStaleReviews *bool `json:"dismiss_stale_reviews_on_push"`
	} `json:"parameters"`
}

type setting struct {
	Enabled *bool `json:"enabled"`
}

type legacyProtection struct {
	Reviews *struct {
		RequiredApprovals   *int  `json:"required_approving_review_count"`
		CodeOwnerReview     *bool `json:"require_code_owner_reviews"`
		DismissStaleReviews *bool `json:"dismiss_stale_reviews"`
	} `json:"required_pull_request_reviews"`
	StatusChecks  json.RawMessage `json:"required_status_checks"`
	ForcePushes   *setting        `json:"allow_force_pushes"`
	Deletions     *setting        `json:"allow_deletions"`
	Signatures    *setting        `json:"required_signatures"`
	LinearHistory *setting        `json:"required_linear_history"`
}

// FromSnapshot projects collected evidence to facts without interpreting policy.
func FromSnapshot(snapshot githubclient.RepositorySnapshot) Repository {
	repository := snapshot.Repository
	result := Repository{
		APIVersion:    APIVersion,
		Repository:    repository.FullName,
		Name:          repository.Name,
		Visibility:    repository.Visibility,
		Archived:      repository.Archived,
		DefaultBranch: repository.DefaultBranch,
		Branch:        branchFacts(snapshot),
		Actions:       actionsFacts(snapshot.ActionsPermissions),
	}
	if result.Visibility == "" {
		result.Visibility = "public"
		if repository.Private {
			result.Visibility = "private"
		}
	}
	return result
}

func branchFacts(snapshot githubclient.RepositorySnapshot) Branch {
	rulesEvidence, legacyEvidence := snapshot.EffectiveBranchRules, snapshot.LegacyBranchProtection
	branch := Branch{RulesEvidence: status(rulesEvidence), LegacyEvidence: status(legacyEvidence)}
	if snapshot.Branch.Status == githubclient.EvidenceAvailable {
		var metadata struct{ Protected *bool }
		if json.Unmarshal(snapshot.Branch.Data, &metadata) == nil {
			branch.Protected = metadata.Protected
		}
	}

	// A source is "known" only when read completely, so a missing setting in
	// it means "not enforced by this source" rather than "unknown".
	var rules []rule
	rulesKnown := rulesEvidence.Status == githubclient.EvidenceAvailable && rulesEvidence.Complete &&
		json.Unmarshal(rulesEvidence.Data, &rules) == nil
	for _, r := range rules {
		if r.Type == "" {
			rulesKnown = false
		}
	}
	var legacy legacyProtection
	legacyKnown, legacyProtected := false, false
	switch legacyEvidence.Status {
	case githubclient.EvidenceAbsent:
		legacyKnown = true
	case githubclient.EvidenceAvailable:
		legacyKnown = legacyEvidence.Complete && json.Unmarshal(legacyEvidence.Data, &legacy) == nil
		legacyProtected = legacyKnown
	}
	if legacyKnown {
		branch.LegacyProtection = ptr(legacyProtected)
	}

	has := func(ruleType string) *bool {
		if !rulesKnown {
			return nil
		}
		for _, r := range rules {
			if r.Type == ruleType {
				return ptr(true)
			}
		}
		return ptr(false)
	}
	var ruleApprovals *int
	var ruleCodeOwners, ruleStale *bool
	if rulesKnown {
		branch.ActiveRules = ptr(len(rules))
		ruleApprovals, ruleCodeOwners, ruleStale = ptr(0), ptr(false), ptr(false)
		for _, r := range rules {
			if r.Type != "pull_request" {
				continue
			}
			ruleApprovals = ptr(max(*ruleApprovals, deref(r.Parameters.RequiredApprovals)))
			ruleCodeOwners = ptr(*ruleCodeOwners || deref(r.Parameters.CodeOwnerReview))
			ruleStale = ptr(*ruleStale || deref(r.Parameters.DismissStaleReviews))
		}
	}

	fromLegacy := func(value bool) *bool {
		if !legacyKnown {
			return nil
		}
		return ptr(value)
	}
	on := func(s *setting) bool { return s != nil && deref(s.Enabled) }
	off := func(s *setting) bool { return s != nil && s.Enabled != nil && !*s.Enabled }
	reviews := legacy.Reviews != nil
	var legacyApprovals *int
	if legacyKnown {
		legacyApprovals = ptr(0)
		if reviews {
			legacyApprovals = ptr(deref(legacy.Reviews.RequiredApprovals))
		}
	}
	statusChecks := len(legacy.StatusChecks) > 0 && string(legacy.StatusChecks) != "null"

	branch.PullRequestRequired = either(has("pull_request"), fromLegacy(reviews))
	branch.RequiredApprovals = maxKnown(ruleApprovals, legacyApprovals)
	branch.CodeOwnerReview = either(ruleCodeOwners, fromLegacy(reviews && deref(legacy.Reviews.CodeOwnerReview)))
	branch.DismissStaleReviews = either(ruleStale, fromLegacy(reviews && deref(legacy.Reviews.DismissStaleReviews)))
	branch.StatusChecksRequired = either(has("required_status_checks"), fromLegacy(statusChecks))
	branch.ForcePushBlocked = either(has("non_fast_forward"), fromLegacy(legacyProtected && off(legacy.ForcePushes)))
	branch.DeletionBlocked = either(has("deletion"), fromLegacy(legacyProtected && off(legacy.Deletions)))
	branch.SignedCommitsRequired = either(has("required_signatures"), fromLegacy(on(legacy.Signatures)))
	branch.LinearHistoryRequired = either(has("required_linear_history"), fromLegacy(on(legacy.LinearHistory)))
	return branch
}

func actionsFacts(evidence githubclient.Evidence) Actions {
	result := Actions{Evidence: status(evidence)}
	if evidence.Status != githubclient.EvidenceAvailable || !evidence.Complete {
		return result
	}
	var settings struct {
		Enabled            *bool   `json:"enabled"`
		AllowedActions     *string `json:"allowed_actions"`
		SHAPinningRequired *bool   `json:"sha_pinning_required"`
	}
	if json.Unmarshal(evidence.Data, &settings) == nil {
		result.Enabled, result.AllowedActions, result.SHAPinningRequired =
			settings.Enabled, settings.AllowedActions, settings.SHAPinningRequired
	}
	return result
}

func status(evidence githubclient.Evidence) string {
	if evidence.Status == githubclient.EvidenceAvailable && !evidence.Complete {
		return "sampled"
	}
	return string(evidence.Status)
}

// either is true if one source enforces, false if both are known not to.
func either(left, right *bool) *bool {
	switch {
	case deref(left) || deref(right):
		return ptr(true)
	case left != nil && right != nil:
		return ptr(false)
	default:
		return nil
	}
}

// maxKnown is the effective requirement only when both sources are known.
func maxKnown(left, right *int) *int {
	if left == nil || right == nil {
		return nil
	}
	return ptr(max(*left, *right))
}

func ptr[T any](value T) *T { return &value }

func deref[T any](value *T) T {
	if value == nil {
		var zero T
		return zero
	}
	return *value
}
