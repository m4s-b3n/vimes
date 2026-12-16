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
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/m4s-b3n/vimes/internal/baseline"
	"github.com/m4s-b3n/vimes/internal/config"
	"github.com/m4s-b3n/vimes/internal/githubclient"
	"github.com/m4s-b3n/vimes/internal/insights"
	"github.com/m4s-b3n/vimes/internal/storage"
)

const inventorySchema = "vimes.github.inventory.v1alpha1"
const defaultObservationRetention = 30 * 24 * time.Hour
const commandInventory = "inventory"
const commandEvaluate = "evaluate"
const commandFindings = "findings"
const commandMigrate = "migrate"
const commandPurge = "purge"
const commandSnapshot = "snapshot"
const commandServe = "serve"

const usage = `usage:
  vimes {validate|migrate|collect|serve|purge} --config FILE
  vimes findings --config FILE [--repository NAME]
  vimes evaluate --config FILE --facts FINDINGS_FILE
  vimes {inventory|snapshot} [--org ORGANIZATION] [--app-id ID] [--key-file PATH] [--database-url-file PATH]`

type inventoryDocument struct {
	APIVersion   string                    `json:"api_version"`
	Organization string                    `json:"organization"`
	ObservedAt   time.Time                 `json:"observed_at"`
	Complete     bool                      `json:"complete"`
	Pages        int                       `json:"pages"`
	Repositories []githubclient.Repository `json:"repositories"`
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, os.Args[1:], os.Stdout, os.Stderr, os.LookupEnv)
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, out, errOut io.Writer, lookupEnv func(string) (string, bool)) (runErr error) {
	if len(args) == 0 {
		return errors.New(usage)
	}
	command := args[0]
	switch command {
	case "validate", "collect", commandServe, commandPurge, commandFindings, commandEvaluate:
		return runWithConfig(ctx, command, args[1:], out, errOut)
	case commandInventory, commandSnapshot, commandMigrate:
	default:
		return errors.New(usage)
	}

	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	flags.SetOutput(errOut)
	var configPath string
	if command == commandMigrate {
		flags.StringVar(&configPath, "config", "", "Vimes configuration file; alternative to --database-url-file")
	}
	organization := flags.String("org", envValue(lookupEnv, "GITHUB_ORGANIZATION"), "GitHub organization")
	appIDValue := flags.String("app-id", envValue(lookupEnv, "GITHUB_APP_ID"), "GitHub App ID")
	privateKeyPath := flags.String("key-file", envValue(lookupEnv, "GITHUB_APP_KEY_PATH"), "GitHub App private-key file")
	databaseURLDefault := ""
	if command != commandSnapshot {
		databaseURLDefault = envValue(lookupEnv, "VIMES_DATABASE_URL_FILE")
	}
	databaseURLPath := flags.String("database-url-file", databaseURLDefault, "PostgreSQL connection URL file")
	var retentionValue string
	if command == commandInventory {
		flags.StringVar(&retentionValue, "retention", defaultObservationRetention.String(), "inventory retention duration (default 720h)")
	}
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected positional arguments: %v", flags.Args())
	}
	retentionSet := false
	flags.Visit(func(parsedFlag *flag.Flag) {
		if parsedFlag.Name == "retention" {
			retentionSet = true
		}
	})
	if command == commandMigrate {
		if configPath != "" {
			bundle, err := loadConfig(configPath)
			if err != nil {
				return err
			}
			*databaseURLPath = bundle.Storage.DatabaseURLFile
		}
		db, err := openDatabase(ctx, *databaseURLPath)
		if err != nil {
			return err
		}
		defer closeDatabase(db, &runErr)
		return storage.Migrate(ctx, db)
	}
	var db *storage.Database
	retention := defaultObservationRetention
	switch {
	case *databaseURLPath != "" && command == commandInventory:
		var err error
		retention, err = time.ParseDuration(retentionValue)
		if err != nil || retention <= 0 {
			return errors.New("inventory retention must be a positive Go duration, for example 720h")
		}
		db, err = openDatabase(ctx, *databaseURLPath)
		if err != nil {
			return err
		}
		defer closeDatabase(db, &runErr)
	case command == commandSnapshot && *databaseURLPath != "":
		return errors.New("--database-url-file is supported only by inventory and migrate")
	case retentionSet:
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

	client, err := githubclient.New(ctx, githubclient.Config{
		AppID:          appID,
		Organization:   *organization,
		PrivateKeyPath: *privateKeyPath,
	})
	if err != nil {
		return err
	}
	defer client.Close()

	if command == commandSnapshot {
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

// runWithConfig handles commands whose only input is the configuration bundle,
// so flags and environment variables cannot silently override it.
func runWithConfig(ctx context.Context, command string, args []string, out, errOut io.Writer) (runErr error) {
	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	flags.SetOutput(errOut)
	configPath := flags.String("config", "", "Vimes configuration file")
	var repository, factsPath string
	if command == commandFindings {
		flags.StringVar(&repository, "repository", "", "only this repository (full or short name)")
	}
	var listenAddress string
	if command == commandServe {
		flags.StringVar(&listenAddress, "listen", ":8080", "private HTTP health-listener address")
	}
	if command == commandEvaluate {
		flags.StringVar(&factsPath, "facts", "", "findings document exported by 'vimes findings'")
	}
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 || *configPath == "" || (command == commandEvaluate && factsPath == "") {
		return errors.New(usage)
	}
	bundle, err := loadConfig(*configPath)
	if command == "validate" {
		result := struct {
			Valid  bool                `json:"valid"`
			Digest string              `json:"digest,omitempty"`
			Errors []config.FieldError `json:"errors,omitempty"`
			Error  string              `json:"error,omitempty"`
		}{Valid: err == nil}
		var validation *config.ValidationError
		switch {
		case err == nil:
			result.Digest = bundle.Digest()
		case errors.As(err, &validation):
			result.Errors = validation.Errors
		default:
			result.Error = err.Error()
		}
		if encodeErr := json.NewEncoder(out).Encode(result); encodeErr != nil {
			return errors.Join(err, encodeErr)
		}
		return err
	}
	if err != nil {
		return err
	}
	if command == commandEvaluate {
		return evaluate(ctx, bundle, factsPath, out)
	}
	if command == commandPurge {
		purgeCtx, cancel := context.WithTimeout(ctx, time.Minute)
		defer cancel()
		ctx = purgeCtx
	}
	db, err := openDatabase(ctx, bundle.Storage.DatabaseURLFile)
	if err != nil {
		return err
	}
	defer closeDatabase(db, &runErr)
	if command == commandPurge {
		result, err := db.Purge(ctx, bundle.GitHub.Organization, bundle.Storage.Retention.Duration)
		if err != nil {
			return err
		}
		return writeJSON(out, result)
	}
	if command == commandServe {
		return serve(ctx, db, bundle, listenAddress, out)
	}
	if command == commandFindings {
		report, ok, err := db.LatestPublishedReport(ctx, bundle.GitHub.Organization)
		if err != nil {
			return err
		}
		if !ok {
			return errors.New("no published collection yet; run 'vimes collect' first")
		}
		return writeJSON(out, report.Export(bundle.GitHub.Organization, repository))
	}
	return collect(ctx, db, bundle, out)
}

// evaluate previews the bundle's policy against exported facts offline.
func evaluate(ctx context.Context, bundle config.Configuration, factsPath string, out io.Writer) error {
	policies, err := baseline.Compile(ctx, bundle.Policy)
	if err != nil {
		return err
	}
	file, err := os.Open(factsPath)
	if err != nil {
		return fmt.Errorf("open facts: %w", err)
	}
	defer func() { _ = file.Close() }()
	var document insights.Findings
	decoder := json.NewDecoder(io.LimitReader(file, 64<<20))
	if err := decoder.Decode(&document); err != nil {
		return fmt.Errorf("decode facts: %w", err)
	}
	if document.APIVersion != insights.FindingsVersion {
		return fmt.Errorf("facts apiVersion %q, want %q", document.APIVersion, insights.FindingsVersion)
	}
	report := document.Report()
	report.Evaluate(ctx, policies, time.Now())
	return writeJSON(out, report.Export(document.Organization, ""))
}

func writeJSON(out io.Writer, value any) error {
	encoder := json.NewEncoder(out)
	encoder.SetIndent("", "  ")
	return encoder.Encode(value)
}

func collect(ctx context.Context, db *storage.Database, bundle config.Configuration, out io.Writer) error {
	return collectWithClient(ctx, db, bundle, out, nil, nil)
}

func collectWithClient(ctx context.Context, db *storage.Database, bundle config.Configuration, out io.Writer, sharedClient *githubclient.Client, sharedCache *githubclient.ResponseCache) (runErr error) {
	logger := slog.New(slog.NewJSONHandler(out, nil))
	organization := bundle.GitHub.Organization
	retention := bundle.Storage.Retention.Duration
	policies, err := baseline.Compile(ctx, bundle.Policy)
	if err != nil {
		return err
	}
	previous, _, err := db.LatestPublishedReport(ctx, organization)
	if err != nil {
		return err
	}
	var cache *githubclient.ResponseCache
	if bundle.Collection.ConditionalRequests {
		cache = sharedCache
		if cache == nil {
			entries, cacheErr := db.LoadResponseCache(ctx, organization, retention)
			if cacheErr != nil {
				return cacheErr
			}
			cache = githubclient.NewResponseCache(entries)
		} else {
			cache.ResetSweep()
		}
	}
	id, err := db.StartInsights(ctx, organization, retention)
	if err != nil {
		return err
	}
	state := "failed"
	report := insights.Report{ConfigDigest: bundle.Digest()}
	client := sharedClient
	ownsClient := client == nil
	defer func() {
		finishCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		if client != nil {
			report.Requests = client.RequestsUsed()
		}
		if cache != nil {
			report.ConditionalHits = cache.Hits()
			if cacheErr := db.SaveResponseCache(finishCtx, organization, cache, retention); cacheErr != nil {
				runErr = errors.Join(runErr, cacheErr)
			}
		}
		report.MaxRSSBytes, report.CPUSeconds = resourceUsage()
		if size, sizeErr := db.DatabaseBytes(finishCtx); sizeErr == nil {
			report.DatabaseBytes = size
		}
		if finishErr := db.FinishInsights(finishCtx, id, state, report); finishErr != nil {
			runErr = errors.Join(runErr, finishErr)
			state = "failed"
		}
		logger.Info("collection finished", "observation_id", id, "state", state,
			"repositories", len(report.Repositories), "jobs", len(report.Jobs), "requests", report.Requests,
			"conditional_hits", report.ConditionalHits, "carried_forward", report.CarriedForward,
			"config_digest", report.ConfigDigest)
		if ownsClient && client != nil {
			client.Close()
		}
	}()
	sweep, cancel := context.WithTimeout(ctx, bundle.Collection.Timeout.Duration)
	defer cancel()
	if ownsClient {
		client, err = githubclient.New(sweep, githubclient.Config{
			RequestBudget:      bundle.Collection.RequestBudget,
			ReadBranchMetadata: bundle.Collection.ReadBranchMetadata,
			AppID:              bundle.GitHub.App.ID,
			Organization:       organization,
			PrivateKeyPath:     bundle.GitHub.App.PrivateKeyFile,
			Cache:              cache,
		})
		if err != nil {
			return err
		}
	} else {
		client.ResetRequestBudget(bundle.Collection.RequestBudget)
	}
	snapshot, err := client.CollectInsights(sweep, bundle.Collection.ReadBranchMetadata, previous.LastCollected())
	if err != nil {
		return err
	}
	built := insights.Build(snapshot)
	built.ConfigDigest = report.ConfigDigest
	deferred := map[string]bool{}
	for _, repository := range snapshot.RepositorySnapshots {
		if repository.Deferred() {
			deferred[repository.Repository.FullName] = true
		}
	}
	built.CarryForward(previous, deferred)
	built.Evaluate(ctx, policies, time.Now())
	report = built
	inventory := githubclient.Inventory{Complete: snapshot.Repositories.Complete, Pages: snapshot.Repositories.Pages}
	if err := json.Unmarshal(snapshot.Repositories.Data, &inventory.Repositories); err != nil {
		return fmt.Errorf("decode collected inventory: %w", err)
	}
	if err := db.SaveInventory(ctx, organization, snapshot.ObservedAt, inventory, retention); err != nil {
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

func loadConfig(path string) (config.Configuration, error) {
	// #nosec G703 -- The operator chooses the local configuration path.
	file, err := os.Open(path)
	if err != nil {
		return config.Configuration{}, fmt.Errorf("open configuration: %w", err)
	}
	defer func() { _ = file.Close() }()
	return config.Load(file)
}

func openDatabase(ctx context.Context, path string) (*storage.Database, error) {
	databaseURL, err := readDatabaseURL(path)
	if err != nil {
		return nil, err
	}
	return storage.Open(ctx, databaseURL)
}

func closeDatabase(db *storage.Database, runErr *error) {
	if err := db.Close(); err != nil {
		*runErr = errors.Join(*runErr, fmt.Errorf("close PostgreSQL connection: %w", err))
	}
}

func envValue(lookupEnv func(string) (string, bool), name string) string {
	value, _ := lookupEnv(name)
	return value
}

func readDatabaseURL(path string) (string, error) {
	if path == "" {
		return "", errors.New("database URL file is required; set VIMES_DATABASE_URL_FILE or pass --database-url-file")
	}
	// #nosec G703 -- The operator chooses the mounted connection URL file.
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
