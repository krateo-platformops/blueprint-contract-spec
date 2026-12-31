# Krateo blueprint contract

The **Krateo blueprint contract**: a versioned JSON Schema
(`values.schema.json`) that a blueprint Helm chart may adopt so the platform
wires identity, roles, SSO, usage/health, tags and support for it
**uniformly**, with zero blueprint-specific code in the platform core.

> **Conform to the contract ≡ your chart's values validate against the schema.**

A blueprint is a Helm chart (paired with a KOG provider where it manages an
external system): an IaaS, a container platform, a network offering, a SaaS.
The contract makes every blueprint that adopts it declare the same set of
things, so the platform can wire identity, authorization, SSO, observability,
showback, tag governance and support without per-blueprint code.

The current version is **v2** (values key `blueprintContract`). **v1**
(values key `serviceContract`) is deprecated and accepted **read-only** during
a migration window; see [Migrating from v1](#migrating-from-v1-service-contract).

## Contract sections (all mandatory)

| Section | What it declares |
|---|---|
| `blueprint` | Stable identifier + display metadata for the catalog. |
| `identity` | Keycloak client, optional IdP broker, and the `groups` token mapper. |
| `roleMapping` | Platform role/capability → the blueprint's **native** role, reconciled by the blueprint. No blueprint onboards without it. |
| `capabilities` | Atomic human-readable permissions. Each renders one aggregation-labeled `ClusterRole` (`krateo.io/capability: "true"`, `rbac.krateo.io/aggregate-to-<role>: "true"`, title/enforcement/ACR annotations); ABAC capabilities additionally render a Kyverno `ClusterPolicy` (CEL). Predefined roles absorb them via `aggregationRule` on install. |
| `sso` | Context deep-link URL template (`{org}`/`{tenant}`/`{namespace}`/`{project}` placeholders), optional pre-redirect step (e.g. token rescoping), an optional level to sign in to the console (see [Console sign-in level](#console-sign-in-level-ssorequiresacr)), and logout mode (`oidc-backchannel` default, `saml-slo` for SAML-only consoles) with aligned session TTL. |
| `usage` + `health` | `UsageRecord` emission shape (interval + typed metrics: `gauge`/`counter`/`capacity`) and a normalized health signal (`OK`/`Warning`/`Critical`/`Unknown`), consumed uniformly by dashboards and rating. |
| `tagging` | Native tag support + whether the blueprint can patch tags (governance remediation). |
| `ticketing` | Support-ticket category/subcategory, the required `routing.queue` (see [Support routing](#support-routing-ticketingroutingqueue)) and the default priority. |

### Support routing (`ticketing.routing.queue`)

`blueprintContract.ticketing.routing.queue` is **required**. It routes support
requests raised for this blueprint:

- The value is a Zendesk-tag-safe string: lowercase letters, digits, `-` and
  `_`, 1 to 63 characters (`^[a-z0-9_-]{1,63}$`). Uppercase letters, spaces and
  any other character are rejected.
- On the help desk, the queue values are the **tags** of the options of an
  end-user-visible dropdown field ("Krateo queue"). A trigger routes by that tag
  to the support group, and the provider sets the field on the request through
  `custom_fields`.
- The value must therefore **exist as a dropdown option tag on the help desk**.
  A value with no matching option is valid against the schema but leaves the
  request unrouted: the schema cannot see the help desk, so the check is the
  operator's.

`routing.defaultPriority` stays optional.

The schemas are published under [`schemas/`](schemas/): `v2` is current;
`v1` and `v1alpha1` are legacy (see [docs/versioning.md](docs/versioning.md)).

### Critical actions (`capabilities[].gate`)

A capability whose `enforcement` is `acr` may carry an optional `gate`: the operations the platform refuses
unless the person has authenticated at the level in `requiresAcr`. It is additive: a chart without it is
unchanged.

```yaml
- name: decommission
  title: Delete an OpenStack installation
  enforcement: acr
  requiresAcr: "urn:krateo:loa:2"      # the level, and the only source of it
  gate:
    label: Deleting an OpenStack installation
    operations:
      - group: composition.krateo.io
        resource: openstacks           # a subresource in full: pods/exec, not pods
        verbs: [delete]
  rules:
    - apiGroups: ["composition.krateo.io"]
      resources: ["openstacks"]
      verbs: ["delete"]
```

| Field | Rule |
|---|---|
| `label` | Required. Plain text shown to the person, 1 to 160 characters. Never a double quote, `;` or backslash, never a control character (tab, line breaks and DEL included), never U+2028 or U+2029: the contract refuses the union of what the blueprint record guard refuses, so a chart that passes is not refused at registration for its label. |
| `operations[]` | Required, 1 to 50, one per group and resource (list all its verbs together). `group` (`a-z 0-9 . -`, may be empty only to be refused as the core group) and `resource` (`a-z 0-9 / -`) are lowercase. |
| `operations[].verbs` | Only `create`, `update`, `patch`, `delete`, `deletecollection`, `connect`. Reads (`get`, `list`, `watch`) cannot be gated by admission and are refused. |
| `operations[].group` | Never the core group (`""`), `rbac.authorization.k8s.io`, `admissionregistration.k8s.io`, `apiextensions.k8s.io` or `*`. |
| `operations[].resource` | Never `*` or a wildcard subresource. |

Beyond the schema, the validator refuses, with a message naming the capability and the operation:

- a gate on a capability whose `enforcement` is not `acr`, or without `requiresAcr`;
- more than 50 capabilities with a gate in one chart; a capability with a gate that has more than 100 rules, a `requiresAcr` outside `A-Z a-z 0-9 : . _ -`, or rule entries outside the characters the record guard accepts (`apiGroups` `a-z 0-9 . * -`, `resources` `a-z 0-9 * / . -`, `verbs` `a-z *`);
- an operation (group, resource, verb) that the capability's own `rules` do not grant: a gate can only
  restrict what the capability itself grants (`*` and `<resource>/*` in the rules cover, as in RBAC).

There is no condition, mode, policy name or level in `gate`: the platform writes them, and `requiresAcr` is
the only source of the level. Any such key is refused as an unknown property.

**Versions.** The field is a minor, backward-compatible addition to contract v2 (`version: v2` is unchanged).
A chart that uses it is read by the validator of this release; the validator of the release before it refuses
the chart (it does not know the key). A platform core that predates the field ignores it and renders the
capability exactly as before: **nothing is enforced** for the gate until the core is upgraded, and the
capability's `requiresAcr` annotation keeps showing as today. A chart without `gate` behaves the same on
every version.

### Console sign-in level (`sso.requiresAcr`)

Optional. The authentication level a person must have reached to sign in to the service's own console:

```yaml
sso:
  requiresAcr: "urn:krateo:loa:2"   # the same names as in capabilities[].requiresAcr
  deepLink:
    urlTemplate: "https://console.example.com/{project}"
```

It applies to the client declared in `identity.keycloak.client`. The value is 1 to 63 letters, digits, `:`, `.`, `_` or
`-`. When it is set, the validator also requires a `clientId` of 1 to 63 letters, digits, `.`, `_` or `-` that starts with
a letter or digit, and the protocol `openid-connect`. A chart without it is unchanged.

The field came with release 2.1.0, `version: v2` is unchanged. A chart that uses it takes the `values.schema.json` of that
release or a later one, because the copy of 2.0.0 refuses the key. A platform that predates the field ignores it.

## Interfaces

What the platform and a blueprint's adapter hand to each other at run time (identity federation, single sign-on, usage records, health, events and
alerts, when roles apply and are withdrawn, tags, the context of a support request) is in
[docs/interfaces.md](docs/interfaces.md). It is part of the contract.

## The validator (CI / pre-flight)

```console
$ go run ./cmd/contract-validator charts/sample-blueprint
✓ charts/sample-blueprint conforms to the Krateo blueprint contract (version v2)

$ go run ./cmd/contract-validator testdata/nonconformant-chart
✗ testdata/nonconformant-chart does not conform to the Krateo blueprint contract (8 error(s)):
  - /blueprintContract: missing properties: 'roleMapping', 'ticketing'
  ...
```

It accepts a chart directory or a plain values file, plus `-f` override files
(merged like `helm install -f`: maps merge, lists and scalars replace, and a
`null` deletes the key at any depth, so the validator sees the document Helm
would render). Schemas are embedded in the binary. Exit codes: `0`
conformant, `1` non-conformant, `2` usage/IO error.

Version selection is explicit and keyed by the values key:

| Document declares | Contract | Result |
|---|---|---|
| `blueprintContract` with `version: v2` | v2 | validated, no warning |
| `serviceContract` with `version: v1` / `v1alpha1` | legacy | validated, **deprecation warning** on stderr naming `blueprintContract` and saying v1 is read-only |
| both keys | - | **rejected** (ambiguous) |
| a version under the other generation's key (e.g. `v1` under `blueprintContract`) | - | rejected: unsupported version for that key |

Wire it into a blueprint chart's CI as the pre-flight check (see
[`.github/workflows/validate.yml`](.github/workflows/validate.yml) for the
green-path/red-path pattern used here).

## Enforcement placement

The contract is enforced **in the CMP layer only**: the core composition
engine stays use-case-agnostic and carries no contract logic.

1. **CI / pre-flight**: `contract-validator` (this repo) runs the full JSON
   Schema validation of the chart's values.
2. **Schema admission for free**: a blueprint chart adopts the contract schema
   verbatim as its own `values.schema.json` (the root allows extra
   blueprint-specific keys), so Helm validates on install **and** the
   composition CRD generated from it enforces the schema natively at
   admission, with zero engine changes.
3. **Admission**: the blueprint-contract policies of the public chart
   `oci://ghcr.io/krateo-blueprints/charts/blueprint-contract` (Kyverno
   `ValidatingPolicy`, Audit first). There is no attestation to stamp or
   forge: the chart reads the blueprint's descriptor itself and applies the
   contract's structural and cross-reference rules to it, and it binds a
   labelled CompositionDefinition to its blueprint record, whose chart url and
   version must equal the CompositionDefinition's `spec.chart`. The rules it
   checks are a subset of this repository's schema; the validator here stays
   the full check. v1 carriers are not evaluated by the chart (neither
   admitted nor refused).

### Markers

| What | v2 |
|---|---|
| CompositionDefinition label | `krateo.io/blueprint-contract: "true"` |
| Descriptor ConfigMap | `<name>-blueprint-descriptor`, label `krateo.io/blueprint-descriptor: "true"`, data key `blueprintContract.yaml` (the contract stanza itself, YAML) |

## Reference chart

[`charts/sample-blueprint`](charts/sample-blueprint) is a fully conformant
chart: its `values.schema.json` is a verbatim copy of
`schemas/v2/values.schema.json` (CI keeps them in sync), and its templates
show the canonical rendering of capabilities into aggregation-labeled
`ClusterRole`s, ABAC Kyverno policies, and the blueprint-descriptor ConfigMap.
The OpenStack blueprint is the first real consumer.

## Migrating from v1 (service contract)

The "service" concept has been removed: a service is a blueprint, and the v1
*service contract* is now the v2 *blueprint contract*. The field semantics
(identity, roleMapping, capabilities, sso, usage, health, tagging, ticketing)
are unchanged; only names change.

| v1 (legacy, read-only) | v2 |
|---|---|
| values key `serviceContract` | `blueprintContract` |
| `serviceContract.service` (`name`, `displayName`, ...) | `blueprintContract.blueprint` |
| `serviceContract.version: v1` | `blueprintContract.version: v2` |
| ConfigMap `<name>-service-descriptor` | `<name>-blueprint-descriptor` |
| ConfigMap label `krateo.io/service-descriptor` | `krateo.io/blueprint-descriptor` |
| ConfigMap data key `serviceContract.yaml` | `blueprintContract.yaml` |
| sample chart `charts/sample-service` | `charts/sample-blueprint` |
| Go module `.../service-contract` | `github.com/krateo-platformops/blueprint-contract-spec` |
| schema `schemas/v1/values.schema.json` | `schemas/v2/values.schema.json` |

To migrate a chart: rename the key and the `service` sub-object, set
`version: v2`, replace the chart's `values.schema.json` with
`schemas/v2/values.schema.json`, rename the descriptor template and its names per
the table, and re-run `contract-validator`.

**Migration window.** v1 stays accepted **read-only** (deprecated, never
modified; the legacy schemas are sha256-pinned in
[`schemas/LEGACY.sha256`](schemas/LEGACY.sha256)). During the window the
validator warns on v1, and the admission chart does not evaluate v1 carriers (`<name>-service-descriptor`, label
`krateo.io/service-descriptor`, key `serviceContract.yaml`).
The window ends **at least 4 weeks after the OpenStack blueprint ships v2, and
only once nothing pins a v1 chart**. At that point v1/v1alpha1 support is removed.
A document may declare only one of the two keys.

## Repository layout

```
schemas/                  published contract versions (v2 = current; v1, v1alpha1 = legacy, read-only)
cmd/contract-validator/   the CI / pre-flight validator CLI
internal/validator/       validation engine + tests
charts/sample-blueprint/  conformant reference chart (v2)
testdata/                 non-conformant charts (v2, v1) and a legacy v1 chart, for CI red/green paths
```
