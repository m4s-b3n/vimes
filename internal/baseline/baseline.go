// Package baseline evaluates the versioned Vimes control catalog and adopter
// custom controls against repository facts, applying selectors and exceptions.
package baseline

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"slices"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/m4s-b3n/vimes/internal/facts"
	"github.com/m4s-b3n/vimes/internal/policy"
)

const Version = "vimes.dev/baseline/v1alpha1"

// StatusExcepted marks a fail or unknown finding covered by an active exception.
const StatusExcepted policy.Status = "excepted"

const (
	maxCustomControls = 50
	maxExceptions     = 1000
	maxReasonBytes    = 512
)

//go:embed controls/*.rego
var modules embed.FS

var (
	idPattern         = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,62}$`)
	repositoryPattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,100}$`)
	visibilities      = []string{"public", "private", "internal"}
	severities        = []string{lowSeverity, mediumSeverity, highSeverity}
)

type Parameter struct {
	Default int `json:"default"`
	Min     int `json:"min"`
	Max     int `json:"max"`
}

type Control struct {
	ID          string               `json:"id"`
	Title       string               `json:"title"`
	Description string               `json:"description,omitempty"`
	Severity    string               `json:"severity"`
	Reference   string               `json:"reference,omitempty"`
	Enabled     bool                 `json:"enabled_by_default"`
	Parameters  map[string]Parameter `json:"parameters,omitempty"`
}

const (
	highSeverity   = "high"
	lowSeverity    = "low"
	mediumSeverity = "medium"
	rulesetsDocs   = "https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/managing-rulesets/available-rules-for-rulesets"
	actionsDocs    = "https://docs.github.com/en/repositories/managing-your-repositorys-settings-and-features/enabling-features-for-your-repository/managing-github-actions-settings-for-a-repository"
)

var catalog = []Control{
	{ID: "default-branch-protected", Title: "Default branch protected", Severity: highSeverity, Enabled: true, Reference: rulesetsDocs,
		Description: "Rulesets or legacy branch protection apply to the default branch."},
	{ID: "pull-request-required", Title: "Pull request required", Severity: highSeverity, Enabled: true, Reference: rulesetsDocs,
		Description: "Changes reach the default branch only through a pull request."},
	{ID: "approvals-required", Title: "Approvals required", Severity: mediumSeverity, Enabled: true, Reference: rulesetsDocs,
		Description: "Pull requests need at least minApprovals approving reviews.",
		Parameters:  map[string]Parameter{"minApprovals": {Default: 1, Min: 0, Max: 10}}},
	{ID: "status-checks-required", Title: "Status checks required", Severity: mediumSeverity, Enabled: true, Reference: rulesetsDocs,
		Description: "Required status checks must pass before merging."},
	{ID: "force-push-blocked", Title: "Force push blocked", Severity: highSeverity, Enabled: true, Reference: rulesetsDocs,
		Description: "Force pushes to the default branch are blocked."},
	{ID: "deletion-blocked", Title: "Deletion blocked", Severity: highSeverity, Enabled: true, Reference: rulesetsDocs,
		Description: "The default branch cannot be deleted."},
	{ID: "code-owner-review-required", Title: "Code owner review", Severity: lowSeverity, Reference: rulesetsDocs,
		Description: "Pull requests need a review from a code owner."},
	{ID: "stale-reviews-dismissed", Title: "Stale reviews dismissed", Severity: lowSeverity, Reference: rulesetsDocs,
		Description: "New pushes dismiss earlier approvals."},
	{ID: "signed-commits-required", Title: "Signed commits", Severity: lowSeverity, Reference: rulesetsDocs,
		Description: "Commits on the default branch must be signed."},
	{ID: "linear-history-required", Title: "Linear history", Severity: lowSeverity, Reference: rulesetsDocs,
		Description: "Merge commits are blocked on the default branch."},
	{ID: "actions-allowed-restricted", Title: "Allowed Actions restricted", Severity: mediumSeverity, Enabled: true, Reference: actionsDocs,
		Description: "Only local or selected Actions and reusable workflows may run."},
	{ID: "actions-sha-pinning-required", Title: "Actions SHA pinning", Severity: mediumSeverity, Enabled: true, Reference: actionsDocs,
		Description: "Actions must be pinned to a full-length commit SHA."},
}

