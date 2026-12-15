package main

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"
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
