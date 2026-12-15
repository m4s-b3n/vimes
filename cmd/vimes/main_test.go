package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/m4s-b3n/vimes/internal/insights"
)

func TestSnapshotIgnoresInventoryDatabaseEnvironment(t *testing.T) {
	lookupEnv := func(name string) (string, bool) {
		if name == "VIMES_DATABASE_URL_FILE" {
			return "/run/secrets/database-url", true
		}
		return "", false
	}
	err := run(context.Background(), []string{"snapshot"}, &bytes.Buffer{}, &bytes.Buffer{}, lookupEnv)
	if err == nil || !strings.Contains(err.Error(), "organization is required") {
		t.Fatalf("run() error = %v, want organization validation before network access", err)
	}
}

func TestInventoryRetentionRequiresPersistence(t *testing.T) {
	err := run(
		context.Background(),
		[]string{"inventory", "--retention", "48h"},
		&bytes.Buffer{},
		&bytes.Buffer{},
		func(string) (string, bool) { return "", false },
	)
	if err == nil || !strings.Contains(err.Error(), "--retention requires inventory persistence") {
		t.Fatalf("run() error = %v, want a persistence requirement", err)
	}
}

func TestValidateReportsStructuredErrorsOffline(t *testing.T) {
	path := t.TempDir() + "/vimes.yaml"
	if err := os.WriteFile(path, []byte("apiVersion: vimes.dev/v1alpha1\nkind: Configuration\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	err := run(context.Background(), []string{"validate", "--config", path}, &out, &bytes.Buffer{}, nil)
	if err == nil || !strings.Contains(out.String(), `"valid":false`) || !strings.Contains(out.String(), `"field":"github.app.id"`) {
		t.Fatalf("err=%v out=%s", err, out.String())
	}
	out.Reset()
	if err := run(context.Background(), []string{"validate", "--config", "../../examples/configuration/vimes.yaml"}, &out, &bytes.Buffer{}, nil); err != nil ||
		!strings.Contains(out.String(), `"digest":"sha256:`) {
		t.Fatalf("err=%v out=%s", err, out.String())
	}
}

func TestCollectAcceptsOnlyTheConfigurationBundle(t *testing.T) {
	err := run(context.Background(), []string{"collect", "--org", "x"}, &bytes.Buffer{}, &bytes.Buffer{}, nil)
	if err == nil {
		t.Fatal("collect must reject flags that would override the bundle")
	}
}

func TestEvaluatePreviewsPolicyAgainstExportedFactsOffline(t *testing.T) {
	dir := t.TempDir()
	bundle := `apiVersion: vimes.dev/v1alpha1
kind: Configuration
github:
  organization: o
  app: {id: 1, privateKeyFile: /secrets/key.pem}
storage:
  databaseURLFile: /secrets/url
policy:
  controls:
    approvals-required: {parameters: {minApprovals: 2}}
`
	facts := `{"apiVersion":"vimes.dev/findings/v1alpha1","organization":"o","repositories":[
  {"repository":"o/r","observed_at":"2026-12-15T00:00:00Z","facts":{"apiVersion":"vimes.dev/facts/v1alpha1",
   "name":"r","visibility":"private","default_branch":"main","branch":{"required_approvals":1},"actions":{}},"findings":[]}]}`
	for name, body := range map[string]string{"vimes.yaml": bundle, "facts.json": facts} {
		if err := os.WriteFile(dir+"/"+name, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var out bytes.Buffer
	if err := run(context.Background(), []string{"evaluate", "--config", dir + "/vimes.yaml", "--facts", dir + "/facts.json"}, &out, &bytes.Buffer{}, nil); err != nil {
		t.Fatal(err)
	}
	var document insights.Findings
	if err := json.Unmarshal(out.Bytes(), &document); err != nil {
		t.Fatal(err)
	}
	for _, finding := range document.Repositories[0].Findings {
		if finding.Control == "approvals-required" && finding.Status != "fail" {
			t.Fatalf("one approval must fail a two-approval policy: %+v", finding)
		}
	}
	if document.Baseline == "" || len(document.Controls) == 0 {
		t.Fatalf("document must name the baseline and controls: %s", out.String())
	}
}
