package githubclient

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/go-github/v93/github"
)

type EvidenceStatus string

const (
	EvidenceAvailable       EvidenceStatus = "available"
	EvidenceForbidden       EvidenceStatus = "forbidden_or_plan_limited"
	EvidenceNotFound        EvidenceStatus = "not_found_or_hidden"
	EvidenceRateLimited     EvidenceStatus = "rate_limited"
	EvidenceUnauthorized    EvidenceStatus = "unauthorized"
	EvidenceTransientError  EvidenceStatus = "transient_error"
	EvidenceInvalidResponse EvidenceStatus = "invalid_response"
	EvidenceNotApplicable   EvidenceStatus = "not_applicable"
	EvidenceRequestError    EvidenceStatus = "request_error"
	EvidenceBudgetExhausted EvidenceStatus = "request_budget_exhausted"
	// EvidenceAbsent means GitHub confirmed the resource does not exist, as
	// opposed to a 404 that may hide it from the caller.
	EvidenceAbsent EvidenceStatus = "absent"
)

// branchNotProtected is the 404 message GitHub returns when a readable branch
// has no legacy protection; a hidden branch returns "Not Found" instead.
const branchNotProtected = "Branch not protected"

const (
	workflowRunPageSize = 20
	workflowJobRunLimit = 5
)

type Evidence struct {
	Endpoint   string          `json:"endpoint"`
	Status     EvidenceStatus  `json:"status"`
	ObservedAt time.Time       `json:"observed_at"`
	Complete   bool            `json:"complete"`
	Pages      int             `json:"pages,omitempty"`
	HasMore    bool            `json:"has_more,omitempty"`
	HTTPStatus int             `json:"http_status,omitempty"`
	RateLimit  *RateLimitInfo  `json:"rate_limit,omitempty"`
	Data       json.RawMessage `json:"data,omitempty"`
	Error      string          `json:"error,omitempty"`
}

type RateLimitInfo struct {
	Limit     int       `json:"limit"`
	Remaining int       `json:"remaining"`
	Used      int       `json:"used"`
	Resource  string    `json:"resource,omitempty"`
	ResetAt   time.Time `json:"reset_at,omitempty"`
}

type RunnerGroupAccess struct {
	GroupID      *int64   `json:"group_id,omitempty"`
	Runners      Evidence `json:"runners"`
	Repositories Evidence `json:"repositories"`
	Error        string   `json:"error,omitempty"`
}

type RepositorySnapshot struct {
	Branch                 Evidence               `json:"branch,omitzero"`
	Repository             Repository             `json:"repository"`
	Runners                Evidence               `json:"runners"`
	Rulesets               Evidence               `json:"rulesets"`
	EffectiveBranchRules   Evidence               `json:"effective_branch_rules"`
	LegacyBranchProtection Evidence               `json:"legacy_branch_protection"`
	ActionsPermissions     Evidence               `json:"actions_permissions"`
	WorkflowRuns           Evidence               `json:"workflow_runs"`
	WorkflowJobs           []WorkflowJobsEvidence `json:"workflow_jobs"`
}

type WorkflowJobsEvidence struct {
	WorkflowRunID int64    `json:"workflow_run_id"`
	Jobs          Evidence `json:"jobs"`
}

type Snapshot struct {
	APIVersion               string               `json:"api_version"`
	Organization             string               `json:"organization"`
	ObservedAt               time.Time            `json:"observed_at"`
	CollectionComplete       bool                 `json:"collection_complete"`
	Repositories             Evidence             `json:"repositories"`
	Teams                    Evidence             `json:"teams"`
	OrganizationRunners      Evidence             `json:"organization_runners"`
	OrganizationRunnerGroups Evidence             `json:"organization_runner_groups"`
	RunnerGroupAccess        []RunnerGroupAccess  `json:"runner_group_access"`
	RepositorySnapshots      []RepositorySnapshot `json:"repository_snapshots"`
}

