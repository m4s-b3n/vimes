# Contributing

Vimes is in its design and early-prototype phase. Useful contributions include
API evidence, alternative evaluations, policy examples, and small reproducible
experiments.

## Workflow

1. Check [scope](docs/product.md) and [roadmap](docs/roadmap.md).
2. Open an issue for a feature, bug, or decision. Include the problem, expected
   outcome, alternatives, and an observable acceptance criterion.
3. Discuss changes to architecture, dependencies, licensing, or requirements
   before implementing them; use the [ADR workflow](docs/adr/README.md).
4. Submit a focused pull request linking the issue. Explain tests and operational
   impact; update related documentation. Write commit messages as
   [Conventional Commits](https://www.conventionalcommits.org/) (`feat(policy): …`).

Use GitHub Issues, milestones, and optionally a GitHub Project. Do not maintain a
second ticketing database in this repository. No project automation is installed
yet.

## Development

The devcontainer configures Go, container/infrastructure tooling, and pinned
`adrs` 0.13.1. Rebuild the container after tooling changes. The root module pins
Go 1.27.5 and OPA 1.23.2; [CI](.github/workflows/go.yml) runs tests, vet, and
build. Go code includes the configuration bundle, policy evaluator, read-only
GitHub collector, and PostgreSQL storage; it is not a production release yet.
The k9s and stern CLIs help inspect the [k3d example](examples/k3d/README.md).

Manage decisions in [docs/adr](docs/adr/README.md), not a consolidated document:

```sh
adrs new "Describe one architectural decision"
{
  printf '# Architecture decision records\n\n'
  adrs generate toc
} > docs/adr/index.md
adrs doctor
```

Run the current Go checks from the repository root:

```sh
go test ./...
go vet ./...
go build ./...
go run ./cmd/vimes validate --config examples/configuration/vimes.yaml
```

Storage and dashboard tests also run against a disposable PostgreSQL when
`VIMES_TEST_DATABASE_URL_FILE` names a file containing its URL. CI also runs
`helm lint` for the [k3d chart](examples/k3d/chart) in each mode.

Documentation changes should preserve relative links and clearly label
unimplemented examples. Keep these commands documented as the root module grows.

Prefer Go, standard libraries, a small dependency set, and declarative
configuration. Avoid checked-in helper scripts and generated local output.
Product source, tests, supported deployment definitions, and adopter examples
are deliverables, not disposable helpers.

## Acceptance checklist

- [ ] Requirement and non-goals are explicit.
- [ ] Tests cover the new behavior and relevant failure paths.
- [ ] Configuration round-trips as code; no secret values are committed.
- [ ] Permissions, rate limits, cardinality, and cost are considered.
- [ ] Docs distinguish supported behavior from future work.
- [ ] No unrelated files, POC tools, or machine-specific state are included.

## Licensing

Read [LICENSE](LICENSE) and [licensing notes](docs/licensing.md).
Do not introduce a CLA, copyright assignment, or a new license without maintainer
approval and legal review. Do not copy upstream implementations or documentation
without verifying their license and attribution requirements.

For sensitive reports, follow [SECURITY.md](SECURITY.md), not a public issue.
