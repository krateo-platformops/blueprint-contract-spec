# Contract interfaces

The [contract sections](../README.md#contract-sections-all-mandatory) say what a blueprint **declares**. This page says what
happens at run time: what the platform and the blueprint's **adapter** hand to each other, in which format, and when.

The adapter is whatever the blueprint runs, or relies on, to connect the service it manages to the platform. **MUST**,
**MUST NOT** and **MAY** are obligations of a conforming adapter. The validator checks the declaration, not the behaviour
described here: an adapter shows that it meets this page by being run.

## Identity federation

The platform's identity provider (Keycloak, OpenID Connect) is where people and their groups are. A service that joins the
platform trusts it and keeps no passwords of its own for them.

- The service MUST have the client `identity.keycloak.client.clientId` in the realm the platform operator names
  (`realmRef`), with the declared `protocol`. With OpenID Connect it uses the authorization code flow, as a confidential
  client or as a public client with PKCE (`S256`); no implicit flow and no password grant. With SAML the sign-in is started
  by the service. The service and its adapter MUST NOT ask a person for their platform password.
- The token or assertion MUST carry the person's groups in the claim `groupsMapper.claim`; `fullPath` says whether a group
  is written with its parents.
- Before trusting it, the service MUST check the signature against the issuer's published keys, that the issuer is exactly
  the expected one, that the audience is its own client, and that it has not expired.
- The person MUST be known by a stable identifier from the token, the same on every sign-in.
- Where the platform's identity provider is itself fed by another one, `idpBroker.alias` names it; the service still trusts
  only the platform's.

## Single sign-on

- **Entry.** A person signed in to the platform MUST reach the service without typing credentials again.
- **Deep link.** `sso.deepLink.urlTemplate` is the address of the service's console in the person's context. Its
  placeholders are `{org}`, `{tenant}`, `{namespace}` and `{project}`; a link with a placeholder not filled, or an example
  address, MUST NOT be shown to a person.
- **Before the redirect.** `preRedirect.type` `token-rescope` means a token for the person's context is obtained at
  `endpoint` first; `custom` is a step the blueprint MUST document; `none` or nothing means the link is followed directly.
- **Level at sign-in.** `sso.requiresAcr`, optional, is the authentication level a person must have reached to sign in to
  the service's console. It is named as in `capabilities[].requiresAcr`; the platform operator says which level of the identity
  provider that name stands for. It applies to the client `identity.keycloak.client`, with OpenID Connect. The identity
  provider asks for it during the sign-in; the service has nothing to add. Left out, the console asks for no level of its own.
- **What the link does not do.** It grants nothing: the service applies its own roles (below) to whoever arrives.
- **Logout.** With `sso.logout.mode` `oidc-backchannel` the service MUST accept a back-channel logout at
  `backchannelLogoutUrl`, check the logout token as above, and end the person's sessions. With `saml-slo` it MUST take part
  in single logout at `sloUrl`.

## Usage records

An adapter delivers consumption as usage records, `POST /v1/usage` on the platform's showback service.

**Delivery**

| | |
|---|---|
| Body | one record or an array of records, JSON |
| Authentication | `Authorization: Bearer <token>`: a Kubernetes ServiceAccount token issued for the audience `showback` |
| Permission | the platform operator lists the ServiceAccount together with the `source` values it may write |
| Accepted | `202` with `{"ingested": n}` |
| Refused | `400` malformed or invalid (an unknown field is an error), `401` no valid token, `403` a `source` the caller may not write. The whole request is refused: nothing of it is stored |
| Try again | `500`, `503` |

**Fields**

| Field | Obligation | Meaning |
|---|---|---|
| `org`, `tenant` | MUST | the names the platform knows the customer and the tenant by, as given to the adapter by the platform, never a name the measured service's users can set |
| `blueprint` | MUST | `blueprintContract.blueprint.name` |
| `metric`, `unit` | MUST | as declared in `usage.metrics[]` |
| `quantity` | MUST | not negative; see below |
| `windowStart`, `windowEnd` | MUST | RFC 3339; the window is `usage.interval` long and starts at a multiple of it, UTC |
| `resourceId` | MUST | stable identifier of the measured resource in the service |
| `source` | MUST | the adapter's own name; `ledger` and `charge` are the platform's |
| `tags` | MUST where tags exist | string to string; see [Tags](#tags) |
| `composition_id` | MUST when the resource belongs to a blueprint instance | the instance's UID |
| `blueprint_version` | MAY | the blueprint version of that instance |
| `class` | MAY | the value a price is chosen by, for example a size |
| `recordId` | MAY | left out, it is derived from the source, customer, tenant, blueprint, resource, metric and window (and instance and class when given, and the start of a later piece) |
| `piece_start`, `piece_end` | MAY | for part of a window only; see below |
| `piece_epoch`, `piece_lease`, `piece_lease_at` | MAY | which holder of the sampling lease sent a piece; all three or none |

The meaning of `quantity` follows the metric's `kind`: `gauge`, the level during the window, one value per window;
`counter`, the amount consumed inside the window, not a running total; `capacity`, the size available, which is not
consumption.

A **dimension** declared for a metric is sent as a tag whose key is the dimension's name.

**Reserved tag keys** are the declared dimension names, the keys the adapter adds itself to say where a record comes from,
and the platform's own: `basis`, `composition_id`, `blueprint_version`, `registry`, `storage_class`, `class`,
`sandbox_run_id`, `charge`, `charge_type`. The platform's and the adapter's value wins: a tag of the resource or instance
with a reserved key is not sent on the record, and the adapter MUST report it on the instance.

Sending the same window again replaces it (same `recordId`), so an adapter MUST retry on `500`, `503` and no answer. A value
that could not be measured MUST NOT be sent: never zero in its place.

**Part of a window.** A sender that covered only part of a window (for example when one process takes over from another)
adds to the body of the record `piece_start` and/or `piece_end`: RFC 3339 times inside the window, absent meaning the
window's own start or end. `quantity` is then the integral over that span divided by the whole window length, so the pieces
of a window add up. The sender MUST NOT send these fields unless `GET /v1/capabilities` answers `"usagePieces": true`.
`piece_epoch`, `piece_lease` (`<namespace>/<name>`) and `piece_lease_at` (the lease's creation, Unix seconds) let the
platform trim two overlapping pieces.

**Late windows.** The platform sets no deadline at delivery: a late record is rated at the price valid at `windowStart`.
A record older than the retention of raw records (13 months unless configured otherwise) is not kept.

## Health

Health is delivered as records in the platform's health store. This contract fixes the record; the platform operator gives
the adapter write access to the store. It is not sent through `/v1/usage`.

| Column | Content |
|---|---|
| `record_id` | first 32 hex characters of SHA-256 over `org`, `tenant`, `blueprint`, `component` and the window start (RFC 3339), each followed by a zero byte (the time in whole seconds) |
| `org`, `tenant`, `blueprint` | as in usage records |
| `component` | the part of the service; `_service` for the service as a whole |
| `status` | `OK`, `Warning`, `Critical` or `Unknown` |
| `reason` | short plain text, for example `http 503` or `timeout`; never a credential or response body |
| `checked_at` | time of the evaluation, UTC |

The window start in `record_id` is that of the `health.interval` window containing `checked_at`, aligned as for usage
records: a multiple of the interval, UTC.

Every `health.interval` the adapter MUST write one record per component and one `_service` record carrying the worst status
of the components (from best to worst: `OK`, `Warning`, `Unknown`, `Critical`). Silence is not a status: an expected
component that is not there is `Critical`, and a service that cannot be read at all is `Unknown`.

How the status is found depends on `health.source.type`:

- `endpoint`: an unauthenticated `GET` of `health.source.endpoint`, 5 seconds at most per step. An answer below 400, or
  401 or 403, is `OK`; another 4xx is `Warning`; 5xx is `Critical`. No connection, or a connection closed or reset before
  an answer, is `Critical`; no answer in time after connecting is `Unknown`.
- `metric`: derived from the blueprint's own usage metrics. The blueprint MUST document which metric and which limits give
  which status. When that metric is missing or too old to judge, the status is `Unknown`, never `OK`.
- `adapter`: the adapter evaluates the service's own signals. The blueprint MUST document what each status means.

## Events and alerts

What a service has to tell about an instance reaches the platform as Kubernetes `Event` objects about the blueprint instance.
The platform collects them and shows them, read-only, with the instance.

| Field of the `Event` | Content |
|---|---|
| `involvedObject` (or `regarding`) | the instance itself, with its `apiVersion`, `kind`, `name`, `namespace` and `uid`; not a resource the instance created |
| `type` | `Normal`, or `Warning` for anything that needs attention |
| `reason` | a short stable code, for example `VolumeAttachFailed` |
| `message` | plain text, naming the component of the service it is about; never a credential or response body |
| time | when it happened |

Customer, tenant and blueprint are not fields the adapter fills: the platform takes them from the instance. The blueprint
grants the adapter the right to create events where its instances are.

An **alert** of the service that concerns an instance is recorded as a `Warning` event when it is raised and a `Normal` event
when it clears. It is information: the platform does not acknowledge or change it in the service. To look deeper, a person
opens the service's own view (`sso.deepLink`).

A service with no events or alerts of its own says so in its documentation; health and usage are then enough. Capacity is
delivered as a usage metric of kind `capacity`.

Telemetry that a service sends to the platform's collectors is assigned to a customer and tenant by the platform, from where
it comes from; attributes by which a sender names a customer or tenant are not used.

## Roles: when they apply and when they are withdrawn

**Platform roles** are `org-admin`, `tenant-admin`, `operator`, `read-only`, `auditor` and `tenant-reader`; `roleMapping[].cmpRole`
names one of them. Each capability is installed with the blueprint as a `ClusterRole` that the roles named in `aggregateTo`
absorb, and it leaves them when the blueprint is removed.

**Native roles** are applied by the adapter, from the groups of the signed-in person (`identity.keycloak.groupsMapper`):

- A role MUST be in place no later than the person's first request after signing in to the service, without manual steps.
- A change of the person's groups MUST take effect no later than their next sign-in. A role the mapping no longer gives
  MUST be withdrawn then: adding is not enough.
- The adapter MUST NOT grant a native role that `roleMapping` does not give for the roles the person holds. A person with
  no mapped group gets no access.
- `scope` says where the native role is bound. It MUST NOT be bound wider than `scope` declares, and never into another
  customer's resources; with no `scope`, it is bound to the tenant's own.
- When a person's access to the platform ends (the account is deactivated, or holds no group), no new sign-in to the service
  may succeed.
- A session MUST NOT outlast `sso.logout.sessionMaxTtl`, and MUST end on the logout of `sso.logout.mode`. These two limit
  how long a withdrawn role can stay in use.
- Where the service lets a person create lasting credentials (keys, application tokens), the blueprint MUST document them
  and how they are withdrawn when the person's access ends.

## Tags

A tag is a key and a value. On the platform it is a label of the blueprint instance. A key has no prefix, only letters,
digits, `-`, `_` and `.`, starts and ends with a letter or digit, and is at most 63 characters; a value is at most 63.

With `tagging.native: true`:

- **Change:** the adapter MUST set the instance's tags on the resources it creates for that instance.
- With `tagging.remediation: true` it MUST also carry a later change to the resources that exist: add, change and remove.
  It changes only the keys it set itself.
- **Read:** the adapter MUST put the tags the resource carries in the service on that resource's usage records (except
  reserved keys, above).
- While the tags cannot be read, the adapter MUST NOT send the records as if the resource had none. It keeps the measured
  windows and sends them once the tags are read (late windows are accepted, see above), and reports the condition on the
  instance. A window it cannot keep until then is a window it could not deliver, and is reported as such.
- A tag the service cannot hold (`keyPattern`, `maxTagsPerResource`) MUST be reported on the instance, not dropped silently.

**Services without tags** (`tagging.native: false`): nothing is written to the service. The instance's labels are the only
record of the tags, and the adapter MUST put them, with `composition_id`, on every usage record of that instance, so that
reports by tag cover the service like any other.

## Support requests: the context that goes with them

A request raised from a blueprint instance carries its context, filled in by the platform; the person adds what happened.

| Context | From |
|---|---|
| customer | the help desk connection the request is raised through |
| instance | name, kind, API version, namespace (the tenant's) and cluster; its UID stays on the request object on the platform |
| blueprint | name and version |
| state | ready, not ready or paused, with the condition that explains it |
| role | how much the person may do on the instance: administrator, member or reader |
| queue | `status.ticketing.queue` of the instance |
| priority | chosen by the person |

What the blueprint delivers: it MUST publish `ticketing.routing.queue` as `status.ticketing.queue` on every instance, so the
request form can read it. `ticketing.category`, `ticketing.subcategory` and `routing.defaultPriority` are declarations for
the help desk's own routing; this contract does not require them on a request. A resource the service created that is not
itself a blueprint instance is named in the request's text.

The context is chosen fields only. Logs, manifests and secrets MUST NOT be attached automatically.
