package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/m4s-b3n/vimes/internal/githubclient"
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
	if len(args) == 0 || (args[0] != "inventory" && args[0] != "snapshot" && args[0] != "migrate") {
		return errors.New("usage: vimes {inventory|snapshot|migrate} [--org ORGANIZATION] [--app-id ID] [--key-file PATH] [--database-url-file PATH]")
	}
	command := args[0]

	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	flags.SetOutput(errOut)
	organization := flags.String("org", envValue(lookupEnv, "GITHUB_ORGANIZATION"), "GitHub organization")
	appIDValue := flags.String("app-id", envValue(lookupEnv, "GITHUB_APP_ID"), "GitHub App ID")
	privateKeyPath := flags.String("key-file", envValue(lookupEnv, "GITHUB_APP_KEY_PATH"), "GitHub App private-key file")
	databaseURLDefault := ""
	if command == "inventory" || command == "migrate" {
		databaseURLDefault = envValue(lookupEnv, "VIMES_DATABASE_URL_FILE")
	}
	databaseURLPath := flags.String("database-url-file", databaseURLDefault, "PostgreSQL connection URL file")
	var retentionValue string
	if command == "inventory" {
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
	if *databaseURLPath != "" && command == "inventory" {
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

	client, err := githubclient.New(ctx, githubclient.Config{
		AppID:          appID,
		Organization:   *organization,
		PrivateKeyPath: *privateKeyPath,
	})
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
