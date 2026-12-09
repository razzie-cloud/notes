# Implementation verification

## Automatic diagram discovery (2026-12-09)

Verified that diagram books already use the notebook attach/startup/periodic
scanner. Added `TestDiagramAutoDiscovery`, which uses independent producer and
consumer settings/index schemas and different owner UUIDs sharing one S3 fixture.
Real River jobs discover a nested diagram, reconcile a producer edit and remove
the consumer's index row after producer deletion. Plain and encrypted books are
covered, and note objects in the same prefix remain excluded. No production
behavior changed.

Build, vet, the full 222-test suite and the race suite passed against a disposable
loopback PostgreSQL container with in-memory S3 fixtures. The subsequent
cross-installation extension also passed with the race detector. Browser tests
and live storage-provider operations were not exercised for this regression-only
change; production mapping and scan diagnostics were inspected read-only.

## Diagram tile tags (2026-12-09)

Diagram tiles show the same bottom-left tag badges as note tiles, replacing the
redundant diagram-book link. Each badge opens the selected book's exact tag
filter through HTMX and remains clickable above the whole-card editor link.
Build, vet and isolated browser checks passed in both themes at
320/390/768/1440px, including special-character tags, independent click targets
and filtered-library navigation. Representative screenshots were inspected.
The full backend suite was not rerun for this template/CSS-only change.

## Sidebar tag lists (2026-12-09)

Notebook and diagram-book sidebars have an expanded native Browse tags disclosure
with nested hash/name/count rows and a selected-row highlight. Diagram books omit
the note-only library/attachment entries. Tags remain available on mobile. Tag
summaries use the selected book's immutable content kind and preserve owner/book
scope. Exact diagram tags combine with search/type filters and survive pinning,
search submission and pagination; summaries remain unfiltered.

Build/vet and the full PostgreSQL-backed unit/integration and race suites passed
against a disposable loopback container. Plain/encrypted regression cases check exact tag matching,
unfiltered summary counts and retained pin filters. Chromium checked both themes
at 320/390/768/1440/1920px: switching books, tag counts/selection, special-character
links, collapse/expand, mobile access, chevron/count alignment, HTMX shell retention
and overflow. The existing library/editor/browser checks also passed. Temporary
notebook and diagram sidebar screenshots were captured and inspected. Browser
fixtures use sample data; live gateway/provider acceptance remains separate.

## Book-removal button alignment (2026-12-09)

Cancel and Remove in the shared notebook/diagram-book removal dialog now use
identical typography, padding and line height. Browser checks cover equal heights,
aligned rows, narrow-screen wrapping, confirmation and overflow in both themes
at 320/390/768/1440px. Build, vet and the isolated library/editor browser checks
passed. The full backend suite was not rerun for this scoped CSS change.

## Gold creation buttons (2026-12-09)

Notebook and diagram-book libraries reuse one 40px plus-button template with gold
backgrounds in both themes and accessible New note / New diagram labels. Build,
vet and the isolated library/editor browser checks passed. Browser checks cover
both themes at 320/390/768/1440px, including creation icon sizing and gold color.
The full backend suite was not rerun for this template/CSS-only change.

## Shared editor actions (2026-12-09)

Note and diagram editors share a top-right icon toolbar ordered Save, Cancel,
Export, Share, Delete. Notes download saved Markdown; diagrams retain source/SVG
export. Cancel returns to the book library through the existing draft guard.
Successful saves update export/share paths and deletion revisions, including on
first creation. Read-only editors omit Save/Delete; saved-object actions stay
hidden until the first save. Deletion retains confirmation; note confirmation
explains that attachments remain stored.

Build, vet, full and race tests passed (database integration skipped without
`TEST_DATABASE_URL`). Isolated Chromium fixtures exercise saved/new/read-only
editors in both themes at 320/390/768/1440px. Checks cover action order, equal
40px controls, icon retention, failed saves, fresh deletion tokens, confirmation,
export dialogs and guarded Cancel. Temporary screenshots were captured and
representative mobile/desktop views inspected. Fixtures simulate save responses
and intercept deletions; database, S3 and live gateway acceptance remain outside
these browser checks.

## Diagram search alignment (2026-12-09)

Removed the filter labels' default bottom margin so the Search button shares the
fields' top and bottom edges. Build, vet and the isolated library browser tests
passed in both themes at 320/390/768/1440px, including equal control heights and
aligned edges when controls share a row. A desktop screenshot was inspected.
The full backend suite was not rerun for this CSS change.

## Library action buttons (2026-12-08)

Notebook and diagram-book libraries now use Files-style boxed share and mapping
removal icons on the right. Notebook and diagram creation use matching gold plus icons. Note and diagram tiles have independent share icons beside pins.
Diagram-book default badges align with their headings. Sidebar book counts are
removed, and add icons align with the uppercase section headings.

