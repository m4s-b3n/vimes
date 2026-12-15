package config

import (
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/m4s-b3n/vimes/internal/baseline"
)

const valid = `apiVersion: vimes.dev/v1alpha1
kind: Configuration
github:
  organization: my-org
  app: {id: 1, privateKeyFile: /secrets/key.pem}
storage:
  databaseURLFile: /secrets/url
`

func TestLoadAppliesDefaultsAndStableDigest(t *testing.T) {
	config, err := Load(strings.NewReader(valid))
	if err != nil {
		t.Fatal(err)
	}
	if config.Collection.RequestBudget != 400 || config.Collection.Timeout.Duration != 3*time.Minute ||
		config.Collection.Interval.Duration != 30*time.Minute ||
		config.Collection.ConditionalRequests || config.Storage.Retention.Duration != 720*time.Hour {
		t.Fatalf("defaults not applied: %+v", config)
	}
	explicit, err := Load(strings.NewReader(valid + "  retention: 720h\ncollection: {requestBudget: 400, conditionalRequests: false}\n"))
	if err != nil {
		t.Fatal(err)
	}
	if config.Digest() != explicit.Digest() || !strings.HasPrefix(config.Digest(), "sha256:") {
		t.Fatalf("equivalent bundles must share a digest: %s != %s", config.Digest(), explicit.Digest())
	}
}

func TestLoadRejectsServeIntervalOutsideBounds(t *testing.T) {
	for _, interval := range []string{"30s", "25h"} {
		_, err := Load(strings.NewReader(valid + "collection: {interval: " + interval + "}\n"))
		if err == nil || !strings.Contains(err.Error(), "collection.interval") {
			t.Errorf("interval %s: error = %v, want collection.interval validation", interval, err)
		}
	}
}

func TestLoadValidatesOTLPEndpointAndHeadersFile(t *testing.T) {
	input := valid + `telemetry:
  otlp:
    endpoint: https://collector.example/v1/metrics
    headersFile: /secrets/otlp/headers
`
	config, err := Load(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	if config.Telemetry.OTLP.Endpoint != "https://collector.example/v1/metrics" ||
		config.Telemetry.OTLP.HeadersFile != "/secrets/otlp/headers" {
		t.Fatalf("OTLP settings not loaded: %+v", config.Telemetry.OTLP)
	}
	for _, invalid := range []string{
		"not-a-url",
		"https://user:password@collector.example/v1/metrics",
		"https://collector.example/v1/metrics?token=secret",
	} {
		t.Run(invalid, func(t *testing.T) {
			bundle := valid + "telemetry:\n  otlp:\n    endpoint: " + invalid + "\n"
			if _, err := Load(strings.NewReader(bundle)); err == nil {
				t.Fatal("expected endpoint validation error")
			}
		})
	}
	if _, err := Load(strings.NewReader(valid + "telemetry:\n  otlp:\n    headersFile: relative/headers\n")); err == nil {
		t.Fatal("expected headers file path validation error")
	}
}

func TestLoadRejectsUnsafeOrAmbiguousBundles(t *testing.T) {
	tests := map[string]string{
		"unknown field":    valid + "extra: true\n",
		"duplicate key":    valid + "kind: Configuration\n",
		"two documents":    valid + "---\n" + valid,
		"numeric duration": valid + "  retention: 720\n",
		"inline secret":    strings.Replace(valid, "/secrets/url", "postgres://u:p@db/vimes", 1),
		"relative path":    strings.Replace(valid, "/secrets/key.pem", "key.pem", 1),
		"bad budget":       valid + "collection: {requestBudget: 5000}\n",
		"wrong version":    strings.Replace(valid, "v1alpha1", "v1", 1),
		"empty":            "",
	}
	for name, input := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := Load(strings.NewReader(input)); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
}

func TestValidationReportsEveryField(t *testing.T) {
	_, err := Load(strings.NewReader("apiVersion: x\nkind: y\n"))
	var validation *ValidationError
	if !errors.As(err, &validation) {
		t.Fatalf("want ValidationError, got %v", err)
	}
	var fields []string
	for _, problem := range validation.Errors {
		fields = append(fields, problem.Field)
	}
	for _, want := range []string{"apiVersion", "kind", "github.organization", "github.app.id", "github.app.privateKeyFile", "storage.databaseURLFile"} {
		if !slices.Contains(fields, want) {
			t.Errorf("missing error for %s in %v", want, fields)
		}
	}
}

func TestExampleBundleIsValid(t *testing.T) {
	file, err := os.Open("../../examples/configuration/vimes.yaml")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := file.Close(); err != nil {
			t.Error(err)
		}
	})
	if _, err := Load(file); err != nil {
		t.Fatal(err)
	}
}

func TestSchemaMatchesGoTypes(t *testing.T) {
	raw, err := os.ReadFile("../../schemas/configuration.v1alpha1.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	var schema map[string]any
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	compare(t, "", schema, reflect.TypeOf(Configuration{}))
}

func TestSchemaListsCatalogControls(t *testing.T) {
	raw, err := os.ReadFile("../../schemas/configuration.v1alpha1.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	var schema struct {
		Properties struct {
			Policy struct {
				Properties struct {
					Controls struct {
						Properties map[string]any `json:"properties"`
					} `json:"controls"`
				} `json:"properties"`
			} `json:"policy"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	var want, got []string
	for _, control := range baseline.Catalog() {
		want = append(want, control.ID)
	}
	for id := range schema.Properties.Policy.Properties.Controls.Properties {
		got = append(got, id)
	}
	slices.Sort(want)
	slices.Sort(got)
	if !slices.Equal(want, got) {
		t.Fatalf("schema controls %v, catalog %v", got, want)
	}
}

func compare(t *testing.T, path string, schema map[string]any, typ reflect.Type) {
	t.Helper()
	properties, _ := schema["properties"].(map[string]any)
	if schema["additionalProperties"] != false {
		t.Errorf("%s: schema must reject unknown fields", path)
	}
	var fields []string
	for i := range typ.NumField() {
		field := typ.Field(i)
		name := field.Tag.Get("yaml")
		fields = append(fields, name)
		child, ok := properties[name].(map[string]any)
		if !ok {
			t.Errorf("%s.%s: missing from schema", path, name)
			continue
		}
		if field.Type.Kind() == reflect.Struct && field.Type != reflect.TypeOf(Duration{}) {
			compare(t, path+"."+name, child, field.Type)
		}
	}
	for name := range properties {
		if !slices.Contains(fields, name) {
			t.Errorf("%s.%s: in schema but not accepted by Go", path, name)
		}
	}
}
