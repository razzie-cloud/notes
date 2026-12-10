# Notes development guide

- Independent Go service repository, included as the parent's `notes/` submodule.
  Keep source here and deployment coordination in parent/infra.
- Read `docs/architecture.md`. Storage setup follows Files with personal or
  admin-managed shared S3 connections and bucket/prefix notebooks with optional
  rclone crypt. Notes owns its storage settings and database tables.
- S3 is authoritative for Markdown/front matter and attachments. PostgreSQL
  connection/notebook/crypt recovery records are durable and need backups. Only
  objects, scans and River jobs are disposable. Do not describe the entire
  database as rebuildable or restore the superseded operator-bucket configuration.
- Scope notebook/content/crypt lookups by gateway UUID and notebook ID.
  Connection reads allow owned personal or shared records; only a signed gateway
  admin may create/edit/remove shared connections, including a demoted creator.
  Shared status is immutable. Shared-only user-ID prefixing locks while any user
  has an attached notebook. Keep the UUID outside crypt, export the effective
  recovery prefix, and invalidate conditional-write revisions for all attached
  notebook owners on a shared policy change. Preserve database scope triggers.
  Background discovery may enumerate settings internally; workers resolve their
  current owner and configuration before each job. Admin APIs and shared
  connection writes use the same verified signed admin role as Files; never
  authorize with a proxy marker or an unsigned role header.
- Use rclone's exported crypt APIs, never custom encryption. Conditional S3
  writes default on. Only the personal owner or a shared connection’s admin may disable them;
  then use connection-creator-owned PostgreSQL revision compare-and-swap keyed by
  connection UUID and effective bucket/exact mapped physical key. Keep notebook
  locks, policy row locks and compatibility physical-object locks on the same
  transaction, including reads/indexing; independent connections/external writers
  remain outside this coordination. Revisions survive notebook removal/reattach;
  mode changes, detached connection saves and connection deletion invalidate them,
  independent of the search index. Preserve opaque ciphertext ETags for
  storage/indexing and issue separate DB validators to editors/API clients.
  External writers can race the non-atomic check/upload in compatibility mode.
  Both encrypted and plain storage keep concurrency protection; S3 success
  remains successful if enqueueing fails. Isolate queue errors with a savepoint
  so they cannot roll back a successful write's revision record.
- Preserve connection-time egress checks, exact private endpoint exceptions,
  disabled redirects/proxies, and bounded downloads. Runtime uses no rclone
  subprocess, RC server, global fs aliases, application master key or secret volume.
- Per-object/page transactions and storage policy checks share a connection.
  Hold current settings row locks through S3 operations; read-only connection
  policy overrides notebook policy. Never cache credentials/policy across calls.
- Pinned notes are personal, path-bound durable `pinned_notes` preferences with
  an owner/notebook composite FK. Retain them across index rebuilds; notebook
  removal cascades them. Pin/unpin remains available for read-only notebooks and
  never changes Markdown, object validators or modified times. Sort pins before
  search rank/recent updates, then paginate; retain search/tag filtering.
- Default books (notebooks and diagram books together) use per-owner durable
  `notebook_preferences`, protected by a
  composite notebook/owner FK. The first notebook's default is saved by an insert
  trigger in the same transaction; later creations never overwrite a preference.
  Preference writes must remain available for read-only notebooks and never
  change notebook revisions or storage policy.
  Explicit notebook URLs take precedence; bare browser routes and the Notes
  header link resolve the saved default, then alphabetical fallback. Keep the
  API's explicit-selection requirement when multiple notebooks exist.
- Settings revisions prevent stale edits. Notebook physical/crypt settings are
  immutable; connection locations cannot change while notebooks are attached.
  Removing mappings cascades derived rows only; retain crypt recovery records
  and S3 objects. Never render stored credentials/passwords into normal forms.
- Scan cursors and jobs commit together. Only complete listings permit sweep;
  current HEAD is authority for absence. Preserve locks, conditional reads,
  revalidation, per-notebook isolation and cancellation/retry safety.
- Embedded PicoCSS/HTMX, local licenses and unchanged logo. Escape Markdown, no
  raw HTML or remote images. Markdown images load only note-owned attachments;
  inline responses require a byte-sniffed raster image. Binary options use Pico checkbox role=switch.
  Keep static mockups separate from live writes.
- Diagram books reuse notebook settings with immutable `notebooks.kind`. They
  share the single owner default preference with notebooks. Diagrams use the
  separate `diagrams/` namespace, with Markdown front matter and fenced Mermaid.
  Different kinds may share an exact connection/bucket/prefix only with matching
  encryption settings/passwords; same-kind and nested overlaps remain blocked.
  Their `objects.diagram_type` index is disposable;
  use the existing conditional save/lock/encryption and personal-pin paths.
  Keep explicit saves, retained conflict drafts and no diagram attachments/history.
  Mermaid renders only in the opaque sandbox document; never insert generated
  SVG into the main DOM or broaden the main page's script/style CSP.
