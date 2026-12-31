# Changelog

## 2.1.0

Additions to version `v2`. A chart that validated with 2.0.0 still validates, and `version: v2` is unchanged.

- `sso.requiresAcr` (optional): the authentication level a person must have reached to sign in to the service's console, 1 to
  63 letters, digits, `:`, `.`, `_` or `-`. The validator also checks the client it applies to: a `clientId` of 1 to 63
  letters, digits, `.`, `_` or `-` that starts with a letter or digit, and the protocol `openid-connect`. To use it, a chart
  takes the `values.schema.json` of this release: the one of 2.0.0 refuses the key.
- Tag keys may contain a dot, as the names of Kubernetes labels do. **For adapters:** a key such as `cost.center` is a valid
  tag and is carried like any other.

## 2.0.0

First release in this repository: version `v2` of the blueprint contract.

- `schemas/v2/values.schema.json`: the sections every blueprint declares under `blueprintContract` (identity, role mapping,
  capabilities, single sign-on, usage, health, tags, support requests), with the optional `capabilities[].gate` for critical
  actions.
- `docs/interfaces.md`: the run-time interfaces between the platform and a blueprint's adapter.
- `docs/versioning.md`: how the contract is versioned, and what may change within a version.
- `contract-validator`: checks a chart, with values files as Helm applies them.
- `charts/sample-blueprint`: a conforming example.
- `schemas/v1` and `schemas/v1alpha1` (values key `serviceContract`) are kept read-only for charts not migrated yet.
