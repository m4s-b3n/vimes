# GitHub capabilities and constraints

Status: API permission requirements checked 2026-12-15. Earlier endpoint probes
and the current prototype use short-lived GitHub App installation tokens. The
prototype is not production authentication or a supported service. No monitored
resource was changed. Primary references are in [sources](sources.md#github).

The current CLI prototype uses an App JWT to find the target installation and
requests an installation token restricted to read-only `Metadata`, repository
`Administration` and `Actions`, organization `Members`, and organization
self-hosted-runner permissions. It does not request the optional DORA scopes or
organization Administration. Protect the App private key as a high-trust
credential: its holder can request broader tokens than this prototype does.
The CLI never prints tokens or follows job-log download URLs.

## Scope and permissions

Prefer an operator-owned GitHub App and short-lived installation tokens.
Keep App private keys separate from routine worker tokens. Do not require a
classic broad PAT for the normal onboarding path.

Use the least-privilege profile below for the first pilot. Permission names are
the GitHub App settings; the APIs `X-Accepted-GitHub-Permissions` response
header can list alternative accepted permissions. Recheck the App installation
after any permission change. Add optional scopes only when the corresponding
module is enabled.

| Capability                                      | Representative endpoints                                      | GitHub App permission                                                                                       |
| ----------------------------------------------- | ------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------- |
| Installed repository inventory                  | `GET /installation/repositories`; `GET /repos/{owner}/{repo}` | Repository **Metadata: read**; installation selection defines scope                                         |
| Organization teams                              | `GET /orgs/{org}/teams`                                       | Organization **Members: read**                                                                              |
| Repository rulesets, including parents          | `GET /repos/{owner}/{repo}/rulesets?includes_parents=true`    | API accepts `metadata=read` or `rulesets=read`; Metadata is available in the App settings and is sufficient |
| Effective active branch rules                   | `GET /repos/{owner}/{repo}/rules/branches/{branch}`           | Repository **Metadata: read**                                                                               |
| Legacy branch protection                        | `GET /repos/{owner}/{repo}/branches/{branch}/protection`      | Repository **Administration: read**                                                                         |
| Repository runners                              | `GET /repos/{owner}/{repo}/actions/runners`                   | Repository **Administration: read**                                                                         |
| Organization runners and groups                 | `GET /orgs/{org}/actions/runners`; `.../runner-groups`        | Organization **Self-hosted runners: read**                                                                  |
| Workflow runs, jobs, and job logs               | `GET /repos/{owner}/{repo}/actions/runs`; job/log endpoints   | Repository **Actions: read**; raw log ingestion remains opt-in                                              |
| Organization Actions policy settings (optional) | `GET /orgs/{org}/actions/permissions`                         | Organization **Administration: read**                                                                       |
| Repository Actions policy settings (optional)   | `GET /repos/{owner}/{repo}/actions/permissions`               | Repository **Administration: read**                                                                         |
| Deployments/statuses (DORA, later)              | `GET /repos/{owner}/{repo}/deployments` and statuses          | Repository **Deployments: read**                                                                            |
| Pull requests (DORA, later)                     | `GET /repos/{owner}/{repo}/pulls`                             | Repository **Pull requests: read**                                                                          |
| Commit metadata (DORA, later)                   | `GET /repos/{owner}/{repo}/commits`                           | Repository **Contents: read**                                                                               |

Repository **Metadata: read** is the baseline. Do not enable repository
**Workflows: write**, secrets, or other write permissions. GitHub App permission
expansion is an explicit module change; revalidate capabilities and mark newly
unavailable evidence rather than assuming old observations remain complete.

### Plan and org-ruleset boundary

#### Free organization

Public-repository rulesets and the repository-level checks above are in scope.
GitHub documents organization-wide rulesets for Team and Enterprise plans. A
live `GET /orgs/{org}/rulesets` using an installation token with
`organization_administration: write` returned `403 Upgrade to GitHub Team to
enable this feature.` This is a plan limitation, not a missing permission; do
not treat it as a protection violation.

#### Team / Enterprise Cloud organization

Organization-wide rulesets may be available, subject to the installed App's
permissions. The API currently advertises `organization_administration=write`
**or** `organization_rulesets=read` for `GET /orgs/{org}/rulesets`. The App
permission catalogue may not expose the read-only alternative. Do not silently
substitute Administration: write in a production profile; if unavailable,
report org-wide ruleset inventory as unsupported or unavailable.

#### Enterprise account scope

Enterprise rulesets, enterprise runner groups, hosted-runner management, and
audit are separate modules requiring enterprise permissions. They are not part
of the organization-level first slice.

Organization-wide rulesets do not require a separate endpoint for the first
default-branch check: inspect repository rulesets with parents and the effective
branch-rules endpoint. This does not provide complete inventory of disabled,
evaluate-only, or otherwise non-applicable org rulesets. Mark that coverage
limitation explicitly.

The optional DORA permissions are not required at initial install. Add
Deployments, Pull requests, and Contents read only when that module is enabled.
Issue or project scopes are also optional and should be added only if those
systems are selected as incident or ownership sources. Runner host diagnostics
are not exposed by the GitHub API; use a separately approved local/log pipeline
if needed.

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
