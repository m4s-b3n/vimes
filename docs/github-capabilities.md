# GitHub capabilities and constraints

Status: researched API surface, **not live-verified support**. Checked 2026-12-14;
primary references are in [sources](sources.md#github).

## Scope and permissions

Prefer an operator-owned GitHub App and short-lived installation tokens.
Keep App private keys separate from routine worker tokens. Do not require a
classic broad PAT for the normal onboarding path.

This is a candidate permission budget, not an installable manifest. Verify the
chosen API version's fine-grained permissions per endpoint in the live pilot.
Request optional permissions only for enabled modules; an approved permission
expansion must trigger a new capability check.

| Capability                      | Representative read endpoints                                                 | Expected App permission / boundary                                                                    |
| ------------------------------- | ----------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------- |
| Accessible repository inventory | `GET /installation/repositories`; `GET /repos/{owner}/{repo}`                 | Repository metadata read; installed selection is the scope                                            |
| Organization/team inventory     | `GET /orgs/{org}`; `GET /orgs/{org}/teams`                                    | Organization members read for relevant team visibility                                                |
| Repo rulesets / inherited rules | `GET /repos/{owner}/{repo}/rulesets?includes_parents=true` and ruleset detail | Metadata/read visibility varies by detail; do not infer bypass information from a restricted response |
| Active rules for a branch       | `GET /repos/{owner}/{repo}/rules/branches/{branch}`                           | Read visibility; includes applicable active rules from higher levels                                  |
| Legacy branch protection        | `GET /repos/{owner}/{repo}/branches/{branch}/protection`                      | Repository administration read; evaluate separately from rulesets                                     |
| Organization rulesets           | `GET /orgs/{org}/rulesets` and detail                                         | Organization administration read where required                                                       |
| Repository runners              | `GET /repos/{owner}/{repo}/actions/runners`                                   | Repository administration read                                                                        |
| Organization runners / groups   | `GET /orgs/{org}/actions/runners`; `.../runner-groups`                        | Organization self-hosted runners read; group availability depends on plan                             |
| Group access                    | Group selected-repositories and runner membership endpoints                   | Same scope; inherited restrictions need provenance                                                    |
| Runs, jobs, job output          | `GET /repos/{owner}/{repo}/actions/runs`; jobs/log endpoints                  | Repository Actions read; job-output ingestion opt-in                                                  |
| Actions policies                | Repository/organization Actions permissions endpoints                         | Administration read at the corresponding level; optional                                              |
| Deployments/statuses, later     | Repository deployments and statuses                                           | Repository deployments read; production mapping still required                                        |

Enterprise account inventory, enterprise runner groups, hosted-runner management,
audit streaming, GitHub Projects, and Server support are separate future
capabilities. Do not assume one installation token can enumerate them.

## Rules are not the same as protection

- Rulesets can target branches, tags, pushes, and other supported targets; scope,
  conditions, inheritance, enforcement, and bypass actors matter.
- Listing rulesets is insufficient: fetch relevant detail and effective rules
  for selected refs, including the actual default branch.
- The branch-rules endpoint excludes `evaluate` and `disabled` rulesets. An
  evaluate-only rule must not satisfy an active-enforcement requirement.
- Assess legacy branch protection too. Do not reimplement GitHub's entire rule
  merge engine or assume two mechanisms have identical semantics.
- A review requirement alone does not prove "all writes require review":
  bypasses, actor restrictions, exceptions, and missing evidence matter.
- Branch/tag targets and GitHub plan features vary. Unsupported is not pass.
  Separate GitHub enforcement capability from Vimes observation/check capability.

For example, organization policies may select repositories, repository policies
may select refs, and inherited rules can contribute protection. Vimes policies
select the resources to **assess**, never grant authority to enforce a GitHub rule.

## Availability and errors

Record per endpoint/resource: available, forbidden, unsupported,
not-found-or-hidden, rate-limited, or transient-error, plus last successful
observation and completeness.

A `404` can mean missing protection, an absent resource, or concealed access.
Only conclude unprotected when resource access and endpoint semantics provide
enough evidence. Never convert an undifferentiated `403`/`404` into a boolean.

Missing scope is surfaced in onboarding and dashboards. A dashboard must show
"80 selected repositories, coverage partial" rather than imply an organization
contains only 80 repositories.

## Webhooks and network direction

GitHub.com sends webhooks to a reachable HTTPS endpoint; it cannot reach a
private-only service without an operator-provided ingress/relay. TLS and HMAC
are required; IP filtering is supplementary. A public webhook route must not
make the query API or dashboards public.

Support outbound-only polling as a deliberate degraded mode. It is simpler to
onboard privately, but loses event timeliness and may miss short-lived runners.
Do not add a third-party relay by default. Some settings still need periodic
reconciliation even when webhooks are enabled.

GitHub expects a response within 10 seconds and does not automatically redeliver
failures. Commit durable work first; expose failures and reconcile afterward.
Replay repair cannot recover data already expired upstream.

## What logs and runner status mean

Job logs are fetched through a short-lived download redirect; they are not a
general live runner-log stream. Do not persist signed download URLs or forward
GitHub authorization headers to arbitrary redirect hosts.

Runner `online`/`offline` and `busy` describe GitHub's observation, not host CPU,
memory, or process health. Host/runner diagnostic logs need a separately
configured local agent or existing pipeline. ARC and ephemeral runner lifecycle
visibility require additional investigation. Audit events are another source,
with distinct permissions, plan limitations, and retention.
