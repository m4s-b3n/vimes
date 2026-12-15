package storage

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

type dashboard struct {
	UID    string `json:"uid"`
	Panels []struct {
		Title   string `json:"title"`
		Targets []struct {
			RawSQL string `json:"rawSql"`
		} `json:"targets"`
	} `json:"panels"`
	Templating struct {
		List []struct {
			Name  string `json:"name"`
			Query string `json:"query"`
		} `json:"list"`
	} `json:"templating"`
}

var (
	dashboardRelation = regexp.MustCompile(`(?i)\b(?:from|join)\s+([a-z_][a-z0-9_.]*)`)
	grantedView       = regexp.MustCompile(`public\.(vimes_[a-z_]+)`)
	notRelation       = regexp.MustCompile(`(?i)'[^']*'|"[^"]*"|extract\(\s*\w+\s+from`)
	timeFilter        = regexp.MustCompile(`\$__timeFilter\(([a-z_]+)\)`)
	timeGroup         = regexp.MustCompile(`\$__timeGroupAlias\(([a-z_]+), \$__interval\)`)
)

// Every dashboard query must read only views granted to the reporting role
// and filter by the escaped organization variable.
func TestDashboardsUseGrantedViewsAndEscapedOrganization(t *testing.T) {
	grantSQL, err := os.ReadFile(filepath.Join("..", "..", "deploy", "postgres", "reporting-role.sql"))
	if err != nil {
		t.Fatal(err)
	}
	granted := map[string]bool{"jobs": true}
	for _, match := range grantedView.FindAllStringSubmatch(string(grantSQL), -1) {
		granted[match[1]] = true
	}
	dashboards := readDashboards(t)
	if len(dashboards) < 5 {
		t.Fatalf("found %d dashboards, want at least 5", len(dashboards))
	}
	for name, dashboard := range dashboards {
		if len(dashboard.Templating.List) != 1 || dashboard.Templating.List[0].Name != "organization" {
			t.Errorf("%s: want exactly one organization variable", name)
		}
		queries := []string{}
		for _, variable := range dashboard.Templating.List {
			queries = append(queries, variable.Query)
		}
		for _, panel := range dashboard.Panels {
			if len(panel.Targets) == 0 {
				t.Errorf("%s/%s: panel has no query", name, panel.Title)
			}
			for _, target := range panel.Targets {
				if !strings.Contains(target.RawSQL, "${organization:sqlstring}") {
					t.Errorf("%s/%s: query does not filter by the escaped organization", name, panel.Title)
				}
				queries = append(queries, target.RawSQL)
			}
		}
		for _, query := range queries {
			for _, relation := range dashboardRelation.FindAllStringSubmatch(notRelation.ReplaceAllString(query, ""), -1) {
				if !granted[strings.ToLower(relation[1])] {
					t.Errorf("%s: query reads %q, which the reporting role cannot read", name, relation[1])
				}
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

// executeDashboardQueries runs every query of the named dashboards with
// Grafana macros expanded, proving the SQL matches the current views.
func executeDashboardQueries(t *testing.T, db *Database, organization string, names ...string) {
	t.Helper()
	dashboards := readDashboards(t)
	quotedOrganization := "'" + strings.ReplaceAll(organization, "'", "''") + "'"
	for _, name := range names {
		dashboard, found := dashboards[name]
		if !found {
			t.Fatalf("dashboard %s not found", name)
		}
		for _, panel := range dashboard.Panels {
			for _, target := range panel.Targets {
				query := strings.ReplaceAll(target.RawSQL, "${organization:sqlstring}", quotedOrganization)
				query = timeFilter.ReplaceAllString(query, "$1 >= now() - interval '30 days'")
				query = timeGroup.ReplaceAllString(query, "date_trunc('hour', $1) AS time")
				rows, err := db.db.QueryContext(context.Background(), query)
				if err != nil {
					t.Errorf("%s/%s: %v\n%s", name, panel.Title, err, query)
					continue
				}
				for rows.Next() {
				}
				if err := rows.Err(); err != nil {
					t.Errorf("%s/%s: %v", name, panel.Title, err)
				}
				rows.Close()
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

func readDashboards(t *testing.T) map[string]dashboard {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join("..", "..", "deploy", "grafana", "dashboards", "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	dashboards := map[string]dashboard{}
	for _, path := range paths {
		content, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var parsed dashboard
		if err := json.Unmarshal(content, &parsed); err != nil {
			t.Fatalf("decode %s: %v", path, err)
		}
		dashboards[strings.TrimSuffix(filepath.Base(path), ".json")] = parsed
	}
	return dashboards
}
