package app

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/razzie-cloud/notes/internal/testutil"
)

func TestPinnedNotes(t *testing.T) {
	a, books := defaultNotebookFixture(t)
	ctx := context.Background()
	book := books[0]
	bound, err := a.Engine.Bind(ctx, testutil.Owner, book.ID)
	if err != nil {
		t.Fatal(err)
	}
	original := "# Newest example\n\n**Formatted** body with [note](example.md).\n\n<script>unsafe()</script>\n\n![blocked](https://tracker.invalid/pixel)"
	key := testutil.Owner + "/notes/new.md"
	if _, err = bound.Storage.Put(ctx, key, []byte(original), "*", "text/markdown"); err != nil {
		t.Fatal(err)
	}
	if err = bound.Index(ctx, key); err != nil {
		t.Fatal(err)
	}
	// Deterministic dates and search ranking: the older pinned note must win both.
	if _, err = a.Engine.Pool.Exec(ctx, `UPDATE objects SET title=title || ' example',modified=CASE WHEN relative_key='new.md' THEN '2026-12-06'::timestamptz ELSE '2026-01-01'::timestamptz END WHERE scope=$1`, book.ID); err != nil {
		t.Fatal(err)
	}
	request := func(method, path, user string, values url.Values, hx bool) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(values.Encode()))
		r.Header.Set("X-Auth-Request-User", user)
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.Header.Set("Origin", a.Config.Origin)
		if hx {
			r.Header.Set("HX-Request", "true")
			r.Header.Set("HX-Target", "app-layout")
		}
		w := httptest.NewRecorder()
		a.Handler().ServeHTTP(w, r)
		return w
	}
	pin := func(id, key, state, user string, hx bool) *httptest.ResponseRecorder {
		return request("POST", "/pins?notebook="+id, user, url.Values{"key": {key}, "pinned": {state}}, hx)
	}
	list := func(extra string) []Note {
		t.Helper()
		w := request("GET", "/v1/notes?notebook="+book.ID+extra, testutil.Owner, nil, false)
		var notes []Note
		if w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
		if err := json.Unmarshal(w.Body.Bytes(), &notes); err != nil {
			t.Fatal(err)
		}
		return notes
	}
	if n := list(""); len(n) != 2 || n[0].Key != "new.md" {
		t.Fatal(n)
	}
	for range 2 {
		if w := pin(book.ID, "example.md", "true", testutil.Owner, false); w.Code != 303 {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	for _, filter := range []string{"", "&q=example", "&limit=1", "&q=example&limit=1"} {
		n := list(filter)
		if len(n) == 0 || n[0].Key != "example.md" || !n[0].Pinned {
			t.Fatal(filter, n)
		}
	}
	if n := list("&limit=1&offset=1"); len(n) != 1 || n[0].Key != "new.md" {
		t.Fatal(n)
	}
	// Search and tag filters still constrain pinned notes.
	if n := list("&q=Formatted"); len(n) != 1 || n[0].Key != "new.md" {
		t.Fatal(n)
	}
	if n := list("&tag=missing"); len(n) != 0 {
		t.Fatal(n)
	}
	w := request("GET", "/?notebook="+book.ID, testutil.Owner, nil, false)
	for _, part := range []string{`class="paper-grid"`, `data-pinned="true"`, `<strong>Formatted</strong>`, `/note?notebook=`, `aria-pressed="true"`} {
		if !strings.Contains(w.Body.String(), part) {
			t.Errorf("missing %s", part)
		}
	}
	for _, part := range []string{"Find a thread", "Make room for an idea", "<script>unsafe()", "tracker.invalid"} {
		if strings.Contains(w.Body.String(), part) {
			t.Errorf("unexpected %s", part)
		}
	}
	// Preferences survive a derived-index rebuild and do not write note content.
	if _, err = a.Engine.Pool.Exec(ctx, `DELETE FROM objects WHERE scope=$1 AND relative_key='example.md'`, book.ID); err != nil {
		t.Fatal(err)
	}
	if err = bound.Index(ctx, testutil.Owner+"/notes/example.md"); err != nil {
		t.Fatal(err)
	}
	if n := list(""); !n[0].Pinned {
		t.Fatal("pin lost on reindex", n)
	}
	stored, _, err := bound.Storage.Get(ctx, key, "", a.Config.MaxNoteBytes)
	if err != nil || string(stored) != original {
		t.Fatal("pin modified storage", err)
	}
	for _, id := range []string{book.ID, books[2].ID} {
		if w := pin(id, "example.md", "true", testutil.Other, false); w.Code != 404 {
			t.Fatal("foreign notebook", w.Code)
		}
	}
	if w := pin(books[2].ID, "example.md", "true", testutil.Owner, true); w.Code != 200 || !strings.Contains(w.Body.String(), `aria-pressed="true"`) {
		t.Fatal("read-only pin", w.Code, w.Body.String())
	}
	if w := pin(books[1].ID, "example.md", "false", testutil.Owner, false); w.Code != 303 {
		t.Fatal(w.Code)
	}
	if n := list(""); !n[0].Pinned {
		t.Fatal("other notebook changed pin", n)
	}
	for _, tc := range []struct {
		key, state string
		code       int
	}{{"../example.md", "true", 400}, {"example.md", "toggle", 400}, {"missing.md", "true", 404}, {"image.png", "true", 400}} {
		w := pin(book.ID, tc.key, tc.state, testutil.Owner, false)
		if w.Code != tc.code {
			t.Fatal(tc, w.Code, w.Body.String())
		}
	}
	r := httptest.NewRequest("POST", "/pins?notebook="+book.ID, strings.NewReader("key=example.md&pinned=false"))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("X-Auth-Request-User", testutil.Owner)
	r.Header.Set("Origin", "https://foreign.invalid")
	out := httptest.NewRecorder()
	a.Handler().ServeHTTP(out, r)
	if out.Code != 403 {
		t.Fatal("cross-origin", out.Code)
	}
	if _, err = a.Engine.Pool.Exec(ctx, `UPDATE objects SET modified='2026-01-01'::timestamptz WHERE scope=$1 AND relative_key='example.md'`, book.ID); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if w := pin(book.ID, "example.md", "false", testutil.Owner, true); w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	if n := list(""); n[0].Pinned || n[0].Key != "new.md" {
		t.Fatal("unpin order", n)
	}
	// Composite FK rejects preferences for another owner's notebook.
	if _, err = a.Engine.Pool.Exec(ctx, `INSERT INTO pinned_notes VALUES($1,$2,'example.md')`, book.ID, testutil.Other); err == nil {
		t.Fatal("foreign owner FK")
	}
	if _, err = a.Engine.Pool.Exec(ctx, `DELETE FROM notebooks WHERE id=$1 AND owner=$2`, books[2].ID, testutil.Owner); err != nil {
		t.Fatal(err)
	}
	var count int
	if err = a.Engine.Pool.QueryRow(ctx, `SELECT count(*) FROM pinned_notes WHERE notebook_id=$1`, books[2].ID).Scan(&count); err != nil || count != 0 {
		t.Fatal("notebook removal", count, err)
	}
	t.Log("pins persist independently of index; scoped, idempotent, paged, filtered and read-only safe")
}
