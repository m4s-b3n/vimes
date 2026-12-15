package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/m4s-b3n/vimes/internal/githubclient"
	"github.com/m4s-b3n/vimes/internal/insights"
	"github.com/m4s-b3n/vimes/internal/storage"
)

const inventorySchema = "vimes.github.inventory.v1alpha1"
const defaultObservationRetention = 30 * 24 * time.Hour

type inventoryDocument struct {
	APIVersion   string                    `json:"api_version"`
	Organization string                    `json:"organization"`
	ObservedAt   time.Time                 `json:"observed_at"`
	Complete     bool                      `json:"complete"`
	Pages        int                       `json:"pages"`
	Repositories []githubclient.Repository `json:"repositories"`
}

func main() {
	if err := run(context.Background(), os.Args[1:], os.Stdout, os.Stderr, os.LookupEnv); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, out, errOut io.Writer, lookupEnv func(string) (string, bool)) (runErr error) {
	if len(args) == 0 || (args[0] != "inventory" && args[0] != "snapshot" && args[0] != "migrate" && args[0] != "collect") {
		return errors.New("usage: vimes {inventory|snapshot|migrate|collect} [--org ORGANIZATION] [--app-id ID] [--key-file PATH] [--database-url-file PATH]")
	}
	command := args[0]

	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	flags.SetOutput(errOut)
	organization := flags.String("org", envValue(lookupEnv, "GITHUB_ORGANIZATION"), "GitHub organization")
	appIDValue := flags.String("app-id", envValue(lookupEnv, "GITHUB_APP_ID"), "GitHub App ID")
	privateKeyPath := flags.String("key-file", envValue(lookupEnv, "GITHUB_APP_KEY_PATH"), "GitHub App private-key file")
	databaseURLDefault := ""
	if command != "snapshot" {
		databaseURLDefault = envValue(lookupEnv, "VIMES_DATABASE_URL_FILE")
	}
	databaseURLPath := flags.String("database-url-file", databaseURLDefault, "PostgreSQL connection URL file")
	var retentionValue string
	if command == "inventory" || command == "collect" {
		flags.StringVar(&retentionValue, "retention", defaultObservationRetention.String(), "inventory retention duration (default 720h)")
	}
	var readBranch bool
	var requestBudget int
	if command == "collect" {
		flags.BoolVar(&readBranch, "read-branch-metadata", false, "use Contents: read to confirm an unprotected branch")
		flags.IntVar(&requestBudget, "request-budget", 400, "maximum GitHub requests per collection")
	}
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected positional arguments: %v", flags.Args())
	}
	if command == "collect" && (requestBudget < 1 || requestBudget > 2000) {
		return errors.New("request budget must be between 1 and 2000")
	}
	retentionSet := false
	flags.Visit(func(parsedFlag *flag.Flag) {
		if parsedFlag.Name == "retention" {
			retentionSet = true
		}
	})
	if command == "migrate" {
		databaseURL, err := readDatabaseURL(*databaseURLPath)
		if err != nil {
			return err
		}
		db, err := storage.Open(ctx, databaseURL)
		if err != nil {
			return err
		}
		defer func() {
			if closeErr := db.Close(); closeErr != nil {
				runErr = errors.Join(runErr, fmt.Errorf("close PostgreSQL connection: %w", closeErr))
			}
		}()
		return storage.Migrate(ctx, db)
	}
	var db *storage.Database
	retention := defaultObservationRetention
	if (*databaseURLPath != "" && command == "inventory") || command == "collect" {
		var err error
		retention, err = time.ParseDuration(retentionValue)
		if err != nil || retention <= 0 {
			return errors.New("inventory retention must be a positive Go duration, for example 720h")
		}
		databaseURL, err := readDatabaseURL(*databaseURLPath)
		if err != nil {
			return err
		}
		db, err = storage.Open(ctx, databaseURL)
		if err != nil {
			return err
		}
		defer func() {
			if closeErr := db.Close(); closeErr != nil {
				runErr = errors.Join(runErr, fmt.Errorf("close PostgreSQL connection: %w", closeErr))
			}
		}()
	} else if command == "snapshot" && *databaseURLPath != "" {
		return errors.New("--database-url-file is supported only by inventory and migrate")
	} else if retentionSet {
		return errors.New("--retention requires inventory persistence through --database-url-file")
	}
	if *organization == "" {
		return errors.New("organization is required; set GITHUB_ORGANIZATION or pass --org")
	}
	if *privateKeyPath == "" {
		return errors.New("private-key path is required; set GITHUB_APP_KEY_PATH or pass --key-file")
	}
	appID, err := strconv.ParseInt(*appIDValue, 10, 64)
	if err != nil || appID <= 0 {
		return errors.New("a positive GitHub App ID is required; set GITHUB_APP_ID or pass --app-id")
	}

	config := githubclient.Config{
		RequestBudget:      requestBudget,
		AppID:              appID,
		Organization:       *organization,
		PrivateKeyPath:     *privateKeyPath,
		ReadBranchMetadata: readBranch,
	}
	if command == "collect" {
		return collect(ctx, db, config, retention, out)
	}
	client, err := githubclient.New(ctx, config)
	if err != nil {
		return err
	}
	defer client.Close()

	if command == "snapshot" {
		snapshot, err := client.CollectSnapshot(ctx)
		if err != nil {
			return err
		}
		if err := json.NewEncoder(out).Encode(snapshot); err != nil {
			return fmt.Errorf("write GitHub snapshot: %w", err)
		}
		if !snapshot.CollectionComplete {
			return errors.New("snapshot is partial; inspect endpoint evidence and completeness fields in the output")
		}
		return nil
	}

	inventory, collectionErr := client.ListInstalledRepositories(ctx)
	document := inventoryDocument{
		APIVersion:   inventorySchema,
		Organization: *organization,
		ObservedAt:   time.Now().UTC(),
		Complete:     inventory.Complete,
		Pages:        inventory.Pages,
		Repositories: inventory.Repositories,
	}
	var persistenceErr error
	if db != nil {
		persistenceErr = db.SaveInventory(ctx, document.Organization, document.ObservedAt, inventory, retention)
	}
	if err := json.NewEncoder(out).Encode(document); err != nil {
		return fmt.Errorf("write inventory document: %w", err)
	}
	return errors.Join(collectionErr, persistenceErr)
}

