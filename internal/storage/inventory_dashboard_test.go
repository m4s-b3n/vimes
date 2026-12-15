package storage

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

type dashboardQuery struct {
	RawSQL string `json:"rawSql"`
}

type inventoryDashboard struct {
	Panels []struct {
		Targets []dashboardQuery `json:"targets"`
	} `json:"panels"`
	Templating struct {
		List []struct {
			Name string `json:"name"`
		} `json:"list"`
	} `json:"templating"`
}

func TestInventoryDashboardUsesReadOnlyViewsAndEscapedOrganization(t *testing.T) {
	dashboard := readInventoryDashboard(t)
	if len(dashboard.Panels) == 0 {
		t.Fatal("inventory dashboard has no panels")
	}
	hasOrganizationVariable := false
	for _, variable := range dashboard.Templating.List {
		if variable.Name == "organization" {
			hasOrganizationVariable = true
		}
	}
	if !hasOrganizationVariable {
		t.Fatal("inventory dashboard has no organization selector")
	}
	for _, panel := range dashboard.Panels {
		for _, target := range panel.Targets {
			query := strings.ToLower(target.RawSQL)
			if !strings.Contains(query, "vimes_inventory_history") &&
				!strings.Contains(query, "vimes_repository_history") {
				t.Errorf("dashboard query does not use a reporting view: %q", target.RawSQL)
			}
			if strings.Contains(query, "inventory_observations") ||
				strings.Contains(query, "repository_observations") {
				t.Errorf("dashboard query accesses a base table: %q", target.RawSQL)
			}
			if !strings.Contains(target.RawSQL, "${organization:sqlstring}") {
				t.Errorf("dashboard query does not safely interpolate organization: %q", target.RawSQL)
			}
		}
	}
}

func TestGrafanaProvisioningUsesExternalSecretsAndTLS(t *testing.T) {
	var datasourceConfig struct {
		DataSources []struct {
			UID            string            `yaml:"uid"`
			User           string            `yaml:"user"`
			JSONData       map[string]string `yaml:"jsonData"`
			SecureJSONData map[string]string `yaml:"secureJsonData"`
		} `yaml:"datasources"`
	}
	unmarshalProvisioningFile(t, "provisioning/datasources/vimes.yaml", &datasourceConfig)
	if len(datasourceConfig.DataSources) != 1 {
		t.Fatalf("datasource count = %d, want 1", len(datasourceConfig.DataSources))
	}
	datasource := datasourceConfig.DataSources[0]
	if datasource.UID != "vimes-postgres" {
		t.Fatalf("datasource UID = %q, want vimes-postgres", datasource.UID)
	}
	if datasource.User != "$VIMES_GRAFANA_DB_USER" ||
		datasource.SecureJSONData["password"] != "$VIMES_GRAFANA_DB_PASSWORD" {
		t.Fatal("Grafana database credentials must be external environment references")
	}
	if datasource.JSONData["sslmode"] != "verify-full" {
		t.Fatalf("Grafana PostgreSQL TLS mode = %q, want verify-full", datasource.JSONData["sslmode"])
	}

	var dashboardConfig struct {
		Providers []struct {
			Name    string `yaml:"name"`
			Options struct {
				Path string `yaml:"path"`
			} `yaml:"options"`
		} `yaml:"providers"`
	}
	unmarshalProvisioningFile(t, "provisioning/dashboards/vimes.yaml", &dashboardConfig)
	if len(dashboardConfig.Providers) != 1 ||
		dashboardConfig.Providers[0].Name != "Vimes" ||
		dashboardConfig.Providers[0].Options.Path != "/etc/grafana/dashboards/vimes" {
		t.Fatal("Grafana dashboard provisioning does not point at the Vimes dashboard directory")
	}
}

func executeInventoryDashboardQueries(t *testing.T, db *Database, organization string) {
	t.Helper()
	dashboard := readInventoryDashboard(t)
	quotedOrganization := "'" + strings.ReplaceAll(organization, "'", "''") + "'"
	for _, panel := range dashboard.Panels {
		for _, target := range panel.Targets {
			query := strings.ReplaceAll(target.RawSQL, "${organization:sqlstring}", quotedOrganization)
			query = strings.ReplaceAll(query, "$__timeFilter(observed_at)", "observed_at >= now() - interval '30 days'")
			rows, err := db.db.QueryContext(context.Background(), query)
			if err != nil {
				t.Errorf("execute inventory dashboard query: %v\n%s", err, query)
				continue
			}
			for rows.Next() {
			}
			if err := rows.Err(); err != nil {
				t.Errorf("read inventory dashboard query results: %v", err)
			}
			if err := rows.Close(); err != nil {
				t.Errorf("close inventory dashboard query rows: %v", err)
			}
		}
	}
}

func unmarshalProvisioningFile(t *testing.T, relativePath string, target any) {
	t.Helper()
	path := filepath.Join("..", "..", "deploy", "grafana", relativePath)
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read Grafana provisioning file: %v", err)
	}
	if err := yaml.Unmarshal(content, target); err != nil {
		t.Fatalf("decode Grafana provisioning YAML: %v", err)
	}
}

func readInventoryDashboard(t *testing.T) inventoryDashboard {
	t.Helper()
	path := filepath.Join("..", "..", "deploy", "grafana", "dashboards", "inventory.json")
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read inventory dashboard: %v", err)
	}
	var dashboard inventoryDashboard
	if err := json.Unmarshal(content, &dashboard); err != nil {
		t.Fatalf("decode inventory dashboard JSON: %v", err)
	}
	return dashboard
}