func (c *Client) CollectSnapshot(ctx context.Context) (Snapshot, error) {
	return c.collectSnapshot(ctx, false, nil)
}

// CollectInsights visits repositories in ascending order of their last complete
// collection so a budget-limited run resumes with the stalest repositories.
func (c *Client) CollectInsights(ctx context.Context, readBranchMetadata bool, lastCollected map[string]time.Time) (Snapshot, error) {
	return c.collectSnapshot(ctx, readBranchMetadata, lastCollected)
}

func (c *Client) collectSnapshot(ctx context.Context, readBranchMetadata bool, lastCollected map[string]time.Time) (Snapshot, error) {
	inventory, inventoryErr := c.ListInstalledRepositories(ctx)
	PrioritizeStalest(inventory.Repositories, lastCollected)
	repositoryData, err := json.Marshal(inventory.Repositories)
	if err != nil {
		return Snapshot{}, fmt.Errorf("encode repository inventory: %w", err)
	}
	repositoryEvidence := Evidence{
		Endpoint:   "GET /installation/repositories",
		Status:     EvidenceAvailable,
		ObservedAt: time.Now().UTC(),
		Complete:   inventory.Complete,
		Pages:      inventory.Pages,
		Data:       repositoryData,
	}
	if inventoryErr != nil {
		repositoryEvidence.Status = statusForError(nil, inventoryErr)
		repositoryEvidence.Error = inventoryErr.Error()
	}

	snapshot := Snapshot{
		APIVersion:               "vimes.github.snapshot.v1alpha1",
		Organization:             c.organization,
		Repositories:             repositoryEvidence,
		Teams:                    c.fetchList(ctx, "orgs/"+url.PathEscape(c.organization)+"/teams", "", 0),
		OrganizationRunners:      c.fetchList(ctx, "orgs/"+url.PathEscape(c.organization)+"/actions/runners", "runners", 0),
		OrganizationRunnerGroups: c.fetchList(ctx, "orgs/"+url.PathEscape(c.organization)+"/actions/runner-groups", "runner_groups", 0),
		RunnerGroupAccess:        make([]RunnerGroupAccess, 0),
		RepositorySnapshots:      make([]RepositorySnapshot, 0, len(inventory.Repositories)),
	}

	snapshot.RunnerGroupAccess = c.collectRunnerGroupAccess(ctx, snapshot.OrganizationRunnerGroups)
	for _, repository := range inventory.Repositories {
		repositorySnapshot := c.collectRepository(ctx, repository)
		if readBranchMetadata && repository.DefaultBranch != nil && *repository.DefaultBranch != "" &&
			repositorySnapshot.EffectiveBranchRules.Status == EvidenceAvailable &&
			repositorySnapshot.LegacyBranchProtection.Status == EvidenceNotFound {
			owner, name, err := repositoryCoordinates(repository)
			if err == nil {
				repositorySnapshot.Branch = c.fetchObject(ctx, "repos/"+url.PathEscape(owner)+"/"+url.PathEscape(name)+"/branches/"+url.PathEscape(*repository.DefaultBranch))
			}
		}
		snapshot.RepositorySnapshots = append(snapshot.RepositorySnapshots, repositorySnapshot)
	}
	snapshot.ObservedAt = time.Now().UTC()
	snapshot.CollectionComplete = snapshot.isComplete()
	return snapshot, nil
}

// PrioritizeStalest orders never-collected repositories first, then oldest.
func PrioritizeStalest(repositories []Repository, lastCollected map[string]time.Time) {
	if len(lastCollected) == 0 {
		return
	}
	sort.SliceStable(repositories, func(i, j int) bool {
		left, leftSeen := lastCollected[repositories[i].FullName]
		right, rightSeen := lastCollected[repositories[j].FullName]
		if leftSeen != rightSeen {
			return !leftSeen
		}
		return left.Before(right)
	})
}