func collect(ctx context.Context, db *storage.Database, config githubclient.Config, retention time.Duration, out io.Writer) (runErr error) {
	logger := slog.New(slog.NewJSONHandler(out, nil))
	id, err := db.StartInsights(ctx, config.Organization, retention)
	if err != nil {
		return err
	}
	state := "failed"
	var report insights.Report
	defer func() {
		finishCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		if err := db.FinishInsights(finishCtx, id, state, report); err != nil {
			runErr = errors.Join(runErr, err)
			state = "failed"
		}
		logger.Info("collection finished", "observation_id", id, "state", state, "repositories", len(report.Repositories), "jobs", len(report.Jobs))
	}()
	sweep, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	client, err := githubclient.New(sweep, config)
	if err != nil {
		return err
	}
	defer client.Close()
	snapshot, err := client.CollectInsights(sweep, config.ReadBranchMetadata)
	if err != nil {
		return err
	}
	report, err = insights.Build(ctx, snapshot)
	report.Requests = client.RequestsUsed()
	if err != nil {
		return err
	}
	inventory := githubclient.Inventory{Complete: snapshot.Repositories.Complete, Pages: snapshot.Repositories.Pages}
	if err := json.Unmarshal(snapshot.Repositories.Data, &inventory.Repositories); err != nil {
		return fmt.Errorf("decode collected inventory: %w", err)
	}
	if err := db.SaveInventory(ctx, config.Organization, snapshot.ObservedAt, inventory, retention); err != nil {
		return err
	}
	if !inventory.Complete {
		return errors.New("inventory incomplete; check endpoint coverage")
	}
	state = "partial"
	if snapshot.CollectionComplete {
		state = "complete"
	}
	return nil
}

func envValue(lookupEnv func(string) (string, bool), name string) string {
	value, _ := lookupEnv(name)
	return value
}

func readDatabaseURL(path string) (string, error) {
	if path == "" {
		return "", errors.New("database URL file is required; set VIMES_DATABASE_URL_FILE or pass --database-url-file")
	}
	value, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read PostgreSQL connection URL file: %w", err)
	}
	databaseURL := strings.TrimSpace(string(value))
	if databaseURL == "" {
		return "", errors.New("PostgreSQL connection URL file is empty")
	}
	return databaseURL, nil
}
