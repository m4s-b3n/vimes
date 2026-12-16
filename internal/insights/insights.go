// Package insights projects GitHub responses to the facts used in reporting.
package insights

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/m4s-b3n/vimes/internal/baseline"
	"github.com/m4s-b3n/vimes/internal/facts"
	"github.com/m4s-b3n/vimes/internal/githubclient"
	"github.com/m4s-b3n/vimes/internal/policy"
)

const branchControl = "default-branch-protected"

type Report struct {
	Baseline        string                 `json:"baseline,omitempty"`
	Controls        []baseline.ControlInfo `json:"controls,omitempty"`
	ConfigDigest    string                 `json:"config_digest,omitempty"`
	Requests        int                    `json:"requests,omitempty"`
	ConditionalHits int                    `json:"conditional_hits"`
	CarriedForward  int                    `json:"carried_forward"`
	MaxRSSBytes     int64                  `json:"max_rss_bytes,omitempty"`
	CPUSeconds      float64                `json:"cpu_seconds,omitempty"`
	DatabaseBytes   int64                  `json:"database_bytes,omitempty"`
	Repositories    []Repository           `json:"repositories,omitempty"`
	Runners         []Runner               `json:"runners,omitempty"`
	Groups          []Group                `json:"groups,omitempty"`
	Jobs            []Job                  `json:"jobs,omitempty"`
	Coverage        []Coverage             `json:"coverage,omitempty"`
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
	// Facts are kept so carried-forward repositories are re-evaluated under
	// the current policy and findings can be explained later.
	Facts    *facts.Repository  `json:"facts,omitempty"`
	Findings []baseline.Finding `json:"findings,omitempty"`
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

// Build projects a snapshot to a report with facts but no findings yet; call
// Evaluate after carrying earlier results forward.
func Build(snapshot githubclient.Snapshot) Report {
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
		repositoryFacts := facts.FromSnapshot(repo)
		report.Repositories = append(report.Repositories, Repository{
			Name: name, Branch: repo.Repository.DefaultBranch, Facts: &repositoryFacts,
			ActiveRules: repositoryFacts.Branch.ActiveRules, VisibleRulesets: count(repo.Rulesets),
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
	return report
}

// Evaluate applies the policy set to every repository's facts. The legacy
// per-repository result mirrors the default-branch-protected finding.
func (r *Report) Evaluate(ctx context.Context, set *baseline.Set, now time.Time) {
	r.Baseline = baseline.Version
	r.Controls = set.Controls()
	for i := range r.Repositories {
		repository := &r.Repositories[i]
		if repository.Facts == nil {
			// Collections before the fact contract stored only this result.
			repository.Findings = []baseline.Finding{{Control: branchControl, Status: repository.Result.Status, Reason: repository.Result.Reason}}
			continue
		}
		repository.Findings = set.Evaluate(ctx, *repository.Facts, now)
		repository.Result = policy.Result{Status: policy.StatusNotApplicable, Reason: "Not evaluated by " + branchControl}
		for _, finding := range repository.Findings {
			if finding.Control == branchControl {
				repository.Result = policy.Result{Status: finding.Status, Reason: finding.Reason}
			}
		}
	}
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

// FindingsVersion identifies the exported findings document.
const FindingsVersion = "vimes.dev/findings/v1alpha1"

// Findings is the explainable export of one report: the facts each finding
// was derived from, so it can be audited or re-evaluated offline.
type Findings struct {
	APIVersion   string                 `json:"apiVersion"`
	Organization string                 `json:"organization,omitempty"`
	Baseline     string                 `json:"baseline,omitempty"`
	Controls     []baseline.ControlInfo `json:"controls"`
	Repositories []RepositoryFindings   `json:"repositories"`
}

type RepositoryFindings struct {
	Repository     string             `json:"repository"`
	ObservedAt     time.Time          `json:"observed_at"`
	CarriedForward bool               `json:"carried_forward,omitempty"`
	Facts          *facts.Repository  `json:"facts,omitempty"`
	Findings       []baseline.Finding `json:"findings"`
}

// Export returns the findings document, optionally for one repository
// matched by full or short name.
func (r Report) Export(organization, repository string) Findings {
	document := Findings{APIVersion: FindingsVersion, Organization: organization, Baseline: r.Baseline,
		Controls: r.Controls, Repositories: []RepositoryFindings{}}
	for _, item := range r.Repositories {
		if repository != "" && item.Name != repository && (item.Facts == nil || item.Facts.Name != repository) {
			continue
		}
		document.Repositories = append(document.Repositories, RepositoryFindings{
			Repository: item.Name, ObservedAt: item.ObservedAt, CarriedForward: item.CarriedForward,
			Facts: item.Facts, Findings: item.Findings,
		})
	}
	return document
}

// Report rebuilds a report from an exported document so a new policy can be
// previewed against recorded facts without GitHub or database access.
func (f Findings) Report() Report {
	var report Report
	for _, item := range f.Repositories {
		repository := Repository{Name: item.Repository, ObservedAt: item.ObservedAt, CarriedForward: item.CarriedForward, Facts: item.Facts}
		repository.Result = policy.Result{Status: policy.StatusUnknown, Reason: "No recorded facts"}
		for _, finding := range item.Findings {
			if item.Facts == nil && finding.Control == branchControl {
				repository.Result = policy.Result{Status: finding.Status, Reason: finding.Reason}
			}
		}
		report.Repositories = append(report.Repositories, repository)
	}
	return report
}