// RepositoryComplete reports whether every repository-level source was fully read.
func (r RepositorySnapshot) RepositoryComplete() bool {
	if !evidenceComplete(r.Runners) || !evidenceComplete(r.Rulesets) ||
		!evidenceComplete(r.EffectiveBranchRules) || !evidenceComplete(r.LegacyBranchProtection) ||
		!evidenceComplete(r.ActionsPermissions) || !evidenceComplete(r.WorkflowRuns) {
		return false
	}
	for _, jobs := range r.WorkflowJobs {
		if !evidenceComplete(jobs.Jobs) {
			return false
		}
	}
	return true
}

// Deferred reports whether a repository was only skipped for budget, rate-limit,
// or transient reasons, so earlier findings may be carried forward.
func (r RepositorySnapshot) Deferred() bool {
	if r.RepositoryComplete() {
		return false
	}
	evidences := []Evidence{r.Runners, r.Rulesets, r.EffectiveBranchRules, r.LegacyBranchProtection, r.ActionsPermissions, r.WorkflowRuns}
	for _, jobs := range r.WorkflowJobs {
		evidences = append(evidences, jobs.Jobs)
	}
	for _, evidence := range evidences {
		if evidenceComplete(evidence) {
			continue
		}
		switch evidence.Status {
		case EvidenceBudgetExhausted, EvidenceRateLimited, EvidenceTransientError:
		default:
			return false
		}
	}
	return true
}

func (c *Client) collectRepository(ctx context.Context, repository Repository) RepositorySnapshot {
	result := RepositorySnapshot{
		Repository:   repository,
		WorkflowJobs: make([]WorkflowJobsEvidence, 0),
	}
	owner, name, err := repositoryCoordinates(repository)
	if err != nil {
		result.Runners = invalidEvidence("GET repository runners", err)
		result.Rulesets = invalidEvidence("GET repository rulesets", err)
		result.EffectiveBranchRules = invalidEvidence("GET effective branch rules", err)
		result.LegacyBranchProtection = invalidEvidence("GET legacy branch protection", err)
		result.ActionsPermissions = invalidEvidence("GET repository Actions permissions", err)
		result.WorkflowRuns = invalidEvidence("GET workflow runs", err)
		return result
	}

	repoPath := "repos/" + url.PathEscape(owner) + "/" + url.PathEscape(name)
	result.Runners = c.fetchList(ctx, repoPath+"/actions/runners", "runners", 0)
	result.Rulesets = c.fetchList(ctx, repoPath+"/rulesets?includes_parents=true", "", 0)
	result.ActionsPermissions = c.fetchObject(ctx, repoPath+"/actions/permissions")
	result.WorkflowRuns = c.fetchListLimit(ctx, repoPath+"/actions/runs", "workflow_runs", workflowRunPageSize, 1)
	result.WorkflowJobs = c.collectWorkflowJobs(ctx, repoPath, result.WorkflowRuns)

	if repository.DefaultBranch == nil || *repository.DefaultBranch == "" {
		result.EffectiveBranchRules = notApplicableEvidence(
			"GET "+repoPath+"/rules/branches/{default_branch}",
			"repository has no known default branch",
		)
		result.LegacyBranchProtection = notApplicableEvidence(
			"GET "+repoPath+"/branches/{default_branch}/protection",
			"repository has no known default branch",
		)
		return result
	}
	branch := url.PathEscape(*repository.DefaultBranch)
	result.EffectiveBranchRules = c.fetchList(ctx, repoPath+"/rules/branches/"+branch, "", 0)
	result.LegacyBranchProtection = c.fetchObjectOrAbsent(ctx, repoPath+"/branches/"+branch+"/protection", branchNotProtected)
	return result
}

