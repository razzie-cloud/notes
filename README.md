# Notes

Private Markdown notes, diagrams, tags, search and attachments for Razzie Cloud. Go service
with embedded PicoCSS/HTMX, gateway SSO, S3 storage, optional rclone crypt, and River
background indexing. See [architecture and API](docs/architecture.md) for contracts.

**Diagram books** in the sidebar have the same connection, bucket/prefix,
encryption and default controls as notebooks. One default is shared by both book
types. Each diagram book has landscape cards, search, type filters and personal
pins. Create flowcharts, sequence, class, state, ER and C4 diagrams with Mermaid
source, suggestions, starter templates and live previews. C4 includes context,
container, component, dynamic and deployment views. Save explicitly and
export `.mmd` or `.svg`; diagrams have no attachments or checkpoint history.
Their Markdown files live in a separate `diagrams/` directory within the book's
mapped S3 prefix (encrypted when configured). A notebook and diagram book may
share a bucket/prefix with matching encryption settings and passwords.

Storage setup follows **Files**: sign in, add an S3 connection, then attach a named
notebook to a bucket/prefix with optional encryption. Notes owns its own settings;
it does not reuse Files' saved credentials or directory records. No S3 credentials
or bucket are required in service environment variables or Swarm secrets.


## Public sharing

Use **Share** on a saved note or diagram, or **Sharing** in a book's controls.
The **Shares** sidebar page lists links across both book kinds, with copy/open
and confirmed revocation. Links can have a password and an expiration in minutes.
Whole-book shares include future content; all links show current saved content.
Recipients can read and download notes and their attachments, or view diagrams
and export source/SVG. Raw note downloads include custom front matter.