- `go build ./...`, `go vet ./...`, `go test ./...` and
  `go test -race ./...` passed. Database integration tests were skipped because
  `TEST_DATABASE_URL` was unset.
- `TestLibraryActionScopes` covers sharing visibility and escaped object scope,
  plus the existing revision and required-confirmation removal contract.
- `TestLibraryActionsBrowser` passed with Brave/Chromium: both themes, writable
  and read-only libraries, and 320/390/768/1440px widths. It checks overflow,
  badge alignment, independent tile targets, diagram rendering, confirmation,
  Cancel/Escape, focus restoration and delegated actions after HTMX swaps.
  Eight temporary desktop/mobile screenshots were captured; representative
  screenshots were visually inspected. No browser errors were reported.

Browser fixtures use real production templates/assets with sample data, without
SSO, PostgreSQL or S3. They do not execute mapping removal against a database.
The existing removal route keeps S3 objects and crypt recovery records.


## Public notes and diagram sharing (2026-12-08)

Implemented individual and whole-book read-only shares for both book kinds,
optional passwords/expiration, a Shares sidebar page, copy/open/revoke controls,
safe public readers, attachments, search/pagination and sandboxed diagram exports.
Migration 00013 adds durable owner/book-bound capabilities without S3 changes.
Every public request checks PostgreSQL; no authorization cache or NATS grant.

Validation used an isolated PostgreSQL 17 container on a disposable loopback port
and in-memory S3 fixtures, including crypt and coincident notebook/diagram roots.
Build, vet, full tests and the race suite passed (218 tests across 13 packages).
Tests cover path/owner/kind isolation, parentless attachments, read-only sharing,
admin-managed user-prefixed connections, signed gateway boundaries, password
cookies across replicas, rate/concurrency limits, expiration, immediate peer
revocation, byte ranges, index rebuilds and mapping deletion/recreation.

The headless Chromium sharing regression passed in light/dark at 390/768/1440px.
It exercises real HTTP handlers/storage, public HTMX navigation and fresh history,
native wrong-password/retry/unlock, Mermaid's opaque renderer and SVG exports,
retained share-form drafts, create/revoke, editor draft guards and sharing directly
after the first save of either content kind. Revoked navigation shows focused
feedback. Production screenshots in `docs/screenshots/shares-*` were visually
inspected; the test uses real loopback hosts to reach Chromium's isolated frame.

Parent Compose (normal, storage-demo and none modes), Swarm interpolation with
example settings and placeholder image tags, and Caddy adaptation/validation in a
network-disabled disposable container passed. The test database was removed.
No external S3 provider, live gateway sign-in, production DNS/TLS, image
publication or deployment was exercised. Public libraries and attachment lists
retain the existing index's eventual consistency and bounded attachment listing.

## Sidebar book creation (2026-12-08)

Added labeled plus links beside both Notebooks and Diagram books headings.
They load the existing management creation dialog through HTMX, retaining the
current page, URL/history and editor draft; closing restores the invoking link's
focus. Native links retain the full-page fallback. Without a connection, the
same dialog offers connection setup. Dialog-loading feedback now has one target
in every page shell, including libraries and editors.

Extended presentation/integration coverage checks both links, a single feedback
target, and connection-free dialog fragments for both categories. The production
browser suite checks both dialogs, correct hidden kinds, focus and retained
URL/history at 320/390/768/1440px in light/dark, retained editor drafts, and real
creation from both library sidebars. Per-theme fixture books are removed before
the next theme. Updated production screenshots were visually inspected.

Build, vet, full tests and race tests passed (208 tests across 13 packages), plus
the final standalone browser suite. Verification used disposable loopback
PostgreSQL and S3 fixtures; the test database was stopped. Live SSO was not
retested.

## C4 diagrams (2026-12-08)

Added C4 context, container, component, dynamic and deployment families to the
existing type picker, library filters and Markdown metadata validation. Each has
a starter, syntax reference, insertion snippets and current-source alias
suggestions. The existing Mermaid 12.4.1 bundle already includes these renderers;
no dependency or database migration was needed. C4 SVGs have a white background
so the standard C4 palette and dark relationship labels stay readable in dark
mode and exported files. The renderer allowlist admits only the five new C4
headers, retaining the existing sandbox, source limits and SVG sanitization.

Persistence coverage saves, indexes, filters and reopens all five families in
plain and encrypted storage. The production Chromium suite renders all library
previews and C4 starters/snippets, checks aliases and pristine type switching,
saves/reopens each family, and verifies actual `.mmd` and sanitized `.svg`
downloads (including the white SVG background). Both themes passed at
320/390/768/1440px with no overflow or browser/CSP errors. Updated screenshots
include light/dark C4 context editors, visually inspected.