func (c *Client) collectRunnerGroupAccess(ctx context.Context, evidence Evidence) []RunnerGroupAccess {
	if evidence.Status != EvidenceAvailable || len(evidence.Data) == 0 {
		return []RunnerGroupAccess{}
	}
	var groups []struct {
		ID *int64 `json:"id"`
	}
	if err := json.Unmarshal(evidence.Data, &groups); err != nil {
		return []RunnerGroupAccess{{
			Error: "decode runner-group inventory: " + err.Error(),
		}}
	}

	result := make([]RunnerGroupAccess, 0, len(groups))
	for _, group := range groups {
		if group.ID == nil || *group.ID <= 0 {
			result = append(result, RunnerGroupAccess{Error: "runner group has no valid ID"})
			continue
		}
		base := "orgs/" + url.PathEscape(c.organization) + "/actions/runner-groups/" + strconv.FormatInt(*group.ID, 10)
		result = append(result, RunnerGroupAccess{
			GroupID:      group.ID,
			Runners:      c.fetchList(ctx, base+"/runners", "runners", 0),
			Repositories: c.fetchList(ctx, base+"/repositories", "repositories", 0),
		})
	}
	return result
}

func (c *Client) fetchList(ctx context.Context, endpoint, field string, maxPages int) Evidence {
	return c.fetchListLimit(ctx, endpoint, field, 100, maxPages)
}

func (c *Client) fetchListLimit(ctx context.Context, endpoint, field string, pageSize, maxPages int) Evidence {
	evidence := Evidence{
		Endpoint: endpoint,
		Status:   EvidenceAvailable,
		Data:     json.RawMessage("[]"),
	}
	items := make([]json.RawMessage, 0)
	seenPages := make(map[int]struct{})
	page := 1
	for {
		if _, seen := seenPages[page]; seen {
			return invalidPaginationEvidence(evidence, nil, errors.New("GitHub returned a repeated page link"))
		}
		seenPages[page] = struct{}{}
		var body json.RawMessage
		response, err := c.getJSON(ctx, pageURL(endpoint, page, pageSize), &body)
		evidence.Pages++
		if err != nil {
			return evidenceFailure(evidence, response, err)
		}
		if response == nil {
			return evidenceFailure(evidence, nil, errors.New("GitHub returned no response metadata"))
		}
		recordResponse(&evidence, response)
		pageItems, err := listItems(body, field)
		if err != nil {
			return evidenceFailure(evidence, response, err)
		}
		items = append(items, pageItems...)
		evidence.Data, err = json.Marshal(items)
		if err != nil {
			return evidenceFailure(evidence, response, err)
		}
		if response.NextPage == 0 {
			evidence.Complete = true
			evidence.ObservedAt = time.Now().UTC()
			return evidence
		}
		if maxPages > 0 && evidence.Pages >= maxPages {
			evidence.HasMore = true
			evidence.ObservedAt = time.Now().UTC()
			return evidence
		}
		if response.NextPage < 0 {
			return invalidPaginationEvidence(evidence, response, errors.New("GitHub returned an invalid page link"))
		}
		page = response.NextPage
	}
}

func (c *Client) collectWorkflowJobs(ctx context.Context, repoPath string, evidence Evidence) []WorkflowJobsEvidence {
	if evidence.Status != EvidenceAvailable || len(evidence.Data) == 0 {
		return []WorkflowJobsEvidence{}
	}
	var runs []struct {
		ID *int64 `json:"id"`
	}
	if err := json.Unmarshal(evidence.Data, &runs); err != nil {
		return []WorkflowJobsEvidence{{
			Jobs: invalidEvidence("GET workflow jobs", fmt.Errorf("decode workflow runs: %w", err)),
		}}
	}
	if len(runs) > workflowJobRunLimit {
		runs = runs[:workflowJobRunLimit]
	}
	result := make([]WorkflowJobsEvidence, 0, len(runs))
	for _, run := range runs {
		if run.ID == nil || *run.ID <= 0 {
			result = append(result, WorkflowJobsEvidence{
				Jobs: invalidEvidence("GET workflow jobs", errors.New("workflow run has no valid ID")),
			})
			continue
		}
		endpoint := repoPath + "/actions/runs/" + strconv.FormatInt(*run.ID, 10) + "/jobs?filter=all"
		result = append(result, WorkflowJobsEvidence{
			WorkflowRunID: *run.ID,
			Jobs:          c.fetchListLimit(ctx, endpoint, "jobs", 100, 0),
		})
	}
	return result
}

