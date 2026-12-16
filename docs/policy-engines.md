# Policy engines: Kyverno versus OPA

Status: evaluation; embedded OPA/Rego approved 2026-12-15 (ADR-0011), with an
initial Go embedding and safety-bound test package.
Checked 2026-12-14. See [ADR-0011](adr/0011-select-a-policy-engine-for-github-evidence.md).

## What is native?

**Kubernetes-native:** Kyverno. Its Kubernetes policy resources, CEL/YAML authoring,
background evaluation, exceptions, and reports align closely with cluster
operations. Current ValidatingPolicy also supports **arbitrary JSON**, not only
Kubernetes objects, and documents SDK/CLI/web-service distribution.

**Application/GitHub-evidence-native:** OPA is the more direct fit. It is
domain-agnostic, evaluates structured input, and exposes public Go APIs. Running
Vimes on Kubernetes does not turn GitHub rulesets, runners, and evidence history
into Kubernetes admission objects.

Both projects are Go-based, Apache-2.0 licensed, and CNCF graduated. Neither
requires installing its Kubernetes admission controller for local JSON evaluation.
Do not add Gatekeeper or Kyverno admission webhooks to evaluate GitHub settings.

## Community and background

| Evidence at research time     | OPA        | Kyverno                           |
| ----------------------------- | ---------- | --------------------------------- |
| Repository creation           | 2015-12-28 | 2019-02-04                        |
| CNCF graduation               | 2021-01-29 | 2026-03-16                        |
| GitHub repository stars       | 12,587     | 8,445                             |
| GitHub forks                  | 1,817      | 1,818                             |
| Released CLI evaluated        | 1.23.2     | 1.20.0                            |
| Policy language for this path | Rego v1    | CEL in ValidatingPolicy JSON mode |

Sources: [OPA GitHub](https://github.com/open-policy-agent/opa),
[Kyverno GitHub](https://github.com/kyverno/kyverno),
[OPA CNCF](https://www.cncf.io/projects/open-policy-agent-opa/), and
[Kyverno CNCF](https://www.cncf.io/projects/kyverno/).
Both repositories were active and not archived when checked.

OPA has the longer general-purpose policy background and more stars in this
snapshot; that is **not proof of a larger active contributor community, support
SLA, or customer adoption**. CNCF aggregate contributor/organization counts use
different project scopes/windows and should not be mixed with single-repository
stars to declare a winner. Both have substantial foundations; workload fit matters.

## Integration trade-offs

| Area                    | OPA                                                                               | Kyverno                                                                        |
| ----------------------- | --------------------------------------------------------------------------------- | ------------------------------------------------------------------------------ |
| Embedding               | Public `github.com/open-policy-agent/opa/v1/rego` or high-level SDK               | Documented SDK path; pin/test exact JSON/CEL API and dependency graph          |
| Policy authoring        | Rego language; native `opa test`, check/build/bundles                             | Familiar YAML/CEL, CLI testing, exceptions/report ecosystem                    |
| Result contract         | Can return domain-shaped objects; Vimes must validate output                      | Standard reports; skip/applicability/evidence distinctions need adaptation     |
| Existing infrastructure | Can embed with no service; remote service is a separate future integration choice | Existing cluster engine is not automatically an isolated GitHub policy service |
| Safety                  | Restrict capabilities/built-ins; deadlines/input limits; undefined is not false   | Restrict extended CEL libraries/external access; deadlines/cost/input limits   |
| Vimes-owned work        | GitHub normalization, provenance, coverage, selection, findings/history           | Same; a full engine does not collect or verify GitHub evidence                 |

CEL-Go is the original embedded **evaluator**, not a policy-management product.
Using it directly remains small, but Vimes owns the authoring/test/bundle/report
features that established engines already offer.

## Synthetic comparison

Downloaded released Linux/amd64 CLIs and verified SHA-256 against GitHub release
asset metadata before execution. Sources/fixtures/binaries stayed outside Git.
No cluster, credentials, customer data, or GitHub API integration was used.

| Binary/archive             | SHA-256                                                            |
| -------------------------- | ------------------------------------------------------------------ |
| OPA 1.23.2 static binary   | `287fd4055e516c612d6beaf04d29413cdea2c3bcbac57d8e0b385f83ec025c5b` |
| Kyverno 1.20.0 CLI archive | `06b8f3ca7b5626473be8fb4d343ad54ab84e317142766f72420e7d44b80942e2` |

Both received the same normalized JSON: repository archived state, evidence
availability, and protection enforcement/approval facts. OPA evaluated a Rego
policy returning explicit Vimes-shaped status objects. Kyverno evaluated a
ValidatingPolicy with JSON mode, selection/availability match conditions, and
the CEL predicate `object.protection.enforced && object.protection.approvals >= 2`.

| Fixture                        | OPA policy result | Kyverno raw report / exit |
| ------------------------------ | ----------------- | ------------------------- |
| Enforced, two approvals        | `pass`            | `pass` / 0                |
| Not enforced                   | `fail`            | `fail` / 1                |
| One approval                   | `fail`            | `fail` / 1                |
| Evidence unavailable           | `unknown`         | `skip` / 0                |
| Required approval fact missing | `error`           | `error` / 1               |
| Archived/excluded repository   | `not_applicable`  | `skip` / 0                |

All six exact result/exit assertions passed for both CLIs.
The explicit OPA unknown/error statuses come from the **test policy**, not
automatic engine interpretation. Kyverno's two skips reflect the **test match
conditions**, not a claim that it cannot model different outcomes.

An initial bare dynamic-field Kyverno match expression failed boolean type
validation; changing it to `object.evidence.available == true` compiled.
This is why the normalized fact/schema contract still needs real testing.

OPA was invoked with strict checking/built-in errors and a 1-second evaluation
deadline; both child processes had a 15-second supervisor timeout.
These are experiment limits, not validated production safety settings.
No latency, RSS, throughput, Go embedding, network sandbox, or adversarial policy
benchmark was performed. Do not infer the heavier CLI implies a heavier embedded
runtime.

## Recommendation and next gate

Embedded **OPA/Rego for GitHub evidence** was approved in ADR-0011. Its public application-policy integration and long-established tooling
fit this domain better than adopting cluster-policy machinery solely because
Vimes is deployed on Kubernetes.

Keep Kyverno as a credible alternative, especially if CEL authoring and its
standard reports outweigh the integration/dependency cost demonstrated by a
future SDK POC. Do not implement both engines by default.

The initial Go integration now tests the chosen API, undefined/invalid outputs,
pre-canceled compile contexts, evaluation deadlines, input/policy size caps,
strict built-in errors, and disabled `http.send` / `net.lookup_ip_addr`
built-ins. OPA preparation has a policy-size cap; the integration does not claim
that a context deadline interrupts compilation. Remaining gates include
adversarial-policy review, a complete built-in capability audit,
resource-footprint measurements, and identical preview/runtime behavior.
Revise the draft CEL policy contract rather than supporting two half-tested
policy languages.

Primary references:
[OPA integration](https://www.openpolicyagent.org/docs/integration),
[OPA testing](https://www.openpolicyagent.org/docs/policy-testing),
[Kyverno ValidatingPolicy](https://kyverno.io/docs/policy-types/validating-policy/),
[Kyverno CLI](https://kyverno.io/docs/kyverno-cli/reference/kyverno_apply/), and
[Kyverno CEL libraries](https://kyverno.io/docs/policy-types/cel-libraries/).
