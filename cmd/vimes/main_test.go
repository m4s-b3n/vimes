package main

import (
	"bytes"
	"context"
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
