package app

import (
	"context"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/razzie-cloud/notes/internal/index"
	"github.com/razzie-cloud/notes/internal/store"
	"github.com/razzie-cloud/notes/internal/testutil"
)

func TestDiagramBookSetupDefaultsAndNamespaces(t *testing.T) {
	ctx := context.Background()
	pool := testutil.Database(t)
	fixture, cfg := testutil.ObjectStore(t)
	registry, note := testutil.Attach(t, pool, fixture, cfg, testutil.Owner, "notes-book", false, "")
	root, err := index.New(pool, registry, cfg)
	if err != nil {
		t.Fatal(err)
	}
	a, err := New(cfg, root)
	if err != nil {
		t.Fatal(err)
	}
	handler := a.Handler()
	request := func(method, path string, data url.Values) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(data.Encode()))
		r.Header.Set("Origin", cfg.Origin)
		r.Header.Set("X-Auth-Request-User", testutil.Owner)
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	create := url.Values{"kind": {"diagrams"}, "name": {note.Name}, "connection_id": {note.ConnectionID}, "bucket": {"test"}, "prefix": {"diagram-book"}}
	w := request("POST", "/notebooks", create)
	if w.Code != 303 || w.Header().Get("Location") != "/diagram-books" {
		t.Fatal("diagram setup", w.Code, w.Body.String())
	}
	books, err := a.Repo.Notebooks(ctx, testutil.Owner)
	if err != nil {
		t.Fatal(err)
	}
	var diagram store.Notebook
	for _, b := range books {
		if b.IsDiagramBook() {
			diagram = b
		}
	}
	if diagram.ID == "" {
		t.Fatal("diagram book not created")
	}
	setDefault := func(book store.Notebook) {
		t.Helper()
		w := request("POST", "/notebooks/"+book.ID+"/default", url.Values{"return_to": {"diagram-books"}})
		if w.Code != 303 {
			t.Fatal(w.Code)
		}
		books, err := a.Repo.Notebooks(ctx, testutil.Owner)
		if err != nil {
			t.Fatal(err)
		}
		count := 0
		for _, b := range books {
			if b.Default {
				count++
				if b.ID != book.ID {
					t.Fatal("wrong default")
				}
			}
		}
		if count != 1 {
			t.Fatal("multiple defaults", count)
		}
	}

	noteEngine, err := root.Bind(ctx, testutil.Owner, note.ID)
	if err != nil {
		t.Fatal(err)
	}
	noteKey := testutil.Owner + "/notes/normal.md"
	if _, err = noteEngine.Storage.Put(ctx, noteKey, []byte("---\ntitle: Ordinary note\ndiagram: flowchart\n---\n# Keep as a note"), "*", "text/markdown"); err != nil {
		t.Fatal(err)
	}
	if err = noteEngine.Index(ctx, noteKey); err != nil {
		t.Fatal(err)
	}
	if w := request("GET", "/?notebook="+note.ID, nil); w.Code != 200 || !strings.Contains(w.Body.String(), "Ordinary note") {
		t.Fatal("book type owns classification", w.Code)
	}
	for _, path := range []string{"/note?notebook=" + note.ID + "&key=normal.md", "/edit?notebook=" + note.ID + "&key=normal.md"} {
		if w := request("GET", path, nil); w.Code != 200 {
			t.Fatal("note metadata changed routing", path, w.Code)
		}
	}
	setDefault(diagram)
	launched := request("GET", "/", nil)
	if launched.Code != 200 || !strings.Contains(launched.Body.String(), `class="diagram-filters"`) {
		t.Fatal("launch default diagram book", launched.Code, launched.Body.String())
	}
	setDefault(note)
	launched = request("GET", "/", nil)
	if launched.Code != 200 || strings.Contains(launched.Body.String(), `class="diagram-filters"`) {
		t.Fatal("launch default notebook", launched.Code)
	}
	form := url.Values{"title": {"Routing"}, "diagram_type": {"flowchart"}, "key": {"routing.md"}, "etag": {"*"}, "content": {"flowchart LR\n A --> B"}}
	w = request("POST", "/diagrams/save?notebook="+diagram.ID, form)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	bound, err := root.Bind(ctx, testutil.Owner, diagram.ID)
	if err != nil {
		t.Fatal(err)
	}
	key := testutil.Owner + "/diagrams/routing.md"
	_, meta, err := bound.Storage.Get(ctx, key, "", cfg.MaxNoteBytes)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = fixture.Raw.Head(ctx, "diagram-book/diagrams/routing.md"); err != nil {
		t.Fatal("physical diagrams directory", err)
	}
	if _, err = fixture.Raw.Head(ctx, "diagram-book/notes/routing.md"); err == nil {
		t.Fatal("diagram saved in notes directory")
	}
	if err = bound.Index(ctx, key); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/edit?notebook=" + diagram.ID, "/attachments?notebook=" + diagram.ID, "/v1/notes/routing.md?notebook=" + diagram.ID, "/diagrams/edit?notebook=" + note.ID} {
		if got := request("GET", path, nil); got.Code != 404 {
			t.Fatal("wrong-type route accepted", path, got.Code)
		}
	}
	// Scanning a diagram book must not import note/attachment objects from its prefix.
	raw, closeStorage, err := registry.Direct(mustConnection(t, a, note), diagram, store.Secrets{})
	if err != nil {
		t.Fatal(err)
	}
	defer closeStorage()
	if _, err = raw.Put(ctx, testutil.Owner+"/notes/ignore.md", []byte("# Not a diagram"), "*", "text/markdown"); err != nil {
		t.Fatal(err)
	}
	if err = bound.Index(ctx, testutil.Owner+"/notes/ignore.md"); err != nil {
		t.Fatal(err)
	}
	var count int
	if err = pool.QueryRow(ctx, "SELECT count(*) FROM objects WHERE scope=$1", diagram.ID).Scan(&count); err != nil || count != 1 {
		t.Fatal("wrong namespace indexed", count, err)
	}
	// The shared default FK removes only the preference when the default book is removed.
	setDefault(diagram)
	w = request("POST", "/diagrams/delete?notebook="+diagram.ID, url.Values{"key": {"routing.md"}, "etag": {meta.Validator()}})
	if w.Code != 303 {
		t.Fatal(w.Code)
	}
	if _, err = raw.Put(ctx, testutil.Owner+"/diagrams/keep.md", []byte("Keep this object"), "*", "text/markdown"); err != nil {
		t.Fatal(err)
	}
	diagram.Kind = "notes"
	if err = a.Repo.SaveNotebook(ctx, &diagram, store.Secrets{}); err == nil {
		t.Fatal("book kind changed")
	}
	if err = a.Repo.RemoveNotebook(ctx, diagram.Owner, diagram.ID, diagram.Revision); err != nil {
		t.Fatal(err)
	}
	remaining, err := a.Repo.Notebooks(ctx, testutil.Owner)
	if err != nil || len(remaining) != 1 || !remaining[0].Default || remaining[0].ID != note.ID {
		t.Fatal("default fallback after removal", remaining, err)
	}
	if _, err = fixture.Raw.Head(ctx, "diagram-book/diagrams/keep.md"); err != nil {
		t.Fatal("removing book deleted S3", err)
	}
}
func mustConnection(t *testing.T, a *App, n store.Notebook) store.Connection {
	t.Helper()
	c, err := a.Repo.Credentials(context.Background(), n.Owner, n.ConnectionID)
	if err != nil {
		t.Fatal(err)
	}
	return c
}
