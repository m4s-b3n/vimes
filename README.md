# Vimes

An open-source monitoring and observability solution for GitHub.

**Status: working k3d pilot, no production release yet.** The read-only GitHub
collector feeds five Grafana dashboards for inventory, Actions and runners,
compliance, and collection health. The
[roadmap](docs/roadmap.md#milestone-2-reusable-policy-and-reliable-operations)
records what the pilot verified and which release gates remain open.

## What we are building

- Inventory and history of connected GitHub organizations and repositories.
- Actions and runner visibility: groups, access, status, queueing, and metadata.
- Explainable configuration checks: effective rules, enforcement, and exceptions.
- First-class self-monitoring, with bundled or existing infrastructure.
- Later: optional centralized logs and trustworthy service-level DORA metrics.

Observation only: Vimes will not change repository settings or operate runners.
Every durable configuration must be reproducible as code. Interactive
exploration must not become an undocumented production dependency.

## Start here

| I want to...                                    | Read                                                                     |
| ----------------------------------------------- | ------------------------------------------------------------------------ |
| Understand scope and terminology                | [Product](docs/product.md)                                               |
| Try what is available today; plan onboarding    | [Quick start](docs/quickstart.md)                                        |
| Demo compliance, Actions, and collection health | [k3d example](examples/k3d/README.md)                                    |
| Review the stack and alternatives               | [Evaluation](docs/evaluation.md)                                         |
| Understand the components and data flow         | [Architecture](docs/architecture.md)                                     |
| Review the prototype database boundary          | [Storage](docs/storage.md)                                               |
| Review the Grafana dashboards and alerts        | [Grafana provisioning](deploy/grafana)                                   |
| Review why choices were made                    | [Decision index](docs/adr/index.md) / [ADR workflow](docs/adr/README.md) |
| Compare CEL, OPA, and Kyverno                   | [Policy engines](docs/policy-engines.md)                                 |
| Plan Kubernetes and existing infrastructure     | [Deployment](docs/deployment.md)                                         |
| Configure selection and compliance              | [Configuration contract](docs/configuration.md)                          |
| Understand API coverage and permissions         | [GitHub capabilities](docs/github-capabilities.md)                       |
| Operate, secure, and size a deployment          | [Operations](docs/operations.md)                                         |
| Monitor Vimes itself                            | [Self-monitoring](docs/self-monitoring.md)                               |
| Check tested component versions                 | [Pilot compatibility](docs/release.md)                                   |
| Understand delivery metrics                     | [DORA](docs/dora.md)                                                     |
| See evidence and remaining work                 | [POC report](docs/poc.md) / [Roadmap](docs/roadmap.md)                   |
| Understand licensing trade-offs                 | [Licensing](docs/licensing.md)                                           |

Research is linked in [Sources](docs/sources.md). Synthetic experiments and
one live pilot do not substitute for broad production validation.

## Contribute

Use [GitHub Issues](https://github.com/m4s-b3n/vimes/issues) and pull requests.
See [CONTRIBUTING.md](CONTRIBUTING.md), [AGENTS.md](AGENTS.md), and
[SECURITY.md](SECURITY.md).

The existing [AGPLv3 license](LICENSE) is unchanged. Commercial offerings are a
future possibility, not a dependency of the community product.
