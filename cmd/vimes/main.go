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
	"time"

	"github.com/m4s-b3n/vimes/internal/githubclient"
)

const inventorySchema = "vimes.github.inventory.v1alpha1"

type inventoryDocument struct {
	APIVersion   string                    `json:"api_version"`
	Organization string                    `json:"organization"`
	ObservedAt   time.Time                 `json:"observed_at"`
	Complete     bool                      `json:"complete"`
	Repositories []githubclient.Repository `json:"repositories"`
}

func main() {
	if err := run(context.Background(), os.Args[1:], os.Stdout, os.Stderr, os.LookupEnv); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, out, errOut io.Writer, lookupEnv func(string) (string, bool)) error {
	if len(args) == 0 || (args[0] != "inventory" && args[0] != "snapshot") {
		return errors.New("usage: vimes {inventory|snapshot} [--org ORGANIZATION] [--app-id ID] [--key-file PATH]")
	}
	command := args[0]

	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	flags.SetOutput(errOut)
	organization := flags.String("org", envValue(lookupEnv, "GITHUB_ORGANIZATION"), "GitHub organization")
	appIDValue := flags.String("app-id", envValue(lookupEnv, "GITHUB_APP_ID"), "GitHub App ID")
	privateKeyPath := flags.String("key-file", envValue(lookupEnv, "GITHUB_APP_KEY_PATH"), "GitHub App private-key file")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected positional arguments: %v", flags.Args())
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
		Repositories: inventory.Repositories,
	}
	if err := json.NewEncoder(out).Encode(document); err != nil {
		return fmt.Errorf("write inventory document: %w", err)
	}
	return collectionErr
}

func envValue(lookupEnv func(string) (string, bool), name string) string {
	value, _ := lookupEnv(name)
	return value
}