func (c *Client) fetchObject(ctx context.Context, endpoint string) Evidence {
	var body json.RawMessage
	response, err := c.getJSON(ctx, endpoint, &body)
	return objectEvidence(endpoint, body, response, err)
}

func objectEvidence(endpoint string, body json.RawMessage, response *github.Response, err error) Evidence {
	evidence := Evidence{Endpoint: endpoint, Pages: 1}
	if err != nil {
		return evidenceFailure(evidence, response, err)
	}
	if response == nil || len(body) == 0 || string(body) == "null" {
		return evidenceFailure(evidence, response, errors.New("GitHub returned an empty object response"))
	}
	evidence.Status = EvidenceAvailable
	evidence.Complete = true
	evidence.ObservedAt = time.Now().UTC()
	recordResponse(&evidence, response)
	evidence.Data = body
	return evidence
}

// fetchObjectOrAbsent records a 404 carrying absentMessage as confirmed absence.
func (c *Client) fetchObjectOrAbsent(ctx context.Context, endpoint, absentMessage string) Evidence {
	var body json.RawMessage
	response, err := c.getJSON(ctx, endpoint, &body)
	var apiError *github.ErrorResponse
	if err != nil && errors.As(err, &apiError) && apiError.Response != nil &&
		apiError.Response.StatusCode == http.StatusNotFound && apiError.Message == absentMessage {
		evidence := Evidence{Endpoint: endpoint, Pages: 1, Status: EvidenceAbsent, Complete: true, ObservedAt: time.Now().UTC()}
		recordResponse(&evidence, response)
		return evidence
	}
	return objectEvidence(endpoint, body, response, err)
}

func (c *Client) getJSON(ctx context.Context, endpoint string, target any) (*github.Response, error) {
	request, err := c.api.NewRequest(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("build GitHub GET request: %w", err)
	}
	return c.api.Do(request, target)
}

func pageURL(endpoint string, page, pageSize int) string {
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return endpoint
	}
	query := parsed.Query()
	query.Set("per_page", strconv.Itoa(pageSize))
	query.Set("page", strconv.Itoa(page))
	parsed.RawQuery = query.Encode()
	return parsed.String()
}

