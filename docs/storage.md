# Prototype storage boundary

Status: an early inventory-history prototype, not a production storage contract.
See [ADR-0012](adr/0012-persist-normalized-inventory-with-finite-retention.md).

## What is stored

When `inventory` is given a PostgreSQL URL file, it stores one observation and
the normalized repository facts returned by that inventory call:

- Organization name, observation/recording times, pagination count, and whether
  the inventory completed.
- Repository ID, name/full name, private/archived state, and default branch.

Incomplete inventories are retained with `collection_complete = false`.
They must not be used to infer repository deletion. The API snapshot command
does not write to PostgreSQL. Runner, ruleset, branch protection, Actions,
workflow/job, and log evidence is not persisted. No credentials or raw GitHub
responses are stored.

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
persisting inventory. Migration execution is an explicit operator action, not
part of collection or process startup. Use a single migration operator; safe
concurrent/multi-replica migration coordination has not been implemented.
The prototype currently uses the supplied database role for both migrations
and inventory writes. Production must separate migration, runtime, and
read-only reporting roles.

The migration creates `vimes_inventory_history` and
`vimes_repository_history` reporting views. The
[k3d example](../examples/k3d/README.md) provisions Grafana and a dedicated
reporting role for its disposable database. When connecting your own Grafana,
use a dedicated login role with `USAGE` on the reporting schema and `SELECT`
on these two views, not base tables. The migrations do not create the role.

`vimes collect` also stores normalized branch findings, runner inventory,
runner-group counts, sampled job timing/outcomes, and coverage by scan. It
does not store raw GitHub responses or job logs. Grafana reads these through
`vimes_compliance`, `vimes_runners`, `vimes_runner_groups`, `vimes_actions_jobs`,
`vimes_endpoint_coverage`, and `vimes_collection_health`; grant those views
explicitly when using an adopter-provided reporting role.

## Retention and limits

Inventory writes default to **720 hours (30 days)**. Override for a write with
`--retention`, using a positive Go duration such as `168h` or `2160h`. Cleanup
and the new observation are committed in the same transaction. Cleanup is
triggered only by a successful inventory write; if collection stops, older
records can outlive the configured period. A scheduled purge, deletion on App
uninstall, backup expiry, and configurable product policy remain future work.

The integration test uses a database URL from
`VIMES_TEST_DATABASE_URL_FILE`, applies migrations, and writes/removes uniquely
named synthetic observations. Point it only at a dedicated test database.
