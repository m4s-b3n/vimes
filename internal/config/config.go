// Package config loads and validates the versioned Vimes configuration bundle.
//
// Validation is offline: it never reads referenced secret files or contacts
// GitHub or PostgreSQL. Secrets are referenced by file path only.
package config

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/m4s-b3n/vimes/internal/baseline"
)

const (
	APIVersion = "vimes.dev/v1alpha1"
	Kind       = "Configuration"

	maxBundleBytes = 256 << 10
)

var organizationPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,38}$`)

type Configuration struct {
	APIVersion string        `yaml:"apiVersion" json:"apiVersion"`
	Kind       string        `yaml:"kind" json:"kind"`
	GitHub     GitHub        `yaml:"github" json:"github"`
	Collection Collection    `yaml:"collection" json:"collection"`
	Storage    Storage       `yaml:"storage" json:"storage"`
	Policy     baseline.Spec `yaml:"policy" json:"policy,omitzero"`
	Telemetry  Telemetry     `yaml:"telemetry" json:"telemetry,omitzero"`
}

type GitHub struct {
	Organization string `yaml:"organization" json:"organization"`
	App          App    `yaml:"app" json:"app"`
}

type App struct {
	ID             int64  `yaml:"id" json:"id"`
	PrivateKeyFile string `yaml:"privateKeyFile" json:"privateKeyFile"`
}

type Collection struct {
	RequestBudget       int      `yaml:"requestBudget" json:"requestBudget"`
	Timeout             Duration `yaml:"timeout" json:"timeout"`
	Interval            Duration `yaml:"interval" json:"interval"`
	ReadBranchMetadata  bool     `yaml:"readBranchMetadata" json:"readBranchMetadata"`
	ConditionalRequests bool     `yaml:"conditionalRequests" json:"conditionalRequests"`
}

type Storage struct {
	DatabaseURLFile string   `yaml:"databaseURLFile" json:"databaseURLFile"`
	Retention       Duration `yaml:"retention" json:"retention"`
}

type Telemetry struct {
	OTLP OTLP `yaml:"otlp" json:"otlp"`
}

type OTLP struct {
	Endpoint    string `yaml:"endpoint" json:"endpoint"`
	HeadersFile string `yaml:"headersFile" json:"headersFile"`
}

// Duration accepts Go duration strings such as "3m" or "720h".
type Duration struct{ time.Duration }

func (d *Duration) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind != yaml.ScalarNode || node.Tag != "!!str" {
		return fmt.Errorf("line %d: duration must be a string such as \"720h\"", node.Line)
	}
	value, err := time.ParseDuration(node.Value)
	if err != nil {
		return fmt.Errorf("line %d: invalid duration %q", node.Line, node.Value)
	}
	d.Duration = value
	return nil
}

func (d Duration) MarshalJSON() ([]byte, error) {
	return json.Marshal(d.String())
}

// FieldError identifies one invalid field by its YAML path.
type FieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// ValidationError lists every problem found in a bundle.
type ValidationError struct {
	Errors []FieldError `json:"errors"`
}

func (e *ValidationError) Error() string {
	parts := make([]string, 0, len(e.Errors))
	for _, fieldErr := range e.Errors {
		parts = append(parts, fieldErr.Field+": "+fieldErr.Message)
	}
	return "invalid configuration: " + strings.Join(parts, "; ")
}

// Load parses one YAML document strictly, applies defaults, and validates it.
func Load(reader io.Reader) (Configuration, error) {
	raw, err := io.ReadAll(io.LimitReader(reader, maxBundleBytes+1))
	if err != nil {
		return Configuration{}, fmt.Errorf("read configuration: %w", err)
	}
	if len(raw) > maxBundleBytes {
		return Configuration{}, fmt.Errorf("configuration exceeds %d bytes", maxBundleBytes)
	}
	decoder := yaml.NewDecoder(bytes.NewReader(raw))
	decoder.KnownFields(true)
	var config Configuration
	if err := decoder.Decode(&config); err != nil {
		if errors.Is(err, io.EOF) {
			return Configuration{}, errors.New("configuration is empty")
		}
		return Configuration{}, fmt.Errorf("parse configuration: %w", err)
	}
	var extra yaml.Node
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return Configuration{}, errors.New("configuration must contain exactly one YAML document")
	}
	config.applyDefaults()
	if err := config.Validate(); err != nil {
		return Configuration{}, err
	}
	return config, nil
}

func (c *Configuration) applyDefaults() {
	if c.Collection.RequestBudget == 0 {
		c.Collection.RequestBudget = 400
	}
	if c.Collection.Timeout.Duration == 0 {
		c.Collection.Timeout.Duration = 3 * time.Minute
	}
	if c.Collection.Interval.Duration == 0 {
		c.Collection.Interval.Duration = 30 * time.Minute
	}
	if c.Storage.Retention.Duration == 0 {
		c.Storage.Retention.Duration = 30 * 24 * time.Hour
	}
}

func (c Configuration) Validate() error {
	var problems []FieldError
	add := func(field, message string) {
		problems = append(problems, FieldError{Field: field, Message: message})
	}
	if c.APIVersion != APIVersion {
		add("apiVersion", "must be "+APIVersion)
	}
	if c.Kind != Kind {
		add("kind", "must be "+Kind)
	}
	if !organizationPattern.MatchString(c.GitHub.Organization) {
		add("github.organization", "must be a GitHub organization login")
	}
	if c.GitHub.App.ID <= 0 {
		add("github.app.id", "must be a positive GitHub App ID")
	}
	checkSecretFile(add, "github.app.privateKeyFile", c.GitHub.App.PrivateKeyFile)
	checkSecretFile(add, "storage.databaseURLFile", c.Storage.DatabaseURLFile)
	if c.Collection.RequestBudget < 1 || c.Collection.RequestBudget > 2000 {
		add("collection.requestBudget", "must be between 1 and 2000")
	}
	if c.Collection.Timeout.Duration < 30*time.Second || c.Collection.Timeout.Duration > 30*time.Minute {
		add("collection.timeout", "must be between 30s and 30m")
	}
	if c.Collection.Interval.Duration < time.Minute || c.Collection.Interval.Duration > 24*time.Hour {
		add("collection.interval", "must be between 1m and 24h")
	}
	if c.Storage.Retention.Duration < time.Hour || c.Storage.Retention.Duration > 366*24*time.Hour {
		add("storage.retention", "must be between 1h and 8784h")
	}
	if endpoint := strings.TrimSpace(c.Telemetry.OTLP.Endpoint); endpoint != "" {
		parsed, err := url.Parse(endpoint)
		if err != nil || parsed.Host == "" || (parsed.Scheme != "https" && parsed.Scheme != "http") ||
			parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
			add("telemetry.otlp.endpoint", "must be an absolute http(s) URL without user info, query, or fragment")
		}
	} else if c.Telemetry.OTLP.HeadersFile != "" {
		add("telemetry.otlp.headersFile", "requires telemetry.otlp.endpoint")
	}
	if c.Telemetry.OTLP.HeadersFile != "" {
		if strings.ContainsAny(c.Telemetry.OTLP.HeadersFile, "\n\r") ||
			!filepath.IsAbs(c.Telemetry.OTLP.HeadersFile) || filepath.Clean(c.Telemetry.OTLP.HeadersFile) != c.Telemetry.OTLP.HeadersFile {
			add("telemetry.otlp.headersFile", "must be a clean absolute file path")
		}
	}
	for _, problem := range baseline.Validate(context.Background(), c.Policy) {
		add(problem.Field, problem.Message)
	}
	if len(problems) > 0 {
		return &ValidationError{Errors: problems}
	}
	return nil
}

// checkSecretFile accepts only an absolute path, so a secret value pasted into
// the bundle is rejected instead of being stored as configuration.
func checkSecretFile(add func(string, string), field, path string) {
	switch {
	case path == "":
		add(field, "is required")
	case strings.ContainsAny(path, "\n\r") || strings.Contains(path, "://") || strings.Contains(path, "-----BEGIN"):
		add(field, "must reference a file, not contain a secret value")
	case !filepath.IsAbs(path) || filepath.Clean(path) != path:
		add(field, "must be a clean absolute file path")
	}
}

// Digest identifies the effective configuration, including defaults.
func (c Configuration) Digest() string {
	canonical, err := json.Marshal(c)
	if err != nil {
		panic(fmt.Sprintf("encode configuration: %v", err))
	}
	sum := sha256.Sum256(canonical)
	return "sha256:" + hex.EncodeToString(sum[:])
}
