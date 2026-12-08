# Notes design concept

## Diagrams proposal

Open the library in [light](diagrams.html) or [dark](dark/diagrams.html),
and the editor in [light](diagram-editor.html) or [dark](dark/diagram-editor.html).
Screenshots: [library desktop](diagrams-desktop.png),
[dark library desktop](dark/diagrams-desktop.png),
[editor desktop](diagram-editor-desktop.png),
[dark editor desktop](dark/diagram-editor-desktop.png),
[library mobile](diagrams-mobile.png) and
[editor mobile](diagram-editor-mobile.png).

Diagrams is a separate destination directly below the notebook list, inside Notes.
The library spans notebooks and offers notebook/type filters, title/tag search,
personal pin controls and an empty-result state. Landscape cards occupy two
note-width grid tracks, open across their whole surface, and retain independent
notebook links and pin controls. Desktop shows two cards per row; narrower
layouts show one. Cards have gold hover and keyboard-focus outlines.

Each sample opens its matching source and authored SVG: flowcharts, sequence,
ER, state and class diagrams. The editor offers title/notebook fields,
diagram-specific insertion buttons, Ctrl+Space to focus suggestions, a syntax
reference, preview zoom/Fit and an export dialog. New diagram offers starter
templates. Source editing uses a native textarea as a stand-in for the proposed
assisted editor. The preview is a **fixed local SVG**, not a live Mermaid runtime;
source changes explicitly mark it as unchanged. No external assets are loaded.

Following the reviewed scope, diagrams have **no attachments or checkpoint
history** and use an explicit **Save diagram** action, like Notes. Save success,
connection failure and conflict receipts use local HTMX GET fragments without
submitted source values. Failed/conflicting saves retain the draft. Unsaved
navigation prompts before leaving. Choosing Team archive demonstrates read-only
source and disabled writes. All changes remain in the current tab and reset on
reload. Export downloads current `.mmd` source or the fixed example `.svg`;
the dialog identifies which content is exported.

Serve from the parent with `go run scripts/serve.go`, then open
`http://127.0.0.1:8765/notes/docs/mockups/diagrams.html`.
These mockup pages remain separate from production templates, storage and APIs.