- Editor saves retain the live DOM and in-memory file queue. Save the note through
  `/save` with `Accept: application/json`, record its new validator/front matter,
  then upload pending files through conditional attachment PUTs. Retry skips
  acknowledged uploads; never overwrite duplicate names. New notes can queue files
  before creation. Attachment removal uses its existing form route with JSON/204
  enhancement, retaining drafts and pending files. Preserve native form responses,
  current write validators, busy/draft history guards and cleanup after swaps.
- The sidebar attachment browser pages the owner/notebook index, then checks
  parent notes in storage. Only authoritative absence marks an orphan; failed or
  expired checks must never enable deletion. Orphan removal locks attachment and
  parent before policy/physical locks, rechecks absence and the current validator,
  and preserves managed read-only checks on the same transaction. S3 success
  remains success if indexing fails. Attachments are never automatically cleaned
  up. Keep native confirmation/forms, HTMX history, downloads and draft guards.
- Use the shared `static/account-header.css`, identical to Gateway and Files:
  shield, gateway-linked username and inline Administrator badge only for the
  verified signed admin role. Use public `gatewayidentity.AccountURL`, never the
  private discovery URL, and synchronize its helper/tests with Files. Settings
  stay in sidebar navigation. See parent docs/brand/README.md's header contract.
- Run gofmt, `go build ./...`, `go vet ./...`, `go test ./...`,
  `go test -race ./...`. Integration uses disposable loopback TEST_DATABASE_URL
  with random schemas and in-memory S3. Never test against production backends.
- Migration 00006 requires stopping/draining all Notes HTTP processes and River
  workers, migrating once, then starting only new replicas and reloading editors.
  No mixed-version rollout. Rollback must also stop/drain, migrate Down, restart
  the old release and reload editors; binary-only rollback is unsupported.
- Publishing, pushing and deploying require authorization. Report checks and
  limitations; Notes and landing images must be published before selecting tags.

When ACCESS_GATEWAY_URL / --access-gateway-url is configured, initialize
internal/gatewayidentity before serving. Require X-Auth-Request-Token on every
management route and verify its v4.public signature. The dedicated GET/HEAD
`/static/*` handler serves public embedded files before identity verification.
Verify issuer/audience/time, exact method/URI and UUID/name header equality. Cache public
keys only until expiry; discovery outages must not extend trust. Keep the verifier
and tests synchronized with the other S3 app's independent copy. Empty gateway URL
preserves trusted-proxy mode; public Files capabilities and health probes bypass
identity. Notes admin APIs require `IsAdmin`/`store.IsAdmin`, just like shared
connection writes: signed admin=true is mandatory; legacy proxy mode grants no
admin rights.
Use ordinary /forward_auth on Notes management paths; no X-Notes-Admin marker or
path-specific proxy admin policy is needed. Keep notebook ownership checks.

Broker discovery uses BROKER_TOKEN_FILE / --broker-token-file and optional
BROKER_CA_FILE / --broker-ca-file. Discovery URLs carry only public client IDs.
Keep internal/brokerdiscovery and its tests synchronized across first-party apps.
Never log discovery URLs or raw HTTP errors; no authentication fallback is allowed.

Connections support an optional fixed bucket, on personal and shared records.
Use `Connection.BucketFor` before mapping validation/storage access and under the
connection row lock when saving mappings. Never trust the read-only form field.
SQL triggers reject mapping overrides and connection restrictions incompatible
with any user's existing mappings. Clearing a restriction retains saved mapping
buckets. New connection forms and SQL defaults use path_style=false; retain
existing saved choices and explicitly enable it for the local S3 demo.

Use **connection** for saved S3 provider settings in UI labels, help, errors and
documentation. Reserve **storage** for the data, provider or physical location;
do not use it as another name for a connection. Preserve existing routes, form
fields and database identifiers when changing wording.

Public sharing uses a distinct SHARE_ORIGIN and capability-only /s/* router before
gateway verification. Never accept proxy identity there. Durable shares bind owner
and book ID with cascading deletion, plus an optional path; whole books expose
only their immutable content kind, never the physical S3 prefix. Only capability
lookup is unscoped. Every public request checks PostgreSQL for revocation/expiry;
no snapshot/credential cache or NATS grant. Parentless attachments stay private.
Reuse safe Markdown link scoping and opaque Mermaid rendering; public pages omit
management and owner controls. Password cookies are per-share, bounded by expiry,
and never bypass access checks. Share records/session keys belong in backups.

## Localization

Every UI change must include English source messages and Hungarian catalog entries,
including accessible labels, configured cards, browser copy and errors. Keep machine
identifiers and user content literal. Catalog files are BCP 47 tags; adding a catalog
registers its language automatically. Keep all catalogs' source keys and placeholders
in sync. Run the module tests (including translation coverage) and the parent's
`make test-localization`; inspect both languages/themes at mobile/tablet/desktop.