// Catalog returns the built-in controls in display order.
func Catalog() []Control { return slices.Clone(catalog) }

// Spec is the policy section of the configuration bundle.
type Spec struct {
	Controls   map[string]ControlSpec `yaml:"controls" json:"controls,omitempty"`
	Custom     []CustomControl        `yaml:"custom" json:"custom,omitempty"`
	Exceptions []Exception            `yaml:"exceptions" json:"exceptions,omitempty"`
}

type ControlSpec struct {
	Enabled      *bool          `yaml:"enabled" json:"enabled,omitempty"`
	Parameters   map[string]int `yaml:"parameters" json:"parameters,omitempty"`
	Repositories Selector       `yaml:"repositories" json:"repositories,omitzero"`
}

// Selector scopes a control by repository name glob and visibility. Archived
// repositories are reported as not applicable unless IncludeArchived is set.
type Selector struct {
	Include         []string `yaml:"include" json:"include,omitempty"`
	Exclude         []string `yaml:"exclude" json:"exclude,omitempty"`
	Visibility      []string `yaml:"visibility" json:"visibility,omitempty"`
	IncludeArchived bool     `yaml:"includeArchived" json:"includeArchived,omitempty"`
}

type CustomControl struct {
	ID           string         `yaml:"id" json:"id"`
	Title        string         `yaml:"title" json:"title"`
	Description  string         `yaml:"description" json:"description,omitempty"`
	Severity     string         `yaml:"severity" json:"severity"`
	Rego         string         `yaml:"rego" json:"rego"`
	Parameters   map[string]int `yaml:"parameters" json:"parameters,omitempty"`
	Repositories Selector       `yaml:"repositories" json:"repositories,omitzero"`
}

// Exception accepts a fail or unknown finding until the end of Expires (UTC).
type Exception struct {
	Control    string `yaml:"control" json:"control"`
	Repository string `yaml:"repository" json:"repository"`
	Reason     string `yaml:"reason" json:"reason"`
	Expires    Date   `yaml:"expires" json:"expires"`
	Reference  string `yaml:"reference" json:"reference,omitempty"`
}

// Date is a calendar day written as YYYY-MM-DD.
type Date struct{ time.Time }

func (d *Date) UnmarshalYAML(node *yaml.Node) error {
	value, err := time.Parse(time.DateOnly, node.Value)
	if node.Kind != yaml.ScalarNode || err != nil {
		return fmt.Errorf("line %d: date must be YYYY-MM-DD", node.Line)
	}
	d.Time = value
	return nil
}

func (d Date) MarshalJSON() ([]byte, error) { return json.Marshal(d.String()) }

func (d *Date) UnmarshalJSON(raw []byte) error {
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		return err
	}
	parsed, err := time.Parse(time.DateOnly, value)
	d.Time = parsed
	return err
}

func (d Date) String() string { return d.Format(time.DateOnly) }

// Problem identifies one invalid policy field by its YAML path.
type Problem struct {
	Field   string
	Message string
}

// ControlInfo describes an evaluated control and its effective parameters.
type ControlInfo struct {
	ID          string         `json:"id"`
	Title       string         `json:"title"`
	Description string         `json:"description,omitempty"`
	Severity    string         `json:"severity"`
	Source      string         `json:"source"`
	Reference   string         `json:"reference,omitempty"`
	Parameters  map[string]int `json:"parameters,omitempty"`
}

type Finding struct {
	Control   string            `json:"control"`
	Status    policy.Status     `json:"status"`
	Reason    string            `json:"reason"`
	Exception *AppliedException `json:"exception,omitempty"`
}

type AppliedException struct {
	Reason    string `json:"reason"`
	Expires   string `json:"expires"`
	Reference string `json:"reference,omitempty"`
	Active    bool   `json:"active"`
}

type compiled struct {
	info      ControlInfo
	selector  Selector
	evaluator *policy.Evaluator
}

// Set is a compiled, immutable policy set.
type Set struct {
	controls   []compiled
	exceptions []Exception
}

