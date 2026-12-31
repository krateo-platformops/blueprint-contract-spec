# Contract versioning

The contract is versioned by a `version` field inside its stanza. The stanza's
**key** identifies the generation:

| Version | Key | Status | Notes |
|---|---|---|---|
| `v2` | `blueprintContract` | **current** | Target for all new charts. |
| `v1` | `serviceContract` | deprecated, **read-only** | Accepted during the migration window with a deprecation warning. |
| `v1alpha1` | `serviceContract` | deprecated | Still validates with a warning. |

A version is valid only under its own key (`v2` under `serviceContract`, or
`v1` under `blueprintContract`, is rejected), and a document declaring both
keys is rejected.

## Rules

1. A chart declares the version it conforms to in
   `blueprintContract.version` (legacy: `serviceContract.version`); the
   validator picks the matching schema from `schemas/<version>/values.schema.json`.
2. **Within a version** only backward-compatible changes are allowed: new
   *optional* fields, relaxed constraints, documentation. Anything that would
   invalidate a previously-valid document requires a new version.
3. **Legacy versions are read-only**: their schemas and validation behaviour
   do not change (`schemas/LEGACY.sha256` pins them in CI).
4. Deprecation is surfaced, never silent: the validator exits `0` for legacy
   versions but warns on stderr, naming the replacement key.
5. **Window end.** v1 support is removed at least 4 weeks after the OpenStack
   blueprint ships v2 and once nothing pins a v1 chart.

## Additive changes within v2

| Change | Effect on a chart that does not use it | Effect of using it on an older consumer |
|---|---|---|
| `capabilities[].gate` (optional, `enforcement: acr` only) | none | the previous validator refuses the chart (unknown key); a core that predates the field ignores it and enforces nothing for the gate |
| `sso.requiresAcr` (optional) | none | the validator before 2.1.0, and a chart whose `values.schema.json` is the copy of an earlier release, refuse it (unknown key); a platform that predates the field ignores it |

Since 2.1.0 a tag key may contain a dot ([interfaces.md](interfaces.md#tags)). No field changes; an adapter that filters tag
keys lets it through.

The run-time obligations of [interfaces.md](interfaces.md) are part of v2. They add no field and change nothing in what
validates; a chart that validated before still validates. A later change that asks more of a conforming adapter is listed
in the CHANGELOG.

## v1 → v2 migration

See "Migrating from v1" in the [README](../README.md). v2 is a rename, plus one tightening (below):

| v1 | v2 |
|---|---|
| `serviceContract` | `blueprintContract` |
| `serviceContract.service` | `blueprintContract.blueprint` |
| `version: v1` | `version: v2` |
| `ticketing.routing.queue` optional, any non-empty string | `ticketing.routing` and `ticketing.routing.queue` required; `queue` matches `^[a-z0-9_-]{1,63}$` (a help desk tag) |

## v1alpha1 → v1 (historical)

| v1alpha1 | v1 |
|---|---|
| `capabilities[].kyvernoPolicyRef` (external policy reference) | inline `capabilities[].abac` object (`celExpression`, `match.kinds`, `message`) |
| none | new `cross-org` enforcement layer with `crossOrgRole` |
| none | optional `sso.deepLink.preRedirect` step |
| `ticketing.category`/`subcategory` only | adds optional `ticketing.routing` (`queue`, `defaultPriority`) |
