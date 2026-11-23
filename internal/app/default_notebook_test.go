package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/razzie-cloud/notes/internal/index"
	"github.com/razzie-cloud/notes/internal/store"
	"github.com/razzie-cloud/notes/internal/testutil"
)

func defaultNotebookFixture(t *testing.T) (*App, []store.Notebook) {
	t.Helper()
	ctx := context.Background()
	pool := testutil.Database(t)
	fixture, cfg := testutil.ObjectStore(t)
	var books []store.Notebook
	var a *App
	for i, name := range []string{"Personal", "Projects", "Team archive", "Weekend ideas"} {
		registry, book := testutil.Attach(t, pool, fixture, cfg, testutil.Owner, fmt.Sprintf("default-%d", i), false, "")
		root, err := index.New(pool, registry, cfg)
		if err != nil {
			t.Fatal(err)
		}
		if a == nil {
			a, err = New(cfg, root)
			if err != nil {
				t.Fatal(err)
			}
		}
		book.Name = name
		if err = a.Repo.SaveNotebook(ctx, &book, store.Secrets{}); err != nil {
			t.Fatal(err)
		}
		if i != 3 {
			bound, err := root.Bind(ctx, testutil.Owner, book.ID)
			if err != nil {
				t.Fatal(err)
			}
			key := testutil.Owner + "/notes/example.md"
			if _, err = bound.Storage.Put(ctx, key, []byte("# "+name+" field notes"), "*", "text/markdown"); err != nil {
				t.Fatal(err)
			}
			if err = bound.Index(ctx, key); err != nil {
				t.Fatal(err)
			}
		}
		if i == 2 {
			if _, err = pool.Exec(ctx, `UPDATE storage_connections SET read_only=true WHERE id=$1`, book.ConnectionID); err != nil {
				t.Fatal(err)
			}
		}
		books = append(books, book)
	}
	return a, books
}