Build, vet, full tests and race tests passed (208 tests across 13 packages), plus
the final browser suite. Verification used disposable loopback PostgreSQL and S3
fixtures; live gateway SSO was not repeated. The disposable database was stopped.

## Diagram starters and zoom alignment (2026-12-08)

Fixed starter lookup to read the HTML template's `content` tree. Untouched new
source follows diagram-type changes; source input (including suggestions,
clearing or editing back to a template) stops replacement. Explicit starter
replacement retains cancellation/confirmation for edited content. Saved diagrams
and failed drafts never switch source automatically.

Extended `TestDiagramsBrowser` to exercise all five starters, title-only edits,
source preservation, blank source, suggestion edits, cancel/accept replacement,
preview and line-number refresh, and saved-source preservation. A separate
subagent fixed zoom text alignment by removing Pico's inherited button bottom
margin within `.zoom-controls`. Browser text-center assertions now guard that
alignment in both themes at 320/390/768/1440px; production screenshots refreshed.
The subagent also visually checked desktop dark and mobile light screenshots.

Build, vet, full tests and race tests passed (208 tests across 13 packages), plus
the final production browser suite using disposable PostgreSQL/S3 fixtures.
No live SSO checks were repeated.

## Shared notebook and diagram storage roots (2026-12-08)

The overlap guard now permits one notebook and one diagram book at exactly the
same connection/bucket/prefix, including the empty prefix. Their physical
`notes/` and `diagrams/` directories remain separate. Encrypted mappings must
have identical passwords, salt and crypt settings so listing either mapping
can decrypt the shared root. Same-kind, nested and incompatible roots remain
blocked under the existing creation lock.

`TestNotebookAndDiagramBookSharedRoot` creates equal-name books through the HTTP
handler, saves a diagram with the same filename as an existing note, checks
separate S3 contents and indexes, and rejects unsafe overlaps. It covers plain
and encrypted storage with both conditional and compatibility writes.
Build, vet, full tests and race tests passed (208 tests across 13 packages) using
disposable PostgreSQL/S3 fixtures. The local Air service rebuilt successfully.
Browser checks were not repeated for this storage-validation fix and help text.

## Book-name upgrade repair (2026-12-08)

The active development database had already applied migration 11 with the old
`UNIQUE(owner,name)` constraint. The intended per-kind constraint in an edited
version 11 therefore had not taken effect. Migration 12 applies the change as
a new version; version 11 is restored to its original kind-only schema change.
The local development service applied version 12 automatically, and a read-only
query confirmed `UNIQUE(owner,kind,name)` with the existing demo notebook intact.
No books or S3 objects were created or changed for that verification.

`TestBookNamesUpgradeFromAppliedVersion11` reproduces the old constraint, upgrades
to version 12, allows equal names across kinds, keeps duplicate names within a
kind blocked, and preserves the existing default. Prefix overlaps and duplicate
book names now have distinct HTTP feedback while retaining generic conflict
compatibility. `TestNotebookConflictMessages` verifies those messages retain the
existing feedback target. The shared-root exception is documented below. Build/vet and full/race suites passed (203 tests across 13 packages)
using isolated PostgreSQL/S3 fixtures. The disposable test database was stopped.


## Diagram books and shared defaults (2026-12-08)

Diagram books now reuse notebook setup, encryption, recovery, read-only policy,
personal pins and removal mechanics. They appear in their own sidebar list and
settings page. One existing owner-keyed default preference covers both book
types; choosing either clears the previous default, and Notes opens that book.
Diagrams use the separate `diagrams/` directory within their mapped S3 prefix.
No diagram-content migration is performed. Migration `00011` adds immutable book
kinds without replacing saved defaults/settings. Migration 12 applies kind-scoped
name uniqueness to already-upgraded databases.

Verification uses disposable loopback PostgreSQL, random schemas, in-memory S3
and Brave/Chromium, with no production storage:

- Build/vet passed. Full and race suites passed with 201 tests across 13 packages.
- `TestDiagramBookSetupDefaultsAndNamespaces` covers the reused create form,
  equal names across the two categories, switching the one default both ways,
  opening that default, exact physical S3 paths, route-kind isolation, namespace
  indexing, immutable book type, default fallback and retained S3 on removal.
  Existing diagram persistence tests cover encrypted/plain storage, conflicts,
  read-only policies, pinning and rebuilds in diagram books.
- `TestDiagramsBrowser` covers library/editor/management in both themes at
  320/390/768/1440 pixels (24 layouts). It creates/removes a real diagram-book
  mapping through the shared UI, switches the default from notebook to diagram
  book and back, verifies launch selection and retains the existing source-save,
  draft, navigation and export acceptance checks. Desktop checks measure matching
  header/body/footer boundaries, including expanded help. Panels now use equal
  columns and row heights without the former section margins or textarea resize
  mismatch. Twelve diagram screenshots were saved; representative desktop/mobile
  light/dark editor and book-management screens were visually inspected.
