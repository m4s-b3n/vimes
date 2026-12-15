// Package insights projects GitHub responses to the facts used in reporting.
package insights

import (
	"context"
	_ "embed"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/m4s-b3n/vimes/internal/githubclient"
	"github.com/m4s-b3n/vimes/internal/policy"
)

//go:embed default_branch.rego
var baseline string

type Report struct {
	ConfigDigest    string       `json:"config_digest,omitempty"`
	Requests        int          `json:"requests,omitempty"`
	ConditionalHits int          `json:"conditional_hits,omitempty"`
	CarriedForward  int          `json:"carried_forward,omitempty"`
	MaxRSSBytes     int64        `json:"max_rss_bytes,omitempty"`
	CPUSeconds      float64      `json:"cpu_seconds,omitempty"`
	DatabaseBytes   int64        `json:"database_bytes,omitempty"`
	Repositories    []Repository `json:"repositories,omitempty"`
	Runners         []Runner     `json:"runners,omitempty"`
	Groups          []Group      `json:"groups,omitempty"`
	Jobs            []Job        `json:"jobs,omitempty"`
	Coverage        []Coverage   `json:"coverage,omitempty"`
}

type Repository struct {
	Name            string        `json:"repository"`
	Branch          *string       `json:"branch"`
	Result          policy.Result `json:"result"`
	ActiveRules     *int          `json:"active_rules"`
	VisibleRulesets *int          `json:"visible_rulesets"`
	ActionsEnabled  *bool         `json:"actions_enabled"`
	ObservedAt      time.Time     `json:"observed_at"`
	CarriedForward  bool          `json:"carried_forward,omitempty"`
}

type Runner struct {
	Scope  string `json:"scope"`
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	OS     string `json:"os"`
	Status string `json:"status"`
	Busy   *bool  `json:"busy"`
}

type Group struct {
	ID           int64  `json:"id"`
	Name         string `json:"name"`
	Visibility   string `json:"visibility"`
	Runners      *int   `json:"runners"`
	Repositories *int   `json:"repositories"`
}

type Job struct {
	Repository  string     `json:"repository"`
	ID          int64      `json:"id"`
	RunID       int64      `json:"run_id"`
	Attempt     int        `json:"run_attempt"`
	Workflow    string     `json:"workflow_name"`
	Name        string     `json:"name"`
	Status      string     `json:"status"`
	Conclusion  string     `json:"conclusion"`
	CreatedAt   *time.Time `json:"created_at"`
	StartedAt   *time.Time `json:"started_at"`
	CompletedAt *time.Time `json:"completed_at"`
	Runner      string     `json:"runner_name"`
	Link        string     `json:"link"`
}

type Coverage struct {
	Scope     string `json:"scope"`
	Source    string `json:"source"`
	Status    string `json:"status"`
	Pages     int    `json:"pages"`
	Remaining *int   `json:"remaining"`
}

type BranchFacts struct {
	Archived        bool  `json:"archived"`
	ActiveRules     *int  `json:"active_rules"`
	LegacyAvailable bool  `json:"legacy_available"`
	BranchProtected *bool `json:"branch_protected"`
}

func Build(ctx context.Context, snapshot githubclient.Snapshot) (Report, error) {
	evaluator, err := policy.Compile(ctx, baseline, policy.DefaultLimits())
	if err != nil {
		return Report{}, err
	}
	var report Report
	report.addEvidence(snapshot.Organization, "inventory", snapshot.Repositories)
	report.addEvidence(snapshot.Organization, "teams", snapshot.Teams)
	report.addRunners("organization", snapshot.OrganizationRunners)
	report.addEvidence("organization", "runner groups", snapshot.OrganizationRunnerGroups)
	groups := map[int64]githubclient.RunnerGroupAccess{}
	for _, access := range snapshot.RunnerGroupAccess {
		if access.GroupID != nil {
			groups[*access.GroupID] = access
		}
	}
	for _, group := range evidenceData[[]Group](snapshot.OrganizationRunnerGroups) {
		if access, ok := groups[group.ID]; ok {
			group.Runners = count(access.Runners)
			group.Repositories = count(access.Repositories)
			report.addEvidence(group.Name, "group runners", access.Runners)
			report.addEvidence(group.Name, "group selected repositories", access.Repositories)
		}
		if group.ID > 0 {
			report.Groups = append(report.Groups, group)
		}
	}
	for _, repo := range snapshot.RepositorySnapshots {
		name := repo.Repository.FullName
		var legacy map[string]json.RawMessage
		if repo.LegacyBranchProtection.Status == githubclient.EvidenceAvailable && repo.LegacyBranchProtection.Complete {
			legacy = evidenceData[map[string]json.RawMessage](repo.LegacyBranchProtection)
		}
		flags := BranchFacts{
			Archived: repo.Repository.Archived, ActiveRules: activeRules(repo.EffectiveBranchRules),
			LegacyAvailable: len(legacy) > 0,
			BranchProtected: evidenceData[struct{ Protected *bool }](repo.Branch).Protected,
		}
		raw, err := json.Marshal(flags)
		if err != nil {
			return Report{}, err
		}
		result, err := evaluator.Evaluate(ctx, raw)
		if err != nil {
			return Report{}, err
		}
		report.Repositories = append(report.Repositories, Repository{
			Name: name, Branch: repo.Repository.DefaultBranch, Result: result,
			ActiveRules: flags.ActiveRules, VisibleRulesets: count(repo.Rulesets),
			ActionsEnabled: evidenceData[struct{ Enabled *bool }](repo.ActionsPermissions).Enabled,
			ObservedAt:     snapshot.ObservedAt,
		})
		report.addEvidence(name, "repository rulesets", repo.Rulesets)
		report.addEvidence(name, "active branch rules", repo.EffectiveBranchRules)
		report.addEvidence(name, "legacy protection", repo.LegacyBranchProtection)
		report.addEvidence(name, "branch metadata", repo.Branch)
		report.addEvidence(name, "Actions settings", repo.ActionsPermissions)
		report.addEvidence(name, "workflow runs", repo.WorkflowRuns)
		report.addRunners(name, repo.Runners)
		seen := map[int64]bool{}
		for _, evidence := range repo.WorkflowJobs {
			report.addEvidence(name, "workflow jobs", evidence.Jobs)
			for _, job := range evidenceData[[]Job](evidence.Jobs) {
				if job.ID <= 0 || seen[job.ID] {
					continue
				}
				seen[job.ID] = true
				job.Repository, job.RunID = name, evidence.WorkflowRunID
				job.Link = "https://github.com/" + name + "/actions/runs/" + strconv.FormatInt(job.RunID, 10) + "/job/" + strconv.FormatInt(job.ID, 10)
				report.Jobs = append(report.Jobs, job)
			}
		}
	}
	return report, nil
}

