# Private Grafana access

Vimes serves reporting through Grafana, not through the collector's `/healthz`
or `/metrics` endpoints. Those endpoints are unauthenticated and intended only for
cluster operators and authorized scrapers. Do not route them through ingress.

The [k3d demo](../examples/k3d/README.md#open-the-dashboard) uses local Grafana
login. For shared access, reuse a private Grafana instance with your existing
OIDC provider. Use the chart's external Grafana mode so it provisions
dashboards and alert definitions without operating another Grafana server.

## Set up the reporting audience

1. Make Grafana reachable only through your private network or approved ingress.
   Use verified HTTPS, secure cookies, and disable anonymous access and public
   dashboard sharing. The login and query APIs must have the same access
   boundary as browser dashboards.
2. Register Grafana with your identity provider. Take the issuer endpoints and
   audience from that registration. Prefer the
   [provider-specific Grafana integration](https://grafana.com/docs/grafana/latest/setup-grafana/configure-access/configure-authentication/)
   if available. Map a specific deployment-reader group to `Viewer`; deny
   unmatched users rather than defaulting them to Viewer.
3. Use a dedicated Grafana instance or organization whose whole audience may
   query all of this deployment's evidence. Dashboard folders, variables, and
   hidden panels are not access controls. Vimes does not inherit GitHub
   per-user repository access. Use separate deployments and databases for
   audiences that cannot see the same evidence.
4. Configure the [reporting role](../deploy/postgres/reporting-role.sql) and
   provision the Grafana data source using verified TLS. Never give it
   collector or migration credentials. Keep datasource and identity settings
   in the adopter's reviewed deployment configuration.

For Generic OAuth on a Grafana version that supports ID token signature
validation (tested with `13.0.2`, not the bundled `12.3.8`),
use the provider's [configuration guide](https://grafana.com/docs/grafana/latest/setup-grafana/configure-access/configure-authentication/generic-oauth/).
For example, with groups supplied as an array, these settings complement the
provider's endpoint and client configuration:

```ini
[auth.generic_oauth]
enabled = true
scopes = openid profile email
use_pkce = true
validate_id_token = true
jwk_set_url = https://identity.example.com/keys
groups_attribute_path = groups
allowed_groups = vimes-readers
role_attribute_path = contains(groups[*], 'vimes-readers') && 'Viewer'
role_attribute_strict = true
allow_assign_grafana_admin = false
```

Use the real group ID and JWKS endpoint; the provider may require a separate
scope or claim mapping for groups. Register the exact Grafana
`/login/generic_oauth` callback. Use a mounted secret for the client secret,
not the example or Git. Test the provider's issuer, audience, claim mapping,
and session revocation with your pinned release before opening access.

### Session lifetime and the OIDC revocation gap

OIDC is used to establish a Grafana session; it does not make Grafana consult
the identity provider on every dashboard or query request. After login, Grafana
maintains its own session. Removing someone from the IdP group or ending their
IdP session prevents a later login, but does not necessarily invalidate a
Grafana session that already exists. In the isolated test, the old Grafana
session continued to read data after IdP logout and group removal. This is why
IdP logout alone is not an offboarding procedure.

For the initial private pilot, cap the Grafana session to eight hours and
inactive time to 30 minutes. These limits reduce the time an unattended or
missed session remains usable; they do not provide immediate revocation. Set
them in the Grafana `[auth]` section and verify the behavior against the pinned
Grafana release:

```ini
[auth]
login_maximum_lifetime_duration = 8h
login_maximum_inactive_lifetime_duration = 30m
```

These are Vimes' initial operator recommendations, not settings Vimes deploys
or enforces. Grafana documents both lifetimes in its
[authentication configuration](https://grafana.com/docs/grafana/latest/setup-grafana/configure-access/configure-authentication/)
(checked 2026-12-16).
Keep the prompt and logout behavior usable for your operators, but do not lengthen
the cap without reviewing the risk of stale access.

## Revoke access

1. Remove the user from the reporting group and revoke their identity provider
   sessions. This blocks new authentication once the provider applies the
   change, but does not revoke Grafana's existing session.
2. Immediately revoke the user's active Grafana sessions. On self-hosted
   Grafana, a server administrator can use the
   [user logout API](https://grafana.com/docs/grafana/latest/developer-resources/api-reference/http-api/api-legacy/admin/#logout-user)
   (`POST /api/admin/users/:id/logout`) to revoke all of that user's Grafana
   sessions. The API requires server-administrator Basic authentication, not a
   service-account token. Keep this break-glass credential outside reporting
   access and use it only through the operator's approved procedure.
3. Verify that the user's old browser session and a new sign-in can no longer
   retrieve dashboards or run reporting queries. Record the test result.

Grafana's Admin API is a legacy `/api` route in Grafana 13; Grafana documents
that these routes remain supported while new API work moves to `/apis`
(checked 2026-12-16). Recheck the supported revocation route when upgrading
Grafana. If the route is unavailable, treat session revocation as an unresolved
security incident rather than assuming IdP logout was sufficient.

## Verify before inviting users

| Test                                                                            | Expected result                                                           |
| ------------------------------------------------------------------------------- | ------------------------------------------------------------------------- |
| Unauthenticated dashboard or `/api/ds/query` request                            | No reporting data                                                         |
| Signed-in user outside `vimes-readers`                                          | Denied, including direct API access                                       |
| Authorized Viewer                                                               | Reads dashboards and reporting queries; cannot edit provisioning or users |
| Remove a test user from the group and revoke both provider and Grafana sessions | New sign-in and prior session no longer grant access                      |
| PostgreSQL login as the reporting role                                          | Reporting views only; base evidence and cache queries are denied          |

Test the first four through the real access endpoint. Do not treat successful
login, k3d tests, or an identity-provider config snippet as a completed OIDC
acceptance test.

On 2026-12-15, an isolated Grafana 13.0.2 and Keycloak 26.8.3 test used HTTPS
and synthetic identities. Anonymous and non-member requests to the Overview
and query API returned `401`. A group member read the Overview and successfully
queried a disposable PostgreSQL fixture, but received `403` for user management.
After group removal and explicit logout, the prior session and a fresh login
were both rejected.

The bundled k3d pilot has separately verified local login, not OIDC. Repeat
the checks above with the adopter's provider, deployment, and actual groups.