Configure `SHARE_ORIGIN` on a separate hostname and proxy only `/s/*` and
`/static/*` there, stripping gateway identity headers and preserving Host.
Do not add this hostname to the gateway allowlist. The parent stack configures
`shared-notes.localhost`; Swarm uses `shared-notes.<DOMAIN>` and needs DNS/TLS.
An empty `SHARE_ORIGIN` disables sharing. See the [sharing contract](docs/architecture.md#public-sharing).

## Shared S3 connections

Personal connections remain owner-managed. With `ACCESS_GATEWAY_URL` configured,
users whose verified gateway assertion has `admin=true` see a **Shared** switch
when adding a connection. It defaults off. Shared connections are available to
all users of this service, but only current administrators can add, edit or remove
them. This also applies to the original creator after demotion. Shared status
cannot change after creation; the database enforces this invariant. Legacy proxy
mode without signed gateway verification never grants shared-management rights.

A shared connection also has **Add user ID as a prefix**, initially off. With it
on, a mapping resolves to `s3://<bucket>/<gateway-uuid>/<mapping-prefix>/`; an empty
mapping prefix resolves to the user's UUID root. The UUID root sits outside
rclone encryption, preserving compatible crypt layouts within each user's root.
This switch cannot change while any user has an attached mapping. Detach mappings
to change it; no S3 objects are moved or deleted. Prefix-off connections allow
users mapping the same bucket/prefix to access the same objects.

Mappings, encryption passwords and recovery records remain personal. Users never
receive the shared S3 credentials. Files and Notes own independent connection
records: sharing within one service does not copy settings into the other.
The notebook form previews the effective path when choosing a connection.


### Fixed buckets and connection actions

Every connection card has **Use connection**, which opens directory/notebook
setup with that connection selected. Connection setup includes **Fixed bucket
(optional)**. Leave it blank to choose a bucket for each mapping. When set, the
mapping form fills that bucket and makes it read-only; changing the connection
updates this field and restores a draft bucket when returning to an unrestricted
connection. Handlers, storage constructors and locking SQL triggers reject bucket
overrides, including bucket-access tests. Omitted bucket values resolve to the
fixed bucket on the server.

A connection can be restricted to a bucket only if every existing mapping, across
all users, already uses it. Incompatible restrictions return a conflict. Clearing
the restriction preserves each mapping's saved bucket and never moves S3 data.

New connections default **Use path-style bucket addressing** off. Existing saved
choices are preserved. Enable it for providers that need it, including the local
`http://s3-demo:9000` fixture.

## Set up storage

1. Open **Connections → Add connection**. Choose AWS, Backblaze or another compatible
   provider; enter endpoint, region, path-style addressing, access/secret keys and
   an optional session token. A connection can be read-only. **Conditional writes**
   defaults on; turn it off for providers such as Backblaze that reject these
   requests. Notes then uses PostgreSQL optimistic revision checks for its own
   edits. Changes made by external clients during a save can still be overwritten.
2. Open **Manage notebooks** in the sidebar. The first notebook form appears inline;
   afterward, **Add notebook** opens a dialog. Choose the connection, bucket and a
   dedicated prefix. The notebook can also be read-only; connection policy takes
   precedence.
3. To encrypt, enable **Encrypt with rclone crypt** and enter the crypt password
   and optional salt/second password. Under **Advanced encryption settings**, set
   filename encryption, directory-name encryption, encoding and suffix to match
   your rclone configuration.
4. For a new encrypted notebook, confirm an **empty prefix**. Attaching existing
   encrypted data requires a known nonempty decrypted file path, such as
   `notes/example.md`, to verify the password before the mapping is saved.
5. Download **crypt recovery** and keep it securely. Removing a mapping leaves S3
   objects and recovery records intact. Removing a connection requires detaching
   its notebooks first.

Connection names, credentials, read-only policy and conditional writes can be updated. Leave secret
fields blank to keep their values; clearing a session token has a separate switch.
Connection location fields are fixed while notebooks are attached. A notebook's
bucket/prefix and crypt options are immutable: attach a new mapping to change them.
A notebook removal is configuration cleanup and never deletes bucket contents.

Notebook cards show their connection, effective access and encryption. **Edit notebook**
opens a dialog for name and read-only policy. Saves return to the notebook list;
errors retain the draft, and Cancel or Escape discards it. Direct Add/Edit links
also support full-page forms. Recovery records remain on the Notebooks page even
after removing their mapping.

Each notebook stores Markdown at `<prefix>/notes/<path>.md` and attachments at
`<prefix>/attachments/<path>.md/<filename>`. Encryption transparently transforms
these names/content through rclone crypt. The UI uses explicit save and opaque
write validators, preserves conflicting drafts and warns about unsaved changes.
The mockup-based sidebar, note library, tag collections and reader support both
automatic light/dark themes and mobile layouts. The split editor has title/tag
fields, live Markdown preview, and attachment downloads, uploads and removal.
**Add files** queues multiple selections, including before a new note's first save.
Remove pending files individually; **Create note** or **Save changes** saves the
note and uploads its queue with byte progress. Confirmed uploads are kept when a
later file fails, and retry skips them. Attached files retain their own **Remove**
action without discarding the current draft or pending files. Both lists use the
same file icons. Unsaved file selections stay in the editor's memory only.
Every notebook has a direct sidebar link; the selected notebook is highlighted
and read-only notebooks have a lock. Tags appear as wrapping hashtag links for
the current notebook. On mobile, notebook links use two columns. Choose **Make default**
next to a library title or on a notebook card to choose what Notes opens first.
A star marks the default in the sidebar, and **Default notebook** replaces its
button. The choice is stored per account in PostgreSQL and survives restarts.
The Notes header link opens that default; direct notebook links keep their
explicit destination. Your first notebook becomes the saved default automatically;
adding or renaming notebooks keeps that choice. After removing the default, Notes
opens the first remaining notebook alphabetically. Read-only and empty notebooks
can also be defaults. Changing a default preserves the current library filters.
Title/tag edits retain imported IDs, timestamps and other YAML front matter.
Embed an attached picture with `![Description](photo.png)` in the reader and live
preview. Use the attachment filename, with `%20` for spaces. Images appear after
uploading; remote images and raw HTML remain blocked. Preview never saves a draft.
Search and attachment lists update in the background.

Open **Attachments** in the current notebook's sidebar to browse its files,
search filenames or parent note paths, and download attachments. **Orphaned**
shows files whose parent note is confirmed missing in storage. Deleting or
externally moving a note retains its attachments; Notes never cleans them up
automatically. Writable notebooks offer confirmed deletion of an orphan, with
fresh parent and file checks. Read-only notebooks allow browsing and downloads.
Lists use 50-item pages and update with the background index; orphan counts
describe the verified files on the current page. Notebook switching keeps the
attachment browser open. The sidebar links remain available on mobile.

## Run locally

In the parent checkout, set local passwords in `.env`, including `S3_DEV_PASSWORD`:

```sh
docker compose --profile storage-demo up --build -d
```

Open `http://notes.localhost:8080`, then add a connection in **Connections**:

- Provider: Other; endpoint: `http://s3-demo:9000`; region: `us-east-1`.
- Path-style addressing: on; access key: `files-dev`; secret: `S3_DEV_PASSWORD`.
- Notebook bucket: `files-demo`; prefix: a new dedicated path, e.g. `my-notes`.

This demo bucket is **in-memory** and disappears when its fixture restarts. For
durable storage, enter your actual provider credentials in the UI instead. Private
HTTP endpoints require operator-managed egress exceptions, as they do in Files.

To run the service binary behind a trusted gateway/proxy, set `POSTGRES_URI` or
`POSTGRES_URI_FROM`, set its public `ORIGIN`, then `go run ./cmd/notes`. Startup works
with no connections; the first-use page guides you through setup. Do not
expose the service port directly: identity comes from trusted gateway UUID headers.

## Configuration

Environment variables have matching kebab-case CLI flags; flags override the
environment. The PostgreSQL password file overrides the URI password.

| Environment | Default / meaning |
| --- | --- |
| `SERVICE_PORT`, `ORIGIN` | `8080`, `http://localhost:8080`; exact public origin |
| `SHARE_ORIGIN` | Empty disables sharing; exact HTTP(S) origin on a separate hostname |
| `POSTGRES_URI`, `POSTGRES_URI_FROM` | Exactly one; discovery path `/v1/instances/postgres/notes/uri` |
| `POSTGRES_PASSWORD_FILE` | Optional password override |
| `S3_ALLOWED_PRIVATE_ENDPOINTS`, `S3_ALLOW_HTTP` | Empty, `false`; exact host:port exceptions; HTTP needs both |
| `SCAN_INTERVAL`, `INDEX_WORKERS` | `5m`, `4` indexing workers per replica; workers 1–32 |
| `MAX_NOTE_BYTES`, `MAX_ATTACHMENT_BYTES` | 2 MiB, 32 MiB; bounded transfers |
| `LOG_LEVEL` | `INFO`; also `DEBUG`, `WARN`, `ERROR` |

For Swarm, publish the Notes image and select `NOTES_IMAGE_TAG`. Two replicas share
PostgreSQL settings and jobs; no Notes-specific volume, master key, S3 environment
credentials or Docker provider secrets are needed. Rebuild/publish the landing
image to expose its Notes link. Deployment remains a separate operator action.

## Backup and rebuild

S3 is authoritative for note bodies, front matter and attachments. PostgreSQL has
**durable settings and secrets** alongside **disposable index/scan/River tables**.
Back up PostgreSQL as with Files: it contains connection credentials, bucket/prefix
mappings, crypt passwords, shares, password hashes and share-session signing keys. These are not reconstructed by scanning S3.
Encryption protects objects at the provider; Notes decrypts them on the server,
and the search index contains plaintext text. Protect database backups accordingly.

To rebuild, keep settings and enqueue reconciliation through the admin API. After
full database loss, restore a backup or re-enter connections, mappings and exact
crypt settings, then S3 scans reconstruct search. Preserve gateway identities too.
Without a backup or recovery passwords, encrypted content cannot be recovered.
Attaching an existing notebook schedules a scan automatically.

Upgrading the earlier operator-bucket prototype clears its **derived index only**.
Its old S3 objects remain untouched. Re-enter credentials through Connections and attach
its `<old-prefix>/<gateway-user-uuid>` prefix to recover the previous `notes/` and
`attachments/` layout. The obsolete deployment-wide S3 flags/secrets are removed.

## Verification

```sh
gofmt -w cmd internal
go build ./...
go vet ./...
go test ./...
TEST_DATABASE_URL='postgres://user@127.0.0.1:5432/disposable?sslmode=disable' go test -race ./...
```

Integration tests create/drop random schemas on disposable **loopback-only**
PostgreSQL; they skip without `TEST_DATABASE_URL`. S3 tests start in-memory servers
with conditional-write enforcement. The suite also checks compatibility with an
independent rclone filesystem. With conditional writes off, database optimistic
concurrency protects Notes edits, but cannot make external S3 writes atomic with
its checks. See the [verification record](docs/verification.md).
GitHub Actions run integration/race checks and publish tag-named GHCR images.

Static [design mockups](docs/mockups/README.md) remain separate read-only fixtures.

The header logo and Razzie Cloud name link to `LANDING_ORIGIN`
(`--landing-origin`, default `https://razzie.cloud`). Set this to the exact
HTTP(S) origin of your landing page, without a trailing slash. The adjacent
service name opens this app. Compose and Swarm set the landing origin for their
local/public domain.

Set `ACCESS_GATEWAY_URL` (`--access-gateway-url`) to the gateway's exact origin,
for example `http://access-gateway:8080` on the private container network, to
require signed proxy identity. Startup fetches `/.well-known/paseto-keys` and
fails if discovery fails. Expired key sets refresh on use; stale keys are never
accepted. Caddy must strip incoming `X-Auth-Request-Token` and copy the gateway's
value alongside UUID/name. The service verifies the PASETO signature, issuer,
public app `ORIGIN`, expiry, method, URI and matching identity headers.
All admin actions, including `/v1/admin/*` and shared-connection management,
require the verified signed `admin=true` role, following Files. Use ordinary
`/forward_auth` on every Notes path, including callbacks. Proxy role markers
such as `X-Notes-Admin` grant no authority. An empty setting retains trusted-proxy
header mode for ordinary access, but disables all admin actions. See the gateway's
[signed identity contract](https://github.com/razzie-cloud/access-gateway/blob/master/docs/reference.md#signed-proxy-identity).

## Broker discovery authentication

Set `BROKER_TOKEN_FILE` / `--broker-token-file` to a mounted per-client token
and add the public `?client=<client_id>` to each `*_URI_FROM` URL. The gateway
uses one token for its PostgreSQL and Valkey grants. Inline token parameters,
duplicate authentication parameters and invalid/unreadable token files fail
startup. Omitting the token-file option preserves tokenless discovery.
`BROKER_CA_FILE` / `--broker-ca-file` adds the operator CA for verified HTTPS;
normal system CA trust remains enabled. Discovery refuses redirects, limits
responses to 4096 bytes, uses five bounded attempts with five-second deadlines,
and emits diagnostics without URLs, tokens, response bodies or raw HTTP errors.
Authentication failures never retry without the configured credential.