// CarryForward replaces findings for deferred repositories with their most
// recent published result, keeping its original observation time.
func (r *Report) CarryForward(previous Report, deferred map[string]bool) {
	earlier := map[string]Repository{}
	for _, repository := range previous.Repositories {
		earlier[repository.Name] = repository
	}
	carried := map[string]bool{}
	for i, repository := range r.Repositories {
		old, ok := earlier[repository.Name]
		if !deferred[repository.Name] || !ok || old.ObservedAt.IsZero() {
			continue
		}
		old.CarriedForward = true
		r.Repositories[i] = old
		carried[repository.Name] = true
		r.Coverage = append(r.Coverage, Coverage{Scope: repository.Name, Source: "earlier collection", Status: "carried_forward"})
	}
	if len(carried) == 0 {
		return
	}
	jobs := r.Jobs[:0]
	for _, job := range r.Jobs {
		if !carried[job.Repository] {
			jobs = append(jobs, job)
		}
	}
	for _, job := range previous.Jobs {
		if carried[job.Repository] {
			jobs = append(jobs, job)
		}
	}
	r.Jobs = jobs
	r.CarriedForward = len(carried)
}

// LastCollected maps repositories to the time their published finding was observed.
func (r Report) LastCollected() map[string]time.Time {
	result := make(map[string]time.Time, len(r.Repositories))
	for _, repository := range r.Repositories {
		if !repository.ObservedAt.IsZero() {
			result[repository.Name] = repository.ObservedAt
		}
	}
	return result
}

func (r *Report) addRunners(scope string, e githubclient.Evidence) {
	r.addEvidence(scope, "runners", e)
	for _, runner := range evidenceData[[]Runner](e) {
		if runner.ID > 0 {
			runner.Scope = scope
			r.Runners = append(r.Runners, runner)
		}
	}
}

func (r *Report) addEvidence(scope, source string, e githubclient.Evidence) {
	if e.Status == "" {
		return
	}
	status := string(e.Status)
	if e.Status == githubclient.EvidenceAvailable && !e.Complete {
		status = "sampled"
	}
	entry := Coverage{Scope: scope, Source: source, Status: status, Pages: e.Pages}
	if e.RateLimit != nil && e.RateLimit.Limit > 0 {
		entry.Remaining = &e.RateLimit.Remaining
	}
	r.Coverage = append(r.Coverage, entry)
}

func evidenceData[T any](e githubclient.Evidence) (value T) {
	if e.Status == githubclient.EvidenceAvailable && json.Unmarshal(e.Data, &value) == nil {
		return value
	}
	var zero T
	return zero
}

func count(e githubclient.Evidence) *int {
	if !e.Complete {
		return nil
	}

	items := evidenceData[[]json.RawMessage](e)
	if items == nil {
		return nil
	}
	for _, item := range items {
		if !strings.HasPrefix(strings.TrimSpace(string(item)), "{") {
			return nil
		}
	}
	size := len(items)
	return &size
}

func activeRules(e githubclient.Evidence) *int {
	if !e.Complete {
		return nil
	}
	rules := evidenceData[[]struct{ Type string }](e)
	if rules == nil {
		return nil
	}
	for _, rule := range rules {
		if rule.Type == "" {
			return nil
		}
	}
	n := len(rules)
	return &n
}