func TestDefaultNotebookWorkflow(t *testing.T) {
	a, books := defaultNotebookFixture(t)
	ctx := context.Background()
	handler := a.Handler()
	request := func(method, path, user, target string, values url.Values) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(values.Encode()))
		req.Header.Set("X-Auth-Request-User", user)
		req.Header.Set("Origin", a.Config.Origin)
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if target != "" {
			req.Header.Set("HX-Request", "true")
			req.Header.Set("HX-Target", target)
		}
		out := httptest.NewRecorder()
		handler.ServeHTTP(out, req)
		return out
	}
	assertDefault := func(id string) {
		t.Helper()
		list, err := a.Repo.Notebooks(ctx, testutil.Owner)
		if err != nil {
			t.Fatal(err)
		}
		count := 0
		for _, book := range list {
			if book.Default {
				count++
				if book.ID != id {
					t.Fatalf("default = %s, want %s", book.ID, id)
				}
			}
		}
		if count != 1 {
			t.Fatalf("%d defaults", count)
		}
	}
	assertHome := func(path, id, title string) {
		t.Helper()
		out := request("GET", path, testutil.Owner, "", nil)
		if out.Code != 200 || !strings.Contains(out.Body.String(), `data-notebook="`+id+`"`) || !strings.Contains(out.Body.String(), title) {
			t.Fatalf("home %s: %d %s", path, out.Code, out.Body.String())
		}
	}
	assertDefault(books[0].ID)
	assertHome("/", books[0].ID, "Personal field notes")
	for _, id := range []string{testutil.Other, uuid.NewString(), "invalid"} {
		out := request("POST", "/notebooks/"+id+"/default", testutil.Owner, "default-feedback", nil)
		if out.Code != 404 || out.Header().Get("HX-Retarget") != "#default-feedback" || strings.Contains(out.Body.String(), "<html") {
			t.Fatal("invalid target", out.Code, out.Body.String())
		}
	}
	for _, method := range []string{"GET", "HEAD"} {
		if out := request(method, "/notebooks/"+books[1].ID+"/default", testutil.Owner, "", nil); out.Code != 405 {
			t.Fatal("mutation method", method, out.Code)
		}
	}
	out := request("POST", "/notebooks/"+books[1].ID+"/default", testutil.Other, "default-feedback", nil)
	if out.Code != 404 {
		t.Fatal("foreign default", out.Code)
	}
	assertDefault(books[0].ID)
	out = request("POST", "/notebooks/"+books[1].ID+"/default", testutil.Owner, "", url.Values{"return_to": {"https://example.invalid/"}})
	if out.Code != 303 || out.Header().Get("Location") != "/notebooks" {
		t.Fatal("native redirect", out.Code, out.Header())
	}
	assertDefault(books[1].ID)
	assertHome("/", books[1].ID, "Projects field notes")
	assertHome("/?notebook="+books[0].ID, books[0].ID, "Personal field notes")
	if out = request("GET", "/v1/notes", testutil.Owner, "", nil); out.Code != 400 {
		t.Fatal("API ambiguity changed", out.Code)
	}
	// A fresh app instance must load the same durable preference.
	restarted, err := New(a.Config, a.Engine)
	if err != nil {
		t.Fatal(err)
	}
	handler = restarted.Handler()
	assertHome("/", books[1].ID, "Projects field notes")
	out = request("POST", "/notebooks/"+books[2].ID+"/default", testutil.Owner, "default-feedback", url.Values{"return_to": {"library"}, "q": {"archive"}, "tag": {"operations"}, "offset": {"0"}})
	for _, want := range []string{`data-notebook="` + books[2].ID + `"`, `id="default-confirmation"`, `value="archive"`, `value="operations"`, `Default notebook`} {
		if out.Code != 200 || !strings.Contains(out.Body.String(), want) {
			t.Fatal("readonly/filters", want, out.Code, out.Body.String())
		}
	}
	if out.Header().Get("HX-Retarget") != "#app-layout" || out.Header().Get("HX-Reselect") != "#app-layout" || out.Header().Get("HX-Push-Url") != "" {
		t.Fatal("fragment contract", out.Header())
	}
	assertDefault(books[2].ID)
	current, err := a.Repo.Notebook(ctx, testutil.Owner, books[2].ID)
	if err != nil || current.Revision != books[2].Revision {
		t.Fatal("preference changed notebook revision", current, err)
	}
	// The database also rejects references to another owner's mapping.
	if _, err = a.Repo.Pool.Exec(ctx, `INSERT INTO notebook_preferences(owner,notebook_id) VALUES($1,$2)`, testutil.Other, books[0].ID); err == nil {
		t.Fatal("foreign preference accepted by SQL")
	}
	// A canceled dependency call must retain the old default and return safe feedback.
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	req := httptest.NewRequest("POST", "/notebooks/"+books[0].ID+"/default", nil).WithContext(canceled)
	req.Header.Set("X-Auth-Request-User", testutil.Owner)
	req.Header.Set("HX-Request", "true")
	req.Header.Set("HX-Target", "default-feedback")
	failed := httptest.NewRecorder()
	handler.ServeHTTP(failed, req)
	if failed.Code != 503 || failed.Header().Get("HX-Retarget") != "#default-feedback" {
		t.Fatal("dependency feedback", failed.Code, failed.Body.String())
	}
	assertDefault(books[2].ID)
	if err = a.Repo.RemoveNotebook(ctx, testutil.Owner, books[2].ID, books[2].Revision); err != nil {
		t.Fatal(err)
	}
	assertDefault(books[0].ID)
	assertHome("/", books[0].ID, "Personal field notes")
	out = request("POST", "/notebooks/"+books[3].ID+"/default", testutil.Owner, "default-feedback", nil)
	if out.Code != 200 || !strings.Contains(out.Body.String(), `data-is-default data-notebook-id="`+books[3].ID+`"`) {
		t.Fatal("card action", out.Code, out.Body.String())
	}
	assertHome("/", books[3].ID, "A little space for your first idea.")
	// Concurrent writes replace one preference; neither can clear another owner.
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if err := a.Repo.SetDefaultNotebook(ctx, testutil.Owner, books[i%2].ID); err != nil {
				t.Error(err)
			}
		}(i)
	}
	wg.Wait()
	var count int
	if err = a.Repo.Pool.QueryRow(ctx, `SELECT count(*) FROM notebook_preferences WHERE owner=$1`, testutil.Owner).Scan(&count); err != nil || count != 1 {
		t.Fatal("concurrent preferences", count, err)
	}
	if err = a.Repo.SetDefaultNotebook(ctx, testutil.Other, books[0].ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatal("repository owner check", err)
	}
	// Removing every notebook retains the original first-use page.
	for _, i := range []int{0, 1, 3} {
		if err = a.Repo.RemoveNotebook(ctx, testutil.Owner, books[i].ID, books[i].Revision); err != nil {
			t.Fatal(err)
		}
	}
	out = request("GET", "/", testutil.Owner, "", nil)
	if out.Code != http.StatusOK || !strings.Contains(out.Body.String(), "Add your first notebook") {
		t.Fatal("empty fallback", out.Code, out.Body.String())
	}
}