Production now implements the reviewed design with live Mermaid rendering and
conditional notebook saves; see the [reference](../architecture.md#diagrams) and
[verification record](../verification.md#diagrams-2026-12-08). These mockup files
retain their fixed SVG fixtures and simulated saves.

Brave/Chromium passed all four pages at 320/390/768/1440 pixels (16 layouts),
including loaded images, no page overflow, one primary heading and visible mobile
identity/navigation. Interaction checks covered card surfaces/secondary links,
gold keyboard outlines, pins/focus, filters/search/reset/empty state, all six
source/preview fixtures, new starters, source insertion, retained drafts after
failed/conflicting saves, successful save feedback, read-only controls, zoom/Fit,
export dialog and theme links preserving the screen/query. All requests were
local GETs with no submitted values, failed responses or browser/CSP errors.
Eight screenshots were saved; representative light/dark desktop and mobile
screenshots were visually inspected. Export file delivery, native leave-page
dialogs, live Mermaid/CodeMirror, persistence, SSO/S3 and other browser engines
were not acceptance-tested. Temporary browser/server fixtures were stopped.

## Notebook paper cards proposal

Open the notebook redesign in [light](notebook-cards.html) or
[dark](dark/notebook-cards.html). Screenshots: [desktop](notebook-cards-desktop.png),
[dark desktop](dark/notebook-cards-desktop.png), [mobile](notebook-cards-mobile.png)
and [dark mobile](dark/notebook-cards-mobile.png).

The notebook uses the full workspace for portrait paper cards (1:√2), replacing
the list and removing the redundant **Find a thread** and **Make room for an idea**
boxes. Search and New note remain at the top. Each card shows a formatted note
preview, tags and update date. Only overflowing previews fade at the bottom;
short notes remain fully visible. Cards open the existing sample reader across
their whole surface, with independent tag and pin controls and gold hover/focus
outlines. The grid uses three columns on desktop, two at intermediate widths,
and one on narrow phones; very wide layouts use four.

Two notes start pinned. Toggle the pin at the top right of any card to move it
into or out of the leading pinned group. Both groups retain recent-update order,
and focus follows the pin control after reordering. Search filters sample titles,
preview text and tags, including an empty-result state. Pinning does not edit
sample content and resets on reload or theme navigation. Other notebook links
open the existing notebook fixtures; the redesigned library demonstrates Personal.
Production now implements the reviewed cards and durable personal pins. Pins
also work in read-only notebooks without writing Markdown; static fixture pins
still reset on reload. See [production verification](../verification.md#notebook-cards-and-pins-2026-12-06).

From the parent, run `go run scripts/serve.go` and open
`http://127.0.0.1:8765/notes/docs/mockups/notebook-cards.html`.
The focused check runs from Notes:

```sh
CHROMIUM_EXECUTABLE_PATH=/usr/bin/brave go run tests/notebook-cards-mockup.go
```

Brave/Chromium passed both themes at 320/390/768/1440 pixels (eight layouts),
including paper ratios, conditional fades, pin/unpin ordering and retained focus,
search/reset/no results, whole-card links, independent tags, keyboard outlines,
mobile account/navigation, loaded images, no horizontal overflow and theme links.
All requests were local GETs without submitted values. No browser/CSP errors or
failed responses occurred. Four screenshots were saved; light/dark desktop and
light mobile were visually inspected. Static references and whitespace checks
passed. Disposable HTTP/browser fixtures were stopped. Production builds/tests,
live SSO/S3 and other browser engines were not exercised for this static proposal.

## Attachment browser proposal

Open the attachment browser in [light](attachment-browser.html) or
[dark](dark/attachment-browser.html), or go straight to
[orphaned attachments](attachment-browser.html?notebook=personal&category=orphaned).
**Attachments** sits between All notes and Browse tags in the selected notebook's
sidebar. The contextual navigation stays visible on mobile in this proposal.
For interactive previews, run `go run scripts/serve.go` from the parent checkout
and open `http://127.0.0.1:8765/notes/docs/mockups/attachment-browser.html`.

- **All attachments** includes files with an existing parent note and orphans.
  **Orphaned** filters to files whose parent note path is missing. Each row shows
  the filename, type, sample size and parent note/path; existing notes are linked.
- Search filters the fixture filenames, parent titles and paths locally. Counts
  update with the category and search, with separate empty-notebook, no-orphans
  and no-search-results states. Category totals include hidden search results.
- Notebook links open Personal, Projects, read-only Team archive and empty Weekend
  ideas. Theme links preserve the selected notebook and category. Search and
  simulated deletions reset when navigating/reloading; no preference is persisted.
- **Download** retrieves a harmless local sample file. Orphan rows in writable
  notebooks also offer **Delete**, followed by a native confirmation with Keep file
  focused initially. Escape cancels and returns focus. The simulated deletion
  removes only the preview row and refreshes its counts; it never deletes storage.
- **Preview deletion outcomes** demonstrates a changed attachment, a restored
  parent note or unavailable storage. Each keeps the file listed and explains why.
  Actual receipt request failures also retain it and allow retry.

Current Notes behavior: attachments are stored separately from Markdown at
`attachments/<note-path>/<filename>`. Deleting or externally renaming/moving a
note leaves its attachments in S3. There is no automatic orphan cleanup. The
owner can still download/delete them through the API without the parent note.
See [the architecture](../architecture.md#content-layout-and-rebuilding),
`internal/app/app.go`'s single-object delete and
`TestRebuildAndOutOfBandChanges`, which verifies that attachments survive removal
of their parent and an index rebuild. A file omitted from a note's Markdown is
still attached; that is not this proposal's definition of orphaned.

Notes now implements this browser with real owner/notebook-scoped downloads,
storage-checked orphan labels and conditional deletion. It distinguishes an
unindexed/unreadable note from an authoritatively missing one, rechecks the parent
before deleting and retains current validators and read-only policy checks.
Production uses 50-candidate pages, a submitted search form and indexed global
file totals. Its orphan summary counts verified files on the current page,
instead of claiming a global orphan total without checking the entire notebook.
See the [architecture](../architecture.md#content-layout-and-rebuilding) and
[implementation verification](../verification.md#attachment-browser-2026-11-23).
The information card describes retained files; the mockups do not add automatic
cleanup, move/reattach tools, bulk deletion or production routes.

Screenshots: [all attachments](attachment-browser-personal-desktop.png),
[mobile](attachment-browser-personal-mobile.png),
[orphaned](attachment-browser-orphaned-desktop.png),
[dark orphaned](dark/attachment-browser-orphaned-desktop.png),
[dark mobile](dark/attachment-browser-orphaned-mobile.png),
[confirmation](attachment-browser-delete-desktop.png),
[read-only](attachment-browser-archive-desktop.png) and
[empty notebook](attachment-browser-ideas-desktop.png).

Run the focused browser check from `notes/`:

```sh
CHROMIUM_EXECUTABLE_PATH=/usr/bin/brave go run tests/attachment-browser-mockup.go
```

It checks both full pages and all four notebook fixtures at 320/390/768/1440 pixels,
categories, search, theme navigation, keyboard/focus, confirmation cancellation,
simulated failures, failed receipt retry, counts, loaded assets and alignment.
Screenshots live alongside the pages. Requests are local GETs; search values are
not submitted. These are static fixtures, with no production service changes.

Verification passed with headless Brave/Chromium in both themes across 32
notebook layouts. Search, sample download, keyboard categories, theme context,
confirmation/Escape/focus, simulated conflicts/failures, real receipt failure and
retry, counts, assets, overflow and control/icon alignment passed. Twenty
screenshots were saved, with representative desktop/mobile, category, empty and
confirmation screenshots visually reviewed in both themes. Local references,
unique IDs, account-header equality and whitespace checks passed. Preview servers
and browsers were stopped. The loopback/browser check required sandbox escalation;
no production build, vet, service tests, live SSO/S3, publication or deployment ran.

## Save-time attachments proposal

Open the existing-note editor in [light](attachments.html) or
[dark](dark/attachments.html), or start a new note in
[light](attachments-new.html) or [dark](dark/attachments-new.html).

- **Add files** opens the native file chooser with multiple selection. Opening it
  again appends to the pending list. Canceling the chooser retains the list.
- Each pending file shows its name, size and status, with an individual **Remove**
  action. Selecting an already queued or attached filename leaves it unchanged
  and explains the duplicate. Removing a pending file allows selecting it again.
- Already attached files use the same file icon as pending files and also have
  **Remove**, including files just saved in this preview. Removal is a separate action, retaining the current draft and pending
  upload list. A failed removal keeps the attachment and permits retry.
- **Save changes** or **Create note** saves the note, then uploads its attachments.
  One progress bar shows overall upload progress, the current filename and file
  count. Controls pause during save; there is no separate upload action.
- New notes support attachments before their first save. The existing-note preview
  starts with three pending sample files and two already attached sample downloads.
  **Add sample files** in the preview bar adds another batch without a local file.
- **Preview save outcomes** demonstrates an interrupted upload and a note conflict.
  Interrupted uploads keep the draft and list, distinguish uploaded files from
  those needing retry, and let Save retry the remaining files. A conflict uploads
  nothing. Saving a new note may succeed before an attachment fails; this partial
  outcome is explicitly described instead of showing a successful batch.
- Theme switches preserve the current draft and queue in the page. Reloading or
  navigating away resets this simulation. Markdown rendering is a fixed example.

File contents are never read or uploaded. Only filenames and sizes are held in
memory. Authored HTMX receipts use local GETs with `hx-params="none"`; entered
editor values never leave the page. These focused previews remain independent
fixtures. Notes now implements this flow in its production editor, with real
conditional saves/uploads and draft-preserving removal. Attached-file removal in
these static previews is still simulated.

Screenshots: [pending files](attachments-desktop.png),
[mobile](attachments-mobile.png), [dark pending files](dark/attachments-desktop.png),
[dark mobile](dark/attachments-mobile.png),
[new empty note](attachments-new-empty-desktop.png),
[new empty mobile](attachments-new-empty-mobile.png),
[new queued note](attachments-new-desktop.png),
[dark new queued note](dark/attachments-new-mobile.png),
[upload progress](attachments-progress-desktop.png),
[dark progress](dark/attachments-progress-mobile.png),
[interrupted upload](attachments-interrupted-desktop.png) and
[dark interrupted upload](dark/attachments-interrupted-desktop.png).
Full-page views: [existing note](attachments-page-desktop.png),
[dark existing note](dark/attachments-page-desktop.png),
[new note](attachments-new-page-desktop.png) and
[dark new note](dark/attachments-new-page-desktop.png).

Run the maintained mockup browser check from `notes/`:

```sh
CHROMIUM_EXECUTABLE_PATH=/usr/bin/brave go run tests/attachments-mockup-browser.go
```

It serves a temporary loopback preview, captures the screenshots and stops its
server/browser afterward. No production service or storage backend is involved.

Verification passed with headless Brave/Chromium: both full pages in light/dark
at 320, 390, 768 and 1440 pixels (16 layouts), native multiple/repeated selection,
chooser cancellation, duplicate filenames, individual removal/reselection,
keyboard activation and focus, empty/long/untrusted filenames, new notes with
and without attachments, theme switches, upload progress, save locking,
interrupted uploads/retry, conflicts, a deliberately failed receipt/retry, and
removal of existing/newly saved attachments with failure/retry and draft retention,
and matching file icons and filename alignment before/after saving.
Alignment, loaded assets and overflow checks passed. All requests were local
GETs without editor values or file contents; there were no unexpected browser,
CSP, console or HTTP failures. Twenty-two screenshots were refreshed; attached-file
icons and Remove controls were visually reviewed on desktop/mobile in both themes. Local-reference,
account-header equality and Git whitespace checks passed. Loopback sockets and
headless Brave required running outside the sandbox. Temporary servers and
browsers were stopped. Production build/vet/service tests, live SSO/S3,
publication and deployment were not run for these static mockups.

## Default notebook proposal

Open the library in [light](default-notebook.html) or
[dark](dark/default-notebook.html), and the notebook management page in
[light](default-notebooks.html) or [dark](dark/default-notebooks.html).
These focused previews use the current notebook sidebar instead of the former
dropdown. Existing add/edit/remove flows remain in the earlier notebook previews.

- **Make default** sits beside the current notebook title and on each non-default
  notebook card. A filled star and **Default notebook** badge replace the action
  for the chosen notebook; a small sidebar star identifies it while browsing others.
- The default is a personal preference. Selecting another notebook does not change
  it. Read-only and empty notebooks can also be the default.
- Click **Open Notes** in the preview bar, or the **Notes** service link, to open
  the chosen default. Explicit notebook links still open their requested notebook.
- Four authored HTMX receipts simulate preference changes. Only the sample notebook
  identifier is kept in sessionStorage, shared by these previews in the same tab.
  Closing the tab resets the demo; this is not an account setting or a backend write.
- Failed receipt requests preserve the previous default and allow retry. Feedback
  stays near the workspace heading, and focus moves to the replacement badge.

Screenshots of the library action:
[light desktop](default-notebook-action-desktop.png),
[light mobile](default-notebook-action-mobile.png),
[dark desktop](dark/default-notebook-action-desktop.png),
[dark mobile](dark/default-notebook-action-mobile.png).
After choosing a default:
[light desktop](default-notebook-desktop.png),
[light mobile](default-notebook-mobile.png),
[dark desktop](dark/default-notebook-desktop.png),
[dark mobile](dark/default-notebook-mobile.png).
Notebook management:
[light desktop](default-notebooks-desktop.png),
[light mobile](default-notebooks-mobile.png),
[dark desktop](dark/default-notebooks-desktop.png),
[dark mobile](dark/default-notebooks-mobile.png).

Verification: headless Brave/Chromium checked both full pages and all four notebook
states in both themes at 320, 390, 768 and 1440 pixels (40 layouts). Checks covered
one heading, loaded assets, overflow, visible account identity, heading/control
alignment after HTMX swaps, setting defaults from both screens, opening the
default on launch, explicit notebook links, read-only/empty notebooks, theme
navigation, focus, and two deliberately failed receipt requests followed by retry.
A focused follow-up checked Enter activation, the focus outline, library theme
roundtrips and local search/reset without transmitting entered text.
All requests were local GETs without submitted form data. No unexpected runtime,
CSP, console or HTTP failures occurred. Twelve screenshots were saved and visually
reviewed. Relative-reference and Git whitespace checks passed. The temporary
preview server was stopped. No production templates/assets were changed, so Go
build/vet/service tests were not run. Live account persistence and SSO/S3 behavior
are outside this static preview; nothing was published or deployed.

Production now implements the reviewed default controls in its embedded UI,
with account-scoped PostgreSQL persistence. The Notes header link opens the
saved default; explicit notebook links preserve their destination. Native forms
and HTMX retain the existing editing, recovery and storage controls. If there
is no saved default, or it is removed, the first remaining notebook by name is
used. First-notebook creation now saves its default in the same transaction, so
later additions and renames retain it. Migration 00008 also saves existing
accounts' current fallback without replacing explicit preferences. The previews
above remain browser-tab-only fixtures.

Implementation checks passed `go build ./...`, `go vet ./...`, `go test ./...`
and `go test -race ./...` with disposable loopback PostgreSQL and in-memory S3.
The maintained default-notebook browser test exercised real handlers and durable
preferences across 40 library/settings layouts in both themes at
320/390/768/1440 pixels, keyboard activation, unchanged URL/history, explicit
links, read-only/empty defaults, dialogs and eight injected dependency failures
with retry. The existing navigation and sidebar browser regressions also passed.
Twelve production screenshots were captured under `/tmp/`; representative mobile
and desktop screenshots were visually reviewed. Initial concurrent checks hit
one storage timeout and one navigation timing failure; isolated reruns passed.
Whitespace and shared account-header equality checks passed. The temporary
database container was removed. Live SSO/production S3, publication and deployment
were not exercised.

The first-notebook follow-up passed build, vet, full tests and race tests with
disposable PostgreSQL. Migration regression coverage verifies existing fallback
backfill, preserved explicit choices, persistent first-notebook defaults after
later additions/renames, rollback, concurrent first creations and removal/restart
of the notebook collection. UI assets were unchanged in this follow-up; browser
checks were not repeated.

## Notebook sidebar proposal

Notes now implements the notebook sidebar and inline hashtag navigation in its
embedded production templates. These previews remain independent sample fixtures.

Open the [light preview](notebook-sidebar.html) or
[dark preview](dark/notebook-sidebar.html). All four sample notebooks appear as
direct links above the current notebook's library and tags. Gold marks the
selected notebook; a lock marks the read-only archive. **Manage notebooks** and
**Connections** stay separate from notebook selection. On mobile the full list
wraps into two columns, with management links underneath.

Select **Personal**, **Projects**, **Team archive** or **Weekend ideas** to load
authored HTMX fixtures. The heading, notes, tags, counts, connection summary and
write actions update together. The archive has no creation action; Weekend
ideas demonstrates an empty notebook. A failed load retains the current view
and selection and offers retry guidance. Search filters sample titles locally;
entered text is never transmitted. Theme links preserve the selected notebook,
including direct links such as `notebook-sidebar.html#projects`.

This is a standalone proposal. Reader, editor, tag and settings links open the
existing mockups, which retain their fixed sample data and original navigation.
Switching notebooks resets the mockup search. No settings or notes are saved.

Screenshots: [light desktop](notebook-sidebar-desktop.png),
[light mobile](notebook-sidebar-mobile.png),
[dark desktop](dark/notebook-sidebar-desktop.png),
[dark mobile](dark/notebook-sidebar-mobile.png),
[read-only notebook](notebook-sidebar-readonly-desktop.png) and
[dark read-only notebook](dark/notebook-sidebar-readonly-desktop.png).
The preview uses an exact local copy of the production account-header styles.

Brave/Chromium checked both themes at 320, 390, 768 and 1440 pixels, with all four
notebook states at each width. Checks covered headings, assets, overflow,
icon/count alignment, switching and contextual tags, read-only/empty states,
search/reset, direct links, theme round trips, keyboard focus/activation and
management navigation. Two deliberately failed loads retained the current view
and passed retry. All 129 requests were local GETs with no submitted input;
there were no unexpected browser/CSP errors or failed responses. Six screenshots
were visually reviewed; local references, asset equality and Git whitespace
were checked. No production assets changed, so service build/tests and live
SSO/S3 checks were not run. Nothing was published or deployed.

Saved S3 provider settings are called **connections** throughout these previews.
The primary connection list and first-connection desktop screenshots were
refreshed in both themes; other screenshots record earlier design reviews.

## Connection bucket controls

Every connection has **Use connection**, including personal sample cards. New
connection forms include **Fixed bucket (optional)** and default path-style
addressing off. The shared Cloud connection sample fixes `cloud-bucket`; its mapping
preview shows a read-only bucket. Team archive and Personal connection keep the
bucket editable. Existing edit fixtures retain their saved addressing choice.

## Shared S3 connection concept

New standalone previews: [administrator](shared-connections-admin.html),
[regular user](shared-connections-member.html),
[dark administrator](dark/shared-connections-admin.html) and
[dark regular user](dark/shared-connections-member.html).
Production now implements the shared connection controls and path behavior.
These pages remain independent static review fixtures.

- Administrators see **Shared** when adding a connection, off by default.
  Enabling it reveals **Add user ID as a prefix**, also off by default.
  Shared status is disabled on edits and cannot be changed after creation.
- Shared connections are available to everyone and managed only by admins.
  Regular users see **Use connection** without shared edit or credential controls.
  Personal connection management stays available to its owner.
- **Use connection** previews a notebook's effective path. Prefix on produces
  `s3://<bucket>/<gateway-user-uuid>/<notebook-prefix>/`; prefix off lets users
  access the same objects if they map the same bucket and prefix. Notebook
  settings and indexes remain personal. The preview covers the connection step;
  encryption and other notebook options continue in existing setup.
- The shared-only prefix option locks while any user has a notebook attached.
  Unused shared connections can change it. No S3 objects are moved or deleted.
  Existing Notes location
  locks, blank saved credentials and conditional-write controls remain represented.
- Notes and Files keep independent connection records. Sharing applies to all
  users within each service; it does not synchronize service credentials.

Dialogs retain drafts on simulated errors, return focus on Cancel/Close/Escape,
and show fixed sample cards on save. Forms send no entered values and make no
API writes. Role restrictions here are visual fixtures, not live authorization.

Screenshots: [admin list](shared-connections-admin-desktop.png),
[user list](shared-connections-member-desktop.png),
[add dialog](shared-connection-add-desktop.png),
[edit dialog](shared-connection-edit-desktop.png),
[path preview](shared-connection-path-desktop.png) and
[mobile add](shared-connection-add-mobile.png). Matching images live in `dark/`.

Markdown documents, tags, and note-owned attachments, using the existing Razzie
Cloud service style: PicoCSS controls, HTMX fixtures, slate canvas, navy actions,
gold navigation, the unchanged cloud logo, and matching dark palettes.

## Open the preview

From the Notes repository within the parent checkout:

```sh
go run ../scripts/serve.go --addr 127.0.0.1:8767
```

Visit <http://127.0.0.1:8767/docs/mockups/index.html>. Alternatively serve the parent
checkout and visit `/notes/docs/mockups/index.html`. Use HTTP so HTMX can load
fixtures. Every asset is local to this repository; no backend or frontend build is
needed. Stop the server with Ctrl+C.

## Screens

| Screen | Light page | Dark page | Desktop screenshots |
| --- | --- | --- | --- |
| Note library | [index.html](index.html) | [dark/index.html](dark/index.html) | [Light](index-desktop.png) · [Dark](dark/index-desktop.png) |
| Read a note | [note.html](note.html) | [dark/note.html](dark/note.html) | [Light](note-desktop.png) · [Dark](dark/note-desktop.png) |
| Edit Markdown | [edit.html](edit.html) | [dark/edit.html](dark/edit.html) | [Light](edit-desktop.png) · [Dark](dark/edit-desktop.png) |
| Create a note | [new.html](new.html) | [dark/new.html](dark/new.html) | [Light](new-desktop.png) · [Dark](dark/new-desktop.png) |
| Tag collections | [tags.html](tags.html) | [dark/tags.html](dark/tags.html) | [Light](tags-desktop.png) · [Dark](dark/tags-desktop.png) |
| Notes tagged homelab | [tag.html](tag.html) | [dark/tag.html](dark/tag.html) | [Light](tag-desktop.png) · [Dark](dark/tag-desktop.png) |
| Empty notebook | [empty.html](empty.html) | [dark/empty.html](dark/empty.html) | [Light](empty-desktop.png) · [Dark](dark/empty-desktop.png) |
| Connections | [storage.html](storage.html) | [dark/storage.html](dark/storage.html) | [Light](storage-desktop.png) · [Dark](dark/storage-desktop.png) |
| First connection | [storage-empty.html](storage-empty.html) | [dark/storage-empty.html](dark/storage-empty.html) | [Light](storage-empty-desktop.png) · [Dark](dark/storage-empty-desktop.png) |
| Notebooks | [notebooks.html](notebooks.html) | [dark/notebooks.html](dark/notebooks.html) | [Light](notebooks-desktop.png) · [Dark](dark/notebooks-desktop.png) |
| First notebook | [notebooks-empty.html](notebooks-empty.html) | [dark/notebooks-empty.html](dark/notebooks-empty.html) | [Light](notebooks-empty-desktop.png) · [Dark](dark/notebooks-empty-desktop.png) |

Mobile examples: [library](index-mobile.png), [editor](edit-mobile.png),
[dark library](dark/index-mobile.png), [dark editor](dark/edit-mobile.png).

## Try the interactions

- **Try sample search** shows the two example results for “storage”; **Reset**
  restores the library. The search term is fixed for this static concept.
- Note links open the same sample document. Tag links open the sample `homelab`
  collection, including cards for other labels. These are layout/navigation examples.
- **Edit note** pairs editable Markdown with a **fixed** rendered example. The
  preview does not re-render text as you type. Title and comma-separated tags are
  editable; they are not persisted. **New note** starts with blank fields.
- **Save changes** and **Create note** show explicit simulation feedback, keeping
  the form in place. No note is saved or added to the library.
- The attachment chooser keeps file contents on the device. The upload fixture
  shows feedback; **Remove** removes a sample row until reload. Reader downloads
  contain harmless Markdown and CSV samples, not remote storage objects.
- **Review save failure states** demonstrates an unavailable store and a stale
  revision while retaining the draft. Comparing revisions and retry logic belong
  to a future backend; no actual concurrency or storage error is generated.
- Connection settings show connection cards and **Add connection**. Add and Edit
  fetch forms with HTMX into an HTML5 `dialog`, opened with `showModal()`.
  Edit pre-fills the selected connection's settings and leaves credentials blank.
  Location fields are disabled on the sample connection with an attached notebook.
  The first connection form stays inline in the empty state. Cancel, Close and
  Escape discard the draft and return focus. Save closes the dialog and displays
  fixture feedback with fixed sample cards; entered values are not persisted.
- **Preview a save error** keeps the connection draft in place. Never enter real
  credentials. Connection forms use `hx-params="none"` and unnamed fields; no
  credential values are transmitted.
- **Notebooks** has its own sidebar page, separate from **Connections**. Existing
  notebooks show cards with connection, bucket, prefix, effective access and
  encryption. **Add notebook** opens a dialog; with no notebooks, the first form
  stays inline. The empty fixture assumes connections already exist.
- **Edit notebook** opens a prefilled dialog. Name and read-only policy are
  editable; location and encryption remain fixed, matching the live service's
  rules. Connection-level read-only access takes precedence. The add form includes
  optional rclone crypt settings, with advanced options in a disclosure.
- Notebook Cancel, Close and Escape discard the dialog draft and restore focus.
  A simulated error retains the draft, including sample crypt passwords. Save
  returns authored sample cards and feedback; it does not use or persist entered
  values. Forms have unnamed inputs and `hx-params="none"`, including passwords.
  **Preview removal** only displays feedback; all sample cards remain.
- The preview banner switches themes on the same screen and opens the empty state.
  Theme switching or navigation resets unsaved mockup inputs.

## Boundaries and assets

Notes now has an independent Go service. See [its architecture](../architecture.md)
for owner-managed connections, separate notebook mappings, optional rclone crypt,
S3 authority and derived PostgreSQL indexing. These mockups remain static sample
artifacts, separate from live settings and content. Connection settings reflect the
current connection fields, including conditional writes. Notebook forms show the
current crypt controls without performing storage or password verification.
Removal shows feedback without deleting sample cards. Other screens remain
broader design references.

`assets/` contains exact copies of Files' vendored PicoCSS, HTMX, their licenses,
and the brand logo. `mockup.css` and `dark.css` originate from Files' design
mockups; `notes.css` adds Notes layouts. Keep the light and dark HTML in sync.
`storage-connections.js` provides the connection dialog lifecycle; `notebooks.js`
handles notebook dialogs and encryption field visibility. HTMX fetches authored
fixtures. There are no external asset requests or package installations.
CSP disallows inline scripts/styles and HTMX evaluation/history snapshots are off.

Connection dialog screenshots: [desktop](storage-edit-desktop.png),
[mobile](storage-edit-mobile.png), [dark desktop](dark/storage-edit-desktop.png),
[dark mobile](dark/storage-edit-mobile.png). Populated/empty connection screenshots
are linked in the screen table above. The reviewed connection flow is now
implemented in the live templates with real saves, revision checks and error
feedback that retains the browser draft. These fixtures still simulate mutations.

Notebook dialog screenshots: [edit desktop](notebooks-edit-desktop.png),
[edit mobile](notebooks-edit-mobile.png), [dark edit desktop](dark/notebooks-edit-desktop.png),
[dark edit mobile](dark/notebooks-edit-mobile.png),
[add desktop](notebooks-add-desktop.png), [add mobile](notebooks-add-mobile.png),
[dark add desktop](dark/notebooks-add-desktop.png), [dark add mobile](dark/notebooks-add-mobile.png),
[add with encryption](notebooks-add-encrypted-desktop.png), and
[dark add with encryption](dark/notebooks-add-encrypted-desktop.png).

## Verification

The notebook-page revision passed Chromium checks of all 22 full pages in light
and dark at 320, 390, 768 and 1440 pixels: 88 layout cases. Checks covered one h1,
loaded assets, sidebar links, and no page-level horizontal overflow. Sixteen
notebook empty/populated interaction cases exercised native validation, dialog
focus and focus return, Cancel/Close/Escape, fresh forms, immutable edit settings,
connection read-only guidance, crypt visibility/validation, retained error drafts,
and static saves. Edit/removal, connection-dialog regression and theme/navigation
round trips also passed. Across 1,536 requests, all used GET and none contained
entered sentinel settings/passwords; there were no console/page errors or failed
requests. Local links, unique IDs, matching theme fixtures and Git whitespace
checks passed. Updated desktop/mobile screenshots were inspected visually.
Only mockups and documentation changed; Go checks and live backends were not run.

The revised connection concept passed Chromium checks in both themes at 320, 390,
768 and 1440 pixels for existing/empty states (16 layout cases). Checks covered
Add/Edit, native modal focus, Escape/Close/Cancel, prefill, blank credentials,
locked location fields, validation, error draft retention, simulated saves,
removal/notebook feedback and theme round trips. No entered values were
transmitted and no browser errors or failed responses were observed. Local
references, unique IDs, synchronized modal assets and Git whitespace were checked;
storage screenshots were inspected visually. The following records the earlier
full-suite mockup pass.

Headless Chromium through Playwright checked all 16 full pages at 1440×1050,
768×1024, 390×844, and 320×800: 64 layout cases with one primary heading,
loaded brand assets, the expected theme, and no page-level horizontal overflow.
Twenty screenshots cover all desktop pages and the library/editor on mobile.

Both themes exercised search/reset, reading and edit navigation, both attachment
downloads, save/create fixtures, attachment selection/upload/removal, storage setup,
and theme switching. Save failure and stale-revision fixtures retained edited text.
The keyboard skip link was checked. No browser console errors, page errors, or
failed HTTP responses were observed. Local HTML/fixture references were checked,
and the logo was compared with the parent master asset. Git whitespace checks ran.

No Go checks were needed for these static artifacts. Live authentication,
PostgreSQL, S3, encryption, concurrency and deployment were not exercised.