// Validate checks the spec offline, including compiling custom Rego.
func Validate(ctx context.Context, spec Spec) []Problem {
	var problems []Problem
	add := func(field, format string, args ...any) {
		problems = append(problems, Problem{Field: field, Message: fmt.Sprintf(format, args...)})
	}
	known := map[string]bool{}
	for _, control := range catalog {
		known[control.ID] = true
	}
	for _, id := range sortedKeys(spec.Controls) {
		field := "policy.controls." + id
		control, ok := lookup(id)
		if !ok {
			add(field, "unknown control; see the baseline catalog")
			continue
		}
		for _, name := range sortedKeys(spec.Controls[id].Parameters) {
			value := spec.Controls[id].Parameters[name]
			parameter, ok := control.Parameters[name]
			switch {
			case !ok:
				add(field+".parameters."+name, "unknown parameter")
			case value < parameter.Min || value > parameter.Max:
				add(field+".parameters."+name, "must be between %d and %d", parameter.Min, parameter.Max)
			}
		}
		validateSelector(add, field+".repositories", spec.Controls[id].Repositories)
	}
	if len(spec.Custom) > maxCustomControls {
		add("policy.custom", "at most %d custom controls", maxCustomControls)
	}
	for i, custom := range spec.Custom {
		field := fmt.Sprintf("policy.custom[%d]", i)
		switch {
		case !idPattern.MatchString(custom.ID):
			add(field+".id", "must be lowercase letters, digits, and hyphens")
		case known[custom.ID]:
			add(field+".id", "duplicates control %q", custom.ID)
		}
		known[custom.ID] = true
		if custom.Title == "" {
			add(field+".title", "is required")
		}
		if !slices.Contains(severities, custom.Severity) {
			add(field+".severity", "must be low, medium, or high")
		}
		if _, err := policy.Compile(ctx, custom.Rego, policy.DefaultLimits()); err != nil {
			add(field+".rego", "%v", err)
		}
		validateSelector(add, field+".repositories", custom.Repositories)
	}
	if len(spec.Exceptions) > maxExceptions {
		add("policy.exceptions", "at most %d exceptions", maxExceptions)
	}
	for i, exception := range spec.Exceptions {
		field := fmt.Sprintf("policy.exceptions[%d]", i)
		if !known[exception.Control] {
			add(field+".control", "unknown control %q", exception.Control)
		}
		if !repositoryPattern.MatchString(exception.Repository) {
			add(field+".repository", "must be a repository name without the organization")
		}
		if exception.Reason == "" || len(exception.Reason) > maxReasonBytes {
			add(field+".reason", "is required and at most %d bytes", maxReasonBytes)
		}
		if exception.Expires.IsZero() {
			add(field+".expires", "is required (YYYY-MM-DD)")
		}
		if exception.Reference != "" {
			if parsed, err := url.Parse(exception.Reference); err != nil || parsed.Scheme != "https" || parsed.Host == "" {
				add(field+".reference", "must be an https URL")
			}
		}
	}
	return problems
}

func validateSelector(add func(string, string, ...any), field string, selector Selector) {
	for _, pattern := range slices.Concat(selector.Include, selector.Exclude) {
		if _, err := path.Match(pattern, ""); err != nil || pattern == "" {
			add(field, "invalid repository pattern %q", pattern)
		}
	}
	for _, visibility := range selector.Visibility {
		if !slices.Contains(visibilities, visibility) {
			add(field+".visibility", "must be public, private, or internal")
		}
	}
}

