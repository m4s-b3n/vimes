package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib" // Register pgx as a database/sql driver.
	"github.com/m4s-b3n/vimes/internal/githubclient"
	"github.com/pressly/goose/v3"
)

type Database struct {
	db *sql.DB
}

func Open(ctx context.Context, databaseURL string) (*Database, error) {
	databaseURL = strings.TrimSpace(databaseURL)
	if err := validateDatabaseURL(databaseURL); err != nil {
		return nil, err
	}
	db, err := sql.Open("pgx", databaseURL)
	if err != nil {
		return nil, fmt.Errorf("open PostgreSQL connection: %w", err)
	}
	db.SetMaxOpenConns(4)
	db.SetMaxIdleConns(1)
	db.SetConnMaxIdleTime(5 * time.Minute)
	db.SetConnMaxLifetime(30 * time.Minute)

	pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := db.PingContext(pingCtx); err != nil {
		connectErr := fmt.Errorf("connect to PostgreSQL: %w", err)
		if closeErr := db.Close(); closeErr != nil {
			return nil, errors.Join(connectErr, fmt.Errorf("close PostgreSQL connection: %w", closeErr))
		}
		return nil, connectErr
	}
	return &Database{db: db}, nil
}

func (d *Database) Close() error {
	return d.db.Close()
}

func (d *Database) Ping(ctx context.Context) error {
	if err := d.db.PingContext(ctx); err != nil {
		return fmt.Errorf("ping database: %w", err)
	}
	return nil
}

func Migrate(ctx context.Context, db *Database) error {
	goose.SetBaseFS(migrationFiles)
	if err := goose.SetDialect("postgres"); err != nil {
		return fmt.Errorf("configure PostgreSQL migrations: %w", err)
	}
	if err := goose.UpContext(ctx, db.db, "migrations"); err != nil {
		return fmt.Errorf("apply PostgreSQL migrations: %w", err)
	}
	return nil
}

func (d *Database) SaveInventory(
	ctx context.Context,
	organization string,
	observedAt time.Time,
	inventory githubclient.Inventory,
	retention time.Duration,
) error {
	if strings.TrimSpace(organization) == "" {
		return errors.New("organization is required")
	}
	if observedAt.IsZero() {
		return errors.New("inventory observation time is required")
	}
	if inventory.Pages < 0 {
		return errors.New("inventory page count cannot be negative")
	}
	if retention <= 0 {
		return errors.New("inventory retention must be positive")
	}
	for _, repository := range inventory.Repositories {
		if repository.ID <= 0 || repository.Name == "" || repository.FullName == "" {
			return errors.New("inventory contains repository metadata without a valid ID, name, or full name")
		}
	}

	repositories, err := json.Marshal(inventory.Repositories)
	if err != nil {
		return fmt.Errorf("encode normalized repository inventory: %w", err)
	}
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin inventory transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }() //nolint:errcheck // Best-effort cleanup after returning the operation or commit error.

	var observationID int64
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO inventory_observations (
			organization, observed_at, collection_complete, page_count, repository_count
		)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id
	`, organization, observedAt.UTC(), inventory.Complete, inventory.Pages, len(inventory.Repositories)).Scan(&observationID); err != nil {
		return fmt.Errorf("record inventory observation: %w", err)
	}
	if len(inventory.Repositories) > 0 {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO repository_observations (
				observation_id, github_repository_id, name, full_name,
				is_private, is_archived, default_branch
			)
			SELECT $1, repository.id, repository.name, repository.full_name,
				repository.private, repository.archived, repository.default_branch
			FROM jsonb_to_recordset($2::jsonb) AS repository(
				id bigint, name text, full_name text, private boolean,
				archived boolean, default_branch text
			)
		`, observationID, repositories); err != nil {
			return fmt.Errorf("record normalized repository facts: %w", err)
		}
	}
	cutoff := time.Now().UTC().Add(-retention)
	if _, err := tx.ExecContext(ctx, expireInventory, organization, cutoff); err != nil {
		return fmt.Errorf("expire old inventory observations: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit inventory transaction: %w", err)
	}
	return nil
}

func validateDatabaseURL(databaseURL string) error {
	parsed, err := url.Parse(strings.TrimSpace(databaseURL))
	if err != nil || (parsed.Scheme != "postgres" && parsed.Scheme != "postgresql") ||
		parsed.Hostname() == "" || strings.Trim(parsed.Path, "/") == "" {
		return errors.New("PostgreSQL connection URL must use postgres:// or postgresql:// and include a host and database name")
	}
	switch parsed.Query().Get("sslmode") {
	case "verify-full":
		return nil
	case "disable":
		host := parsed.Hostname()
		if host == "localhost" {
			return nil
		}
		ip := net.ParseIP(host)
		if ip != nil && ip.IsLoopback() {
			return nil
		}
		return errors.New("sslmode=disable is allowed only for a loopback PostgreSQL host")
	default:
		return errors.New("PostgreSQL connection URL must set sslmode=verify-full; sslmode=disable is allowed only for loopback development")
	}
}
