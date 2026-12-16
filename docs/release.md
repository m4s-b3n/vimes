# Pilot builds and compatibility

Vimes has no production release or support commitment yet. This matrix records
what worked on 2026-12-15, not minimum versions. See the [roadmap](roadmap.md)
for the remaining gates.

| Component         | Tested                                          | Evidence                                                                                             |
| ----------------- | ----------------------------------------------- | ---------------------------------------------------------------------------------------------------- |
| Go / target       | Go 1.27.5, Linux amd64                          | Tests, vet, build, and binary vulnerability scan                                                     |
| Kubernetes / Helm | k3d 5.9.0, k3s 1.35.5, Helm 4.3.3               | Live read-only pilot and upgrade preserving collection history                                       |
| PostgreSQL        | 17                                              | Bundled and adopter-provided with verified TLS, restricted reporting role, logical restore and purge |
| Grafana           | 12.3.8, community chart 15.0.0                  | All 60 panel queries checked in the bundled and two mixed profiles; local auth only                  |
| Reporting OIDC    | Grafana 13.0.2, Keycloak 26.8.3                 | Synthetic group-based access and explicit session revocation over HTTPS                              |
| GitOps / secrets  | Argo CD 3.6.7, External Secrets Operator 2.15.0 | Sync from a pinned Git commit; synthetic provider secret projected                                   |
| Metrics           | Prometheus 3.17.0, Alertmanager 0.35.1          | Synthetic OTLP ingestion; bundled scrape alert firing and resolution                                 |

GHES, shared tenancy, production OIDC, HA, and upgrades across major component
versions are not validated. Review the [reporting access profile](reporting-access.md)
before deploying beyond a trusted lab.

## Release process

There is no automatic production release. After the maintainer closes the
[Milestone 2 release gates](roadmap.md#milestone-2-reusable-policy-and-reliable-operations),
dispatch the Go workflow on protected `main` with `publish_release` enabled.
Lint, Go tests and build, the binary scan, configuration validation, Helm
checks, and a no-push container build must all pass first. Configure the
`release` environment with required reviewers; the approval job runs before
semantic-release. The workflow calls the shared
[release workflow](https://github.com/infinite-automations/workflows/blob/v1.5.0/.github/workflows/release.yml)
for the version, tag, changelog, and GitHub release. It then builds the
`linux/amd64` image from that release and publishes it to GHCR.

The release image contains an SPDX SBOM and BuildKit provenance, and its digest
receives a GitHub Actions build-provenance attestation. The image is tagged with
the release version and source commit; verify and deploy by digest, not by tag:

```sh
gh attestation verify "oci://ghcr.io/m4s-b3n/vimes@$DIGEST" \
  --repo m4s-b3n/vimes \
  --signer-workflow m4s-b3n/vimes/.github/workflows/go.yml
```

The local candidate build, SBOM, and provenance were exercised without pushing.
Registry publication and hosted signing have not yet been rehearsed. Go binary
scanning is not a substitute for dependency, image, and secret scanning.

### Default lint gate

The full Super-Linter suite stays enabled; do not set `VALIDATE_` overrides.
The [lint action](../.github/actions/super-linter/Dockerfile) uses digest-pinned
Super-Linter v9.0.0 and golangci-lint v2.16.0. It sends complete packages
to the fast Go check rather than batching unrelated source files
([upstream issue](https://github.com/super-linter/super-linter/issues/6294)).
The module check still analyzes the full module. The newer analyzer reads
Go 1.27 export data. Remove the compatibility image when a released upstream
image can lint this multi-package module without either workaround.

To run the same Go rules locally, use
`golangci-lint run -c .github/linters/.golangci.yml ./...`.

### Changes since the first vertical slice

- Versioned policy baseline, custom Rego, explain/preview, and expiring
  exceptions.
- Serve mode with health probes, in-memory token reuse, and optional OTLP
  metrics export.
- Independent retention job, database recovery drill, and example profiles
  for existing Argo CD and private reporting.