- Existing default, navigation, sidebar and language browser regressions passed.
  Whitespace checks passed. Temporary HTTP/browser fixtures and the dedicated
  PostgreSQL container were stopped after verification.

Live SSO/S3, other browser engines and a Docker image build were not exercised.
Nothing was committed, pushed or deployed.

## Diagrams (2026-12-08)

Implemented the reviewed Notes sidebar/library/editor design with live Mermaid
12.4.1 rendering. Landscape cards, notebook/type filters, search, durable personal
pins, five diagram types, starter templates, source/identifier suggestions,
syntax diagnostics, zoom/Fit and current source/SVG exports are available.
Diagrams use ordinary notebook Markdown, encryption and conditional explicit
saves, with retained drafts and no attachments or checkpoint history. English
and Hungarian app copy are included. See [the reference](architecture.md#diagrams).

Migration `00010_diagrams.sql` adds only derived classification and its listing
index. Tests verify plain/encrypted S3 round-trips, metadata preservation,
unfinished source, legacy custom metadata, note/diagram separation, owner and
notebook scoping, conflict drafts, read-only writes/pins, deletion and rebuilding
the index from authoritative S3. The older physical-version migration test now
targets its own migration rather than asserting that all future migrations leave
the entire shape of the objects table unchanged.

Verification used a disposable PostgreSQL 18 container bound to loopback, random
schemas, in-memory S3 fixtures and headless Brave/Chromium:

- `gofmt`, `go build ./...` and `go vet ./...` passed. Full tests and
  `go test -race ./...` each passed 200 tests across 13 packages, with database
  integration enabled. Browser tests ran separately with their opt-in flag.
- `TestDiagramsBrowser` renders both screens in light/dark at
  320/390/768/1440 pixels (16 layouts), with actual Mermaid previews of all five
  types, one primary heading, visible mobile identity/navigation, landscape cards,
  gold keyboard outlines and no page overflow. It exercises assisted insertion,
  explicit saves retaining the editor DOM, unfinished-source saves, last-valid
  preview retention, blocked stale SVG export, cancellation of dirty navigation
  and fresh Back restoration. HTTP failure/conflict/session/read-only responses
  retain the source and validator before retry. New diagrams save in the selected
  notebook, which becomes fixed after saving. Actual downloaded `.mmd` and `.svg`
  files are inspected. Eight production screenshots were captured; representative
  desktop/mobile light/dark views were visually inspected.
- Existing `TestNotesNavigationBrowser`, `TestNotebookCardsBrowser`,
  `TestNotebookSidebarBrowser` and `TestNotesLanguageBrowser` passed alongside the
  diagram check. The five browser checks reported no JavaScript exceptions or
  unexpected parent-page CSP violations. Generated SVG remains outside the main
  DOM; the renderer has a separate opaque sandbox and CSP.
- Parent/component whitespace checks passed. Temporary HTTP/browser fixtures and
  the dedicated PostgreSQL container were stopped after verification.

Production SSO/S3, other browser engines and a Docker image build were not
exercised. No commits, pushes or deployment were performed.

## Notebook cards and pins (2026-12-06)

The notebook library implements the reviewed portrait paper cards in both system
themes. Cards use the full content column, formatted bounded Markdown previews,
conditional bottom fades and independent tags/pin controls. Whole-card reader
links and keyboard focus have gold outlines. The two redundant help boxes were
removed. Existing notebook defaults, read-only guidance, search, tags, attachment
counts, pagination, reader/editor navigation and draft protection remain available.

Migration `00009_pinned_notes.sql` adds durable personal, path-bound preferences
with a notebook/owner composite FK. Pins survive index rebuilds and are removed
with notebook mappings. They never write Markdown or change object validators or
modified times, so pinning is also available in read-only notebooks. Notes lists
sort pins before search ranking or recent updates and apply pagination afterward.
Search and tag filters still constrain results. Pin/unpin forms use explicit,
idempotent desired states, retain the filtered library and preserve normal native
form fallback. The list API includes the additive `pinned` boolean.

Verification used an isolated, volume-free PostgreSQL container on a loopback
port, random schemas, in-memory S3 and headless Brave/Chromium:

- `gofmt`, `go build ./...` and `go vet ./...` passed. Full tests and the race
  suite each passed 194 tests across 13 packages, with database integration
  enabled. Browser tests run separately with their opt-in flag.
- `TestPinnedNotes` covers persistent/idempotent pin and unpin, search/tag filtering,
  pinned-first pagination, owner/notebook isolation, foreign-owner FK rejection,
  read-only connection access, same-origin rejection, invalid/missing paths,
  index removal/rebuild survival, unpin ordering and notebook-removal cascades.
- `TestNotebookCardsBrowser` exercises real handlers and PostgreSQL writes at
  320/390/768/1440/1920 pixels in light/dark (ten layouts): portrait ratios,
  long/short previews, safe formatted Markdown, clipped-link keyboard exclusion,
  pin movement, reload persistence, retained focus, failed pin/retry, stable
  shell/history, whole-card and independent tag targets, search/no results,
  HTMX reader/library navigation and Back restoration. No unexpected HTTP,
  browser or CSP errors occurred.
- Existing notebook-default and navigation browser checks were updated from row
  borders to independent paper-card geometry and gold focus/hover behavior.
  The maintained browser regressions also cover sidebar, localized responses,
  attachments, defaults, navigation/history and editor draft guards.
- Four production screenshots were captured alongside the mockup screenshots;
  representative desktop/mobile views were visually inspected in both themes.
  Whitespace checks passed. The test database and browsers were removed after use.

Screenshots: [light desktop](screenshots/notebook-cards-light-1440.png),
[dark desktop](screenshots/notebook-cards-dark-1440.png),
[light mobile](screenshots/notebook-cards-light-390.png), and
[dark mobile](screenshots/notebook-cards-dark-390.png).

Migration 00009 is additive and runs through the normal startup migrator. Rolling
it back removes personal pins only, leaving Markdown and notebook settings intact.
No live SSO/provider acceptance, other browser engines, image build, publication,
push or deployment ran.

## Attachment browser (2026-11-23)

Notes implements the reviewed attachment browser at `/attachments`, reached from
the selected notebook's sidebar on desktop and mobile. All / Orphaned categories,
literal filename/path/title search, downloads and pagination use the normal HTMX
layout navigation. Notebook switching retains the browser. Writable orphan rows
open a confirmation with safe initial focus and native form/page fallbacks.

The index supplies bounded candidate pages and global file totals. Storage checks
establish parent absence; a missing index row, unreadable parent or timed-out check
cannot enable deletion. Orphan summaries count the confirmed entries on the
current candidate page rather than claiming an unchecked notebook-wide total.
Deletion locks the file and parent note, rechecks parent absence and the current
file validator, and retains managed owner/notebook/read-only policy checks.
Files remain stored when notes disappear; no automatic cleanup runs.

Validation used a disposable loopback PostgreSQL container, random test schemas,
in-memory S3 and headless Brave/Chromium:

- `gofmt`, `go build ./...`, `go vet ./...`, `go test ./...` and
  `go test -race ./...` passed. Both full suites passed 192 tests. Integration
  cases cover plain/encrypted notebooks with S3 preconditions enabled/disabled,
  unindexed parents, unknown storage state, restored parents, stale validators,
  owner isolation, invalid keys, read-only policy, literal search, 50-candidate
  pagination, immediate index repair and the parent lock held during deletion.
- All five maintained browser regressions passed:
  `TestAttachmentOverviewBrowser`, `TestAttachmentsBrowser`,
  `TestNotesNavigationBrowser`, `TestNotebookSidebarBrowser` and
  `TestDefaultNotebookBrowser`. The new overview test exercises real handlers,
  downloads and deletion in both themes at 320/390/768/1440 pixels, including
  keyboard categories, sidebar state, search/history, stable shell, confirmation
  cancellation/reopening, history while a confirmation is open, deletion without
  extra history entries, retained filters, failures/retry, restored parents,
  read-only/empty notebook switching and dirty-editor navigation guards.
- Twenty overview screenshots were captured under
  `/tmp/notes-attachment-browser-<theme>-<state>-<width>.png`. Representative
  desktop/mobile, list, empty, read-only and confirmation images were visually
  reviewed in both themes. Search/button widths, baselines, file icons, action
  touch targets, assets, headings, overflow and CSP checks passed. Browser testing
  corrected a rapid confirmation reopen/submit binding race; screenshot review
  corrected inherited Pico submit widths and mobile tag visibility.
- Shared account-header CSS equality and Git whitespace checks passed. The
  temporary HTTP/browser fixtures and PostgreSQL container were removed. Local
  sockets and browser execution required sandbox escalation.

No migration or dependency changes were required. Live SSO, external S3 providers,
publication and deployment were not exercised. Indexed listings remain eventually
consistent; external writers and independently coordinated mappings cannot share
an atomic transaction for parent restoration and attachment deletion. An
unacknowledged deletion must be checked by refreshing its listing.

## Save-time attachment queue (2026-11-23)

The production editor implements the reviewed attachment mockups: repeated
multi-file selection, individual pending removal, matching file icons, a Save
action that writes the note before uploading its queue, and byte progress.
New notes support attachments before their first save. Existing/newly uploaded
attachments retain download and conditional Remove controls. Save/removal keeps
the current editor; failures retain drafts, pending files and confirmed upload
results. Retry skips acknowledged uploads. Native save/removal responses remain
available alongside the JSON enhancement.

Validation used a disposable loopback PostgreSQL container with memory-only data,
random test schemas, in-memory S3, and headless Brave/Chromium:

- `gofmt`, `go build ./...`, `go vet ./...`, `go test ./...` and
  `go test -race ./...` passed. The full/race suites each passed 169 tests.
  New integration coverage checks JSON save/metadata/validators, failure and
  duplicate-write handling, owner isolation, read-only policy and JSON removal
  in encrypted notebooks with conditional writes both enabled and disabled.
- The opt-in `TestAttachmentsBrowser`, `TestNotesNavigationBrowser`,
  `TestNotebookSidebarBrowser` and `TestDefaultNotebookBrowser` passed. The
  attachment check uses real HTTP handlers and actual browser uploads/downloads,
  verifying exact bytes, zero-byte files, keyboard chooser activation, repeated
  selection, pending removal/reselection, duplicate/invalid/oversized rejection,
  byte progress, new/existing saves, retained URLs/history/shell, partial retry,
  attached removal/failure/retry, stale note conflicts, expired sessions, and
  read-only controls. Both themes cover 320/390/768/1440-pixel widths.
- Twelve production screenshots were captured; representative light/dark
  mobile/desktop pending, progress and saved states were visually inspected.
  Alignment, overflow, CSP and browser-error assertions passed. A navigation
  test now waits for its history response's element without asserting while
  that response is still in flight.
- Shared account-header CSS equality, local documentation links and
  `git diff --check` passed. The temporary browser/HTTP fixtures and PostgreSQL
  container were removed. Local sockets required running outside the sandbox.

This does not establish live SSO or production S3 acceptance. No publication or
deployment ran. An unacknowledged write can already exist after a lost response;
retry preserves conditional create/update checks and reports conflicts rather
than overwriting it. The browser queue is not persisted across page exits.

Verified on 2026-11-10 using Go 1.27, disposable loopback PostgreSQL 14 with data
under `/tmp`, random integration schemas, and in-memory S3. No production data,
Docker context, live deployment or external provider was changed.

## Consistent signed admin authorization (2026-11-19)

Notes maintenance APIs now use the same `gatewayidentity.IsAdmin` role check as
Files and both apps' shared connections. The old `X-Notes-Admin` marker grants no
authority. Legacy proxy mode denies all admin actions. Parent Caddy and Swarm
labels use ordinary `/forward_auth` for every Notes path, including callbacks.
Publish/select an updated Notes image before applying the simplified proxy rules.

Validation used Go 1.27, a temporary loopback PostgreSQL 17 container with random
test schemas, and the in-memory S3 fixtures:

- `gofmt`, `go build ./...`, `go vet ./...`, `go test ./...` and
  `go test -race ./...` passed in Notes. Regression cases cover missing signatures,
  members with forged role headers, legacy-mode rejection, signed admin access
  without a marker, read-only notebook maintenance and cross-owner denial.
- Parent Compose validation passed with `.env.example`, both with and without
  the `storage-demo` profile. Swarm Compose validation passed with the example
  environment and placeholder image tags. Notes and Files management route labels
  match exactly, and signed verification remains enabled. No deployment was performed.
- The cached Caddy image adapted the real parent Caddyfile successfully. Twelve
  isolated loopback cases using that generated Notes route and auth/backend stubs
  verified identity stripping/copying, anonymous redirects, callback protection,
  original method/URI preservation and ordinary auth for maintenance APIs.
- `git diff --check` passed in the parent and affected submodules. The independent
  Files/Notes verifier implementations remain identical apart from their comments.

The opt-in browser navigation test was skipped. No real passkey/SSO flow, live
Swarm rollout or external S3 provider was exercised. The routing stubs check
proxy transport; actual PASETO/role enforcement is covered by Notes tests.

## Separate notebook settings page (2026-11-11)

The reviewed notebook concept is implemented at `/notebooks`, separately from
Connections. Empty storage links to connection setup; the first notebook form is
inline, while populated pages use cards and Add/Edit dialogs. Saves refresh the
notebook list, and errors retain browser drafts. Advanced crypt options, recovery
downloads, immutable locations, owner scoping and revision checks remain.

Validation used a fresh loopback PostgreSQL cluster, random integration schemas
and in-memory S3:

- `gofmt`, `go build ./...`, `go vet ./...`, `go test ./...`, and
  `go test -race ./...` in Notes. Regression coverage includes empty/list/fallback
  forms, selected sidebar state, escaped metadata, creation fields, safe error
  fragments, encrypted creation, effective read-only policy, owner isolation,
  immutable settings, stale revisions, redirect destinations and recovery
  retention after removal.
- Chromium checked 48 layouts and eight complete real-handler workflows across
  light/dark at 320, 390, 768 and 1440px. Checks covered one primary heading,
  loaded branding, unique IDs, overflow, dialog focus/return, Cancel/Close/Escape,
  encryption controls after swaps, validation draft retention, real saves,
  connection location locks and recovery downloads. One deliberately aborted
  save verified network-error draft retention. The final pass had no page or CSP
  errors; desktop/mobile screenshots under `/tmp` were inspected visually.
- A JavaScript-disabled Chromium context verified ordinary full-page notebook
  create/edit/remove and fallback forms. Parent and Notes `git diff --check`
  passed. The temporary browser harness was removed.

No external storage provider, gateway login flow, image publication or deployment
was exercised. The checked-in mockups remain separate design references.

## User-managed storage correction

The operator-bucket implementation has been replaced with Files-style setup:
owner-scoped connections, bucket/prefix notebooks, optional rclone crypt and
PostgreSQL-backed credentials/recovery. PostgreSQL settings are durable; only
content index, scan progress and jobs are rebuildable.

Checks performed:

- Notes: gofmt, `go build ./...`, `go vet ./...`, `go test ./...`,
  and `go test -race -timeout 180s ./...` with TEST_DATABASE_URL set.
- New tests cover connection setup and blank-secret retention; storage/recovery
  owner isolation; settings revision conflicts; wrong crypt password rejection;
  refusal to initialize an occupied prefix; encrypted/plain CRUD; ciphertext
  preconditions; read-only connection precedence on old handles; detach/recovery
  retention; reattach verification; encrypted import, update, delete and rebuild
  after wiping only derived tables; and transaction reuse with a one-connection
  pool. Existing scan/race/retry/Unicode/search tests remain in the suite.
- Independent rclone S3+crypt filesystem interoperability: rclone reads Notes'
  ciphertext, Notes reads rclone-written files, and both listing/metadata paths
  work. Tested standard and off filename encryption with base64 encoding; normal
  encrypted service tests use base32. No custom encryption is implemented.
- Chromium against the running Notes service with **no provider credentials in its
  environment**: first-use setup, add S3 connection, create encrypted notebook,
  explicit save/conflict with preserved draft, encrypted attachment upload/download,
  secret-free normal forms, owner-only recovery, detach preserving content/recovery,
  wrong-password rejection, verified reattach, eventual Hungarian search, notebook
  selection, read-only connection enforcement, light/dark themes and 390/1440px
  content/settings layouts. No JS/CSP errors. Browser checks caught and fixed
  select labels whose accessible names included their option text.
- Parent: `docker compose --env-file .env.example config --quiet` passes without
  Notes provider credentials. Swarm: `make -C infra ENV_FILE=.env.example config`
  with placeholder image tags and DOMAIN=example.test passes without a Notes
  bucket setting or provider Docker secrets. deploy.sh no longer requires them.
- `bash -n infra/deploy.sh scripts/update-image-tags.sh`, and `git diff --check`
  in the parent and changed submodules.

## Earlier vertical-slice verification retained

The preceding implementation also passed Files build/vet/full tests against the
same disposable PostgreSQL, plus `go test -race ./internal/devs3` for its conditional
S3 development-fixture change. That Files code is unchanged by this correction.
The landing Notes card/navigation passed both themes at 320–1440px. Generated
local Caddy routing was tested with an auth stub: incoming identity/admin markers
are stripped, verified identity is copied, members are denied admin APIs, and
approved admins succeed. This records the earlier proxy-marker policy; the signed
admin authorization section above supersedes its admin routing.

## Environment limits

The Notes image was rebuilt locally for save-failure diagnostics; no image was
published, GitHub Actions was not run, and no live Swarm or real gateway passkey
flow was exercised. No diagnostic objects were written to the real S3 provider.
CI is configured for PostgreSQL 17, race tests and image building. Verify conditional
PUT/DELETE on the actual provider before relying on edit preconditions. S3 remains
authoritative for content; durable settings and crypt recovery still need backups.
See [architecture](architecture.md) for consistency and recovery boundaries.

## Save-failure diagnostics

The editor previously returned 503 without recording the failed write. Failed
editor saves now include a request ID and structured, allowlisted S3 operation,
HTTP status, API error code and feature category. Raw backend messages, signed URLs,
object paths and note content are discarded. Unit/integration tests assert that a
simulated provider error preserves the draft, returns 503 plus X-Request-ID, logs
safe diagnostics and never logs the injected private values. Build, vet and the
full race suite passed against disposable fixtures. Only the local Notes image
was rebuilt/restarted to make these diagnostics available for the user's retry.

The retry identified a provider-side PutObject `501 NotImplemented`, surfaced by
Notes as 503. Custom endpoints now match rclone's optional AWS checksum settings,
with Content-MD5 integrity and conditional writes retained. TLS fixture tests
reject optional AWS CRC/trailer headers and verify exact bodies, lengths, MD5,
create/update preconditions and successful uploads. Error XML diagnostics capture
at most 8 KiB, classify only known unsupported header names, and discard unknown
or private values. These fixture checks do not establish actual Backblaze write
compatibility; another user save is needed to verify the provider response.
Build, vet, the regular suite and the full race suite pass with disposable test
backends. The local Notes image was rebuilt and its container restarted with this
change; the real provider was not written to by diagnostics.

The next user save confirmed that Backblaze rejects conditional-write headers:
PutObject returned `501 NotImplemented` with `s3_feature=conditional_write`.
Removing optional AWS checksum headers did not resolve the save failure. Notes
continues to refuse automatic fallback. The user then requested the explicit
connection switch and PostgreSQL optimistic-concurrency fallback described below.

## Conditional-write switch and database optimistic concurrency

Migration 00003 adds a conditional-writes setting defaulting to true and an
owner/notebook-scoped write-revision table, separate from the search index.
The connection form uses a Pico switch and explains the remaining external-writer
race. Existing connections retain strict mode until their owner switches it off.
Compatibility mode issues independent DB revision validators, uses transactional
compare-and-swap under the shared object lock, retains deletion tombstones, and
keeps current S3 HEAD checks and encryption.

New fixture tests cover the default UI switch and persisted edits; rejection of
implicit fallback; plain/encrypted compatibility CRUD against a provider rejecting
conditional writes; simultaneous same-content saves from separate handles with
one success and one conflict; stale saves/deletes; failed-upload rollback;
completed external changes; delete/recreate and policy-toggle invalidation;
index-only clearing preserving revisions; editor/API write tokens and preserved
drafts; attachment writes; and queue SQL failures not rolling back saved revisions.
No diagnostic writes were sent to Backblaze; actual provider saves still require
the user's connection switch to be disabled and their draft retried.

Completed on 2026-11-11: gofmt, `go build ./...`, `go vet ./...`,
`go test -timeout 180s ./...`, and `go test -race -timeout 180s ./...` pass with
disposable loopback PostgreSQL and in-memory S3. The local Notes image was rebuilt
and its container restarted successfully; readiness is healthy. Read-only runtime
checks confirmed the connection form exposes the switch checked by default and
the existing connection retained conditional writes enabled after migration.
No existing connection policy was changed and no real provider write was used
for validation. No image was published or Swarm deployment performed.

## Frontend mockup implementation

Completed on 2026-11-11. The embedded UI now uses the reviewed Notes shell,
sidebar, compact library rows, tag collections, reader, split editor and mobile
layouts with automatic light/dark palettes. Storage forms retain user-managed
connections, notebook mapping, encryption and conditional-write controls.

Validation completed:

- `gofmt` on changed Go files, `go build ./...`, `go vet ./...`,
  `go test -timeout 180s ./...`, and `go test -race -timeout 180s ./...`.
  Integration used a new disposable loopback PostgreSQL cluster and in-memory S3;
  tests used random schemas. Parent and Notes `git diff --check` passed.
- New regression tests cover safe Markdown rendering (including unsafe autolinks,
  raw HTML, remote images and escaped code), imported front-matter preservation,
  scoped reader/tags/preview, preview without persistence, title/tag/body retention
  on conflicts, read-only actions, and conditional attachment removal with both
  S3 and database write validators. Just-uploaded attachments appear before their
  asynchronous index job completes.
- Chromium checked eight screens across light/dark and 1440, 768, 390 and 320px:
  64 layouts, one primary heading, loaded branding and no horizontal overflow.
  Desktop/mobile screenshots were compared with the checked-in mockups.
- Browser interactions in both themes checked keyboard skip navigation,
  search/reset, tag navigation, reading, Markdown/attachment downloads, live
  preview, safe rendering, explicit save/create, conflict preservation, attachment
  uploads/removal and the guard against attachment navigation discarding a draft.
  Connection-policy checks covered blank credential fields, database-mode saves
  and attachment removal, and read-only controls. No JavaScript or CSP errors
  remained; Pico search/chevron/check icons use local assets.

The temporary browser harness was removed. No real provider content, existing
connection policy, live auth flow, container, image publication or deployment was
changed. Real provider and gateway acceptance remain outside this local check.
