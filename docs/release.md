# Pilot builds and compatibility

Vimes has no production release or support commitment yet. This matrix records
what worked on 2026-12-15, not minimum versions. See the [roadmap](roadmap.md)
for the remaining gates.

| Component         | Tested                                          | Evidence                                                                                             |
| ----------------- | ----------------------------------------------- | ---------------------------------------------------------------------------------------------------- |
| Go / target       | Go 1.27.5, Linux amd64                          | Tests, vet, build, and candidate binary scan                                                         |
| Kubernetes / Helm | k3d 5.9.0, k3s 1.35.5, Helm 4.3.3               | Live read-only pilot and upgrade preserving collection history                                       |
| PostgreSQL        | 17                                              | Bundled and adopter-provided with verified TLS, restricted reporting role, logical restore and purge |
| Grafana           | 12.3.8, community chart 15.0.0                  | All 60 panel queries checked in the bundled and two mixed profiles; local auth only                  |
| Reporting OIDC    | Grafana 13.0.2, Keycloak 26.8.3                 | Synthetic group-based access and explicit session revocation over HTTPS                              |
| GitOps / secrets  | Argo CD 3.6.7, External Secrets Operator 2.15.0 | Sync from a pinned Git commit; synthetic provider secret projected                                   |
| Metrics           | Prometheus 3.17.0, Alertmanager 0.35.1          | Synthetic OTLP ingestion; bundled scrape alert firing and resolution                                 |

GHES, shared tenancy, production OIDC, HA, and upgrades across major component
versions are not validated. Review the [reporting access profile](reporting-access.md)
before deploying beyond a trusted lab.

## Candidate publication

The Go workflow can publish a `linux/amd64` candidate to GHCR only on a manual
dispatch with `publish_candidate` enabled on protected `main`, after both
Super-Linter and the Go/Helm checks pass. Set up a `release` environment with
required reviewers and package permissions before enabling publication. Do
not start publishing while any [release gates](roadmap.md#milestone-2-reusable-policy-and-reliable-operations)
are open.

The job scans the exact candidate binary with `govulncheck`, attaches an SPDX
SBOM and BuildKit provenance to the image, and signs a build provenance
attestation for its digest through GitHub Actions. Verify and deploy by digest,
not by tag:

```sh
gh attestation verify "oci://ghcr.io/m4s-b3n/vimes@$DIGEST" \
  --repo m4s-b3n/vimes \
  --signer-workflow m4s-b3n/vimes/.github/workflows/go.yml
```

The local candidate build and its SBOM/provenance were exercised without
pushing. Registry publication and hosted signing still need a rehearsal.
Go binary scanning is not a substitute for dependency, image, and secret
scanning.

### Default lint gate

The full Super-Linter suite stays enabled; do not set `VALIDATE_` overrides.
As of 2026-12-15, the pinned Super-Linter v9.0.0 has two Go runner failures:

- `GO` passes files from multiple packages in one call, which Go rejects.
  See [super-linter/super-linter#6294](https://github.com/super-linter/super-linter/issues/6294).
- `GO_MODULES` uses golangci-lint 2.13.2, which failed to read export data
  from the pinned Go 1.27.5 toolchain (found version 5, supports up to 4).

Standalone `golangci-lint run ./...` with golangci-lint 2.16.0 and Go 1.27.5
passed. This does not clear the full-suite gate: the pinned image also
reports non-Go findings. Kubeconform uses the local Vimes schema, a pinned
k3d schema, and pinned Argo CD and External Secrets schemas. SQLFluff uses
the PostgreSQL dialect; the existing migrations and `psql` role bootstrap
still need separate attention.

### Changes since the first vertical slice

- Versioned policy baseline, custom Rego, explain/preview, and expiring
  exceptions.
- Serve mode with health probes, in-memory token reuse, and optional OTLP
  metrics export.
- Independent retention job, database recovery drill, and example profiles
  for existing Argo CD and private reporting.
