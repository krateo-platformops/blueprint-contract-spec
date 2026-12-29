# Changelog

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
