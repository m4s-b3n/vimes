# Architecture decision records

The original seven decisions have been migrated, preserving IDs, into individual
[MADR 4.0 records](adr/index.md) managed by the `adrs` CLI.
This page remains the stable entry point; decision content lives only in
[docs/adr](adr/README.md).

The maintainer accepted the reviewed design on 2026-12-14, with Kubernetes-first
deployment replacing the earlier unaccepted Compose proposal. Self-monitoring
and bundled/external component modes are also accepted.

The original CEL-Go decision is retained as history/current baseline.
The [OPA/Kyverno follow-up](adr/0011-select-a-policy-engine-for-github-evidence.md)
is proposed and must be approved before changing the policy contract.

See the [index](adr/index.md) for all records and the
[workflow](adr/README.md) for creation, status changes, validation, and supersession.
