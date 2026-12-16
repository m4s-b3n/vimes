# Licensing and a sustainable product

Status: decision support, **not legal advice**. Existing [LICENSE](../LICENSE)
is AGPLv3 and is unchanged. No enterprise license or contributor agreement exists.

## The unavoidable trade-off

The [Open Source Definition](https://opensource.org/osd) permits redistribution,
commercial use, and use by any field of endeavor. An open-source license cannot
both meet that definition and prohibit large companies from competing.

Copyright protects the implementation, not a general product idea. Do not
assume a license prevents independent implementation. Legal advice is needed
for specific rights, trademarks, compatibility, and enforcement.

## Options to evaluate

| Approach                                 | Community benefit                                                                                         | Commercial limitation / obligation                                                                                      |
| ---------------------------------------- | --------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------- |
| Keep AGPLv3                              | Copyleft; modified network-served versions must offer corresponding source to their users under its terms | Competitors can still host and sell compliant services. It does not force every adjacent service to become open source. |
| Apache-2.0                               | Permissive reuse, explicit patent grant, often simpler enterprise adoption                                | Permits proprietary derivatives and competing hosted services                                                           |
| AGPL + commercial alternative            | Open core with alternative terms for qualifying customers                                                 | Requires sufficient rights from all relevant copyright holders; third-party licenses remain binding                     |
| Separate enterprise components           | Community product plus paid capabilities/support/hosting                                                  | Integration/linking boundaries need legal review; do not assume a process/plugin boundary alone avoids copyleft         |
| Source-available competitive restriction | Can restrict some competing commercial use                                                                | Not OSI open source if it discriminates against commercial fields/use; conflicts with the stated open-source goal       |

AGPL's additional network-source provision concerns modified versions; source
offers and redistribution obligations need precise implementation. Read the
[GNU explanation](https://www.gnu.org/licenses/why-affero-gpl.en.html) and license
text, not a simplified "anti-SaaS" slogan.

## Proposed direction

Keep AGPL for now. Differentiate through trusted releases, maintainership,
documentation, support, hosted operations, integrations, and potentially a
reviewed trademark policy. A trademark can protect branding, not prohibit lawful
forks or competing services.

Before accepting contributions intended for a dual-licensed core:

1. Decide whether dual licensing is actually needed.
2. Obtain advice on contribution rights and any proportionate contributor terms.
3. Publish the choice clearly before contributors rely on it.
4. Inventory dependency, dashboard/plugin, and distribution licenses.

A DCO alone does not transfer copyright or automatically grant arbitrary
relicensing rights. Do not introduce a CLA or demand assignment by default.
Relicensing existing contributions may require additional permission.

Grafana/Loki have their own licensing obligations. Terraform/OpenTofu also
differ. Optional integrations and process separation do not eliminate the need
to review what is linked, modified, and distributed. See [sources](sources.md).

Resolve the long-term license with qualified counsel before marketing enterprise
extensions. Do not silently weaken the community product's security or
configuration-as-code requirements to create a paid tier.
