# Prototype storage boundary

Status: pilot storage and reporting, not a production storage contract.
See [ADR-0012](adr/0012-persist-normalized-inventory-with-finite-retention.md).

## What is stored

When `inventory` is given a PostgreSQL URL file, it stores one observation and
the normalized repository facts returned by that inventory call:

- Organization name, observation/recording times, pagination count, and whether
  the inventory completed.
- Repository ID, name/full name, private/archived state, and default branch.

Incomplete inventories are retained with `collection_complete = false`.
They must not be used to infer repository deletion. The API snapshot command
does not write to PostgreSQL. Inventory-only mode does not store runner,
ruleset, branch protection, Actions, or job evidence.

Organization and repository names are still private GitHub data. Protect the
database, backups, and generated reports accordingly. These tables do not
provide tenant isolation, user-level GitHub authorization, or production-ready
database roles.

## Connection and migrations

Keep the PostgreSQL URL in a secret file, then set
`VIMES_DATABASE_URL_FILE` or pass `--database-url-file`. The value is not meant
to be passed on the command line. External connections must use
`sslmode=verify-full`; `sslmode=disable` is accepted only for loopback
development.

Apply the embedded, versioned Goose migrations once with `vimes migrate` before
persisting inventory. The chart invokes this command in an init container.
CLI deployments run it separately from `collect` or `serve`. Use a single
migration operator; safe concurrent migration coordination is not implemented.
The prototype currently uses the supplied database role for both migrations
and inventory writes by default. For adopter-provided PostgreSQL, separate
the [migration, runtime, and reporting roles](#separate-postgresql-roles).

The migration creates `vimes_inventory_history` and
`vimes_repository_history` reporting views. The
[k3d example](../examples/k3d/README.md) provisions Grafana and a dedicated
reporting role for its disposable database. When connecting your own Grafana,
use a dedicated login role with `USAGE` on the reporting schema and `SELECT`
on these two views, not base tables. The migrations do not create the role.

`vimes collect` and `vimes serve` also store normalized branch findings, runner
inventory, runner-group counts, sampled job timing/outcomes, and coverage by scan.
They do not store job logs or credentials. When conditional requests are enabled,
the restricted `github_response_cache` table contains cached GitHub response
bodies and validators. It is not readable by the reporting role and may be
excluded from [backups](operations.md#postgresql-recovery). Grafana reads through
`vimes_compliance`, `vimes_runners`, `vimes_runner_groups`, `vimes_actions_jobs`,
`vimes_endpoint_coverage`, and `vimes_collection_health`; grant those views
explicitly when using an adopter-provided reporting role.

## Separate PostgreSQL roles

For adopter-provided PostgreSQL, use a dedicated database and three logins.
The migration login owns the database schema. The collector login
`vimes_collector` is not an owner and must not inherit elevated roles.
Grafana uses the read-only reporting login.

1. Apply `vimes migrate --database-url-file FILE` using the migration login.
   As the schema owner, apply [runtime-role.sql](../deploy/postgres/runtime-role.sql)
   using `psql -X -v ON_ERROR_STOP=1 -f deploy/postgres/runtime-role.sql`.
   Have the DBA configure [reporting-role.sql](../deploy/postgres/reporting-role.sql)
   as documented in its header. Review grants again after schema upgrades.
2. Provide `inventory-database` (`url`) with the collector login and a
   separate Secret, e.g. `vimes-migration-database` (`url`), with the owner
   login. Both URLs must use verified TLS. Supply the `postgres-ca` ConfigMap.
3. Use `bundledPostgres: false` and set
   `migrationDatabaseSecret: vimes-migration-database`. Only the migration
   init container mounts that Secret. Collection and purge use only the
   `inventory-database` Secret. The local bundle keeps its single-role setup.

On disposable PostgreSQL 17, the non-owner collector persisted inventory and
scan results, read and wrote the cache, ran purge, and was denied access to
migration state and schema changes.

## Retention and limits

Retention defaults to **720 hours (30 days)**. Override it using
`storage.retention` for scheduled collection or `--retention` for the
standalone inventory command. Collection still expires old rows during
writes. The Helm chart also runs `vimes purge --config FILE` hourly in either
collector mode, even if GitHub or the collector is unavailable. This command
does not contact GitHub or read the App key. Other deployments can schedule
the same command after applying migrations.

Purge deletes rows for the configured organization only. The cutoff applies to
inventory recording time, scan start time, and cache validation time. Expired
inventory rows cascade to their repository rows. Deletions commit together,
and the command reports the cutoff and deleted row counts as JSON. It is
safe to repeat and fails nonzero if the database is unavailable.

This is row retention, not erasure of a repository's historical data: a
newer scan can contain carried-forward evidence or older sampled jobs.
Missed or failed jobs delay cleanup. Backups and exports have separate
lifetimes, and App uninstall does not purge data automatically.

The integration test uses a database URL from
`VIMES_TEST_DATABASE_URL_FILE`, applies migrations, and writes/removes uniquely
named synthetic observations. Point it only at a dedicated test database.