func listItems(body json.RawMessage, field string) ([]json.RawMessage, error) {
	var items []json.RawMessage
	if field == "" {
		if err := json.Unmarshal(body, &items); err != nil {
			return nil, fmt.Errorf("decode GitHub list response: %w", err)
		}
		if items == nil {
			return nil, errors.New("GitHub returned a non-array list response")
		}
		return items, nil
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal(body, &object); err != nil {
		return nil, fmt.Errorf("decode GitHub list response: %w", err)
	}
	rawItems, ok := object[field]
	if !ok {
		return nil, fmt.Errorf("GitHub list response is missing %q", field)
	}
	if err := json.Unmarshal(rawItems, &items); err != nil {
		return nil, fmt.Errorf("decode GitHub list field %q: %w", field, err)
	}
	if items == nil {
		return nil, fmt.Errorf("GitHub list field %q is not an array", field)
	}
	return items, nil
}

func repositoryCoordinates(repository Repository) (string, string, error) {
	parts := strings.SplitN(repository.FullName, "/", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", fmt.Errorf("repository %q has an invalid full name", repository.FullName)
	}
	return parts[0], parts[1], nil
}

func evidenceFailure(evidence Evidence, response *github.Response, err error) Evidence {
	evidence.Status = statusForError(response, err)
	evidence.ObservedAt = time.Now().UTC()
	evidence.Error = err.Error()
	recordResponse(&evidence, response)
	return evidence
}

func invalidPaginationEvidence(evidence Evidence, response *github.Response, err error) Evidence {
	evidence.Status = EvidenceInvalidResponse
	evidence.ObservedAt = time.Now().UTC()
	evidence.Error = err.Error()
	recordResponse(&evidence, response)
	return evidence
}

func recordResponse(evidence *Evidence, response *github.Response) {
	if response == nil || response.Response == nil {
		return
	}
	evidence.HTTPStatus = response.StatusCode
	rate := response.Rate
	if rate.Limit == 0 && rate.Remaining == 0 && rate.Used == 0 && rate.Reset.IsZero() && rate.Resource == "" {
		return
	}
	evidence.RateLimit = &RateLimitInfo{
		Limit:     rate.Limit,
		Remaining: rate.Remaining,
		Used:      rate.Used,
		Resource:  rate.Resource,
		ResetAt:   rate.Reset.Time,
	}
}

func statusForError(response *github.Response, err error) EvidenceStatus {
	if errors.Is(err, errRequestBudget) {
		return EvidenceBudgetExhausted
	}
	if errors.Is(err, errRateBackoff) {
		return EvidenceRateLimited
	}
	status := 0
	header := http.Header(nil)
	if response != nil && response.Response != nil {
		status = response.StatusCode
		header = response.Header
	}
	var apiError *github.ErrorResponse
	if errors.As(err, &apiError) && apiError.Response != nil {
		status = apiError.Response.StatusCode
		header = apiError.Response.Header
	}
	switch {
	case status == http.StatusTooManyRequests:
		return EvidenceRateLimited
	case status == http.StatusUnauthorized:
		return EvidenceUnauthorized
	case status == http.StatusForbidden:
		if header.Get("Retry-After") != "" || header.Get("X-RateLimit-Remaining") == "0" ||
			strings.Contains(strings.ToLower(err.Error()), "rate limit") {
			return EvidenceRateLimited
		}
		return EvidenceForbidden
	case status == http.StatusNotFound:
		return EvidenceNotFound
	case status >= http.StatusInternalServerError:
		return EvidenceTransientError
	case status >= http.StatusBadRequest:
		return EvidenceRequestError
	case status != 0:
		return EvidenceRequestError
	default:
		return EvidenceTransientError
	}
}

func invalidEvidence(endpoint string, err error) Evidence {
	return Evidence{
		Endpoint:   endpoint,
		Status:     EvidenceInvalidResponse,
		ObservedAt: time.Now().UTC(),
		Error:      err.Error(),
	}
}

func notApplicableEvidence(endpoint, reason string) Evidence {
	return Evidence{
		Endpoint:   endpoint,
		Status:     EvidenceNotApplicable,
		ObservedAt: time.Now().UTC(),
		Error:      reason,
	}
}

func (s Snapshot) isComplete() bool {
	if !evidenceComplete(s.Repositories) || !evidenceComplete(s.Teams) ||
		!evidenceComplete(s.OrganizationRunners) || !evidenceComplete(s.OrganizationRunnerGroups) {
		return false
	}
	for _, group := range s.RunnerGroupAccess {
		if group.Error != "" || !evidenceComplete(group.Runners) || !evidenceComplete(group.Repositories) {
			return false
		}
	}
	for _, repository := range s.RepositorySnapshots {
		if !repository.RepositoryComplete() {
			return false
		}
	}
	return true
}

func evidenceComplete(evidence Evidence) bool {
	return evidence.Status == EvidenceNotApplicable || evidence.Status == EvidenceAbsent ||
		evidence.Status == EvidenceAvailable && evidence.Complete
}