// Compile validates the spec and prepares every enabled control.
func Compile(ctx context.Context, spec Spec) (*Set, error) {
	if problems := Validate(ctx, spec); len(problems) > 0 {
		return nil, fmt.Errorf("invalid policy: %s: %s", problems[0].Field, problems[0].Message)
	}
	set := &Set{exceptions: spec.Exceptions}
	for _, control := range catalog {
		override := spec.Controls[control.ID]
		enabled := control.Enabled
		if override.Enabled != nil {
			enabled = *override.Enabled
		}
		if !enabled {
			continue
		}
		module, err := modules.ReadFile("controls/" + control.ID + ".rego")
		if err != nil {
			return nil, fmt.Errorf("baseline control %s: %w", control.ID, err)
		}
		parameters := map[string]int{}
		for name, parameter := range control.Parameters {
			parameters[name] = parameter.Default
		}
		for name, value := range override.Parameters {
			parameters[name] = value
		}
		info := ControlInfo{ID: control.ID, Title: control.Title, Description: control.Description,
			Severity: control.Severity, Source: "baseline", Reference: control.Reference, Parameters: parameters}
		if err := set.add(ctx, info, string(module), override.Repositories); err != nil {
			return nil, err
		}
	}
	for _, custom := range spec.Custom {
		info := ControlInfo{ID: custom.ID, Title: custom.Title, Description: custom.Description,
			Severity: custom.Severity, Source: "custom", Parameters: custom.Parameters}
		if err := set.add(ctx, info, custom.Rego, custom.Repositories); err != nil {
			return nil, err
		}
	}
	return set, nil
}

func (s *Set) add(ctx context.Context, info ControlInfo, module string, selector Selector) error {
	evaluator, err := policy.Compile(ctx, module, policy.DefaultLimits())
	if err != nil {
		return fmt.Errorf("control %s: %w", info.ID, err)
	}
	s.controls = append(s.controls, compiled{info: info, selector: selector, evaluator: evaluator})
	return nil
}

// Controls lists the enabled controls in evaluation order.
func (s *Set) Controls() []ControlInfo {
	result := make([]ControlInfo, 0, len(s.controls))
	for _, control := range s.controls {
		result = append(result, control.info)
	}
	return result
}

// Evaluate returns one finding per in-scope control. A control that fails to
// evaluate yields an error finding instead of aborting the collection.
func (s *Set) Evaluate(ctx context.Context, repository facts.Repository, now time.Time) []Finding {
	findings := make([]Finding, 0, len(s.controls))
	for _, control := range s.controls {
		if !control.selector.matches(repository) {
			continue
		}
		finding := Finding{Control: control.info.ID}
		if repository.Archived && !control.selector.IncludeArchived {
			finding.Status, finding.Reason = policy.StatusNotApplicable, "Archived repository"
			findings = append(findings, finding)
			continue
		}
		input, err := json.Marshal(map[string]any{"repository": repository, "parameters": control.info.Parameters})
		var result policy.Result
		if err == nil {
			result, err = control.evaluator.Evaluate(ctx, input)
		}
		if err != nil {
			result = policy.Result{Status: policy.StatusError, Reason: truncate(err.Error())}
		}
		finding.Status, finding.Reason = result.Status, result.Reason
		s.applyException(&finding, repository.Name, now)
		findings = append(findings, finding)
	}
	return findings
}

func (s *Set) applyException(finding *Finding, repository string, now time.Time) {
	for _, exception := range s.exceptions {
		if exception.Control != finding.Control || exception.Repository != repository {
			continue
		}
		active := now.Before(exception.Expires.AddDate(0, 0, 1))
		finding.Exception = &AppliedException{Reason: exception.Reason, Expires: exception.Expires.String(),
			Reference: exception.Reference, Active: active}
		if active && (finding.Status == policy.StatusFail || finding.Status == policy.StatusUnknown) {
			finding.Status = StatusExcepted
		}
		return
	}
}

func (selector Selector) matches(repository facts.Repository) bool {
	if len(selector.Visibility) > 0 && !slices.Contains(selector.Visibility, repository.Visibility) {
		return false
	}
	matchAny := func(patterns []string) bool {
		for _, pattern := range patterns {
			if ok, err := path.Match(pattern, repository.Name); err == nil && ok {
				return true
			}
		}
		return false
	}
	return (len(selector.Include) == 0 || matchAny(selector.Include)) && !matchAny(selector.Exclude)
}

func lookup(id string) (Control, bool) {
	for _, control := range catalog {
		if control.ID == id {
			return control, true
		}
	}
	return Control{}, false
}

func sortedKeys[V any](values map[string]V) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}

func truncate(value string) string {
	if len(value) > maxReasonBytes {
		return value[:maxReasonBytes]
	}
	return value
}
