package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/razzie-cloud/notes/internal/config"
	"github.com/razzie-cloud/notes/internal/index"
	"github.com/razzie-cloud/notes/internal/store"
	"github.com/razzie-cloud/notes/internal/testutil"
	"github.com/razzie-cloud/notes/tests/browser"
)

func TestNotesLocalizedResponses(t *testing.T) {
	pool := testutil.Database(t)
	fixture, cfg := testutil.ObjectStore(t)
	registry, book := testutil.Attach(t, pool, fixture, cfg, testutil.Owner, "localized", false, "")
	engine, err := index.New(pool, registry, cfg)
	if err != nil {
		t.Fatal(err)
	}
	app, err := New(cfg, engine)
	if err != nil {
		t.Fatal(err)
	}
	handler := app.Handler()
	request := func(method, destination, body string, headers map[string]string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, destination, strings.NewReader(body))
		r.Header.Set("X-Auth-Request-User", testutil.Owner)
		r.Header.Set("X-Auth-Request-Name", "Notes")
		r.Header.Set("Accept-Language", "hu-HU")
		r.Header.Set("Origin", cfg.Origin)
		for name, value := range headers {
			r.Header.Set(name, value)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	assertResponse := func(w *httptest.ResponseRecorder, status int, language string, want ...string) {
		t.Helper()
		if w.Code != status || w.Header().Get("Content-Language") != language {
			t.Fatalf("status %d, language %q, headers %v", w.Code, w.Header().Get("Content-Language"), w.Header())
		}
		for _, part := range want {
			if !strings.Contains(w.Body.String(), part) {
				t.Errorf("missing %q", part)
			}
		}
		if language != "" && !strings.Contains(strings.Join(w.Header().Values("Vary"), ","), "Accept-Language") {
			t.Error("language negotiation missing from Vary")
		}
	}

	path := "/?notebook=" + book.ID
	assertResponse(request("GET", path, "", nil), 200, "hu", `<html lang="hu">`, "Összes jegyzet", "<strong title=\"Notes\">Notes</strong>")
	assertResponse(request("GET", path, "", map[string]string{"Accept-Language": "ja-JP,en;q=0.9"}), 200, "en", `<html lang="en">`, "All notes")
	w := request("GET", "/storage?connection=new", "", map[string]string{"HX-Request": "true", "HX-Target": "connection-dialog-content"})
	assertResponse(w, 200, "hu", "Kapcsolat hozzáadása", `name="access_key"`, `hx-target="#connection-feedback"`)
	if strings.Contains(w.Body.String(), "<html") {
		t.Error("connection dialog returned a full document")
	}

	const draft = "---\ntitle: [broken\n---\n# My draft"
	form := url.Values{"key": {"draft.md"}, "etag": {"*"}, "content": {draft}}
	save := "/save?notebook=" + book.ID
	w = request("POST", save, form.Encode(), map[string]string{"Content-Type": "application/x-www-form-urlencoded", "Accept": "application/json"})
	assertResponse(w, 422, "hu")
	var errorBody map[string]string
	if err := json.Unmarshal(w.Body.Bytes(), &errorBody); err != nil || len(errorBody) != 1 || errorBody["message"] != "Érvénytelen fejléc-metaadatok" {
		t.Fatalf("localized save error %s", w.Body.String())
	}
	assertResponse(request("POST", save, form.Encode(), map[string]string{"Content-Type": "application/x-www-form-urlencoded"}), 422, "hu", "Érvénytelen fejléc-metaadatok", "# My draft", `data-failed="true"`)
	assertResponse(request("PUT", "/v1/notes/draft.md?notebook="+book.ID, draft, map[string]string{"If-None-Match": "*"}), 422, "", "invalid front matter")
}

func TestNotesLanguageBrowser(t *testing.T) {
	if os.Getenv("NOTES_BROWSER_TEST") != "1" {
		t.Skip("set NOTES_BROWSER_TEST=1 and CHROMIUM_EXECUTABLE_PATH for local browser regression")
	}
	app, err := New(config.Config{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	book := store.Notebook{ID: "fixture-book", Name: "My notebook", Default: true}
	b := browser.Start(func(req browser.Request) browser.Response {
		u, err := url.Parse(req.URL)
		if err != nil {
			panic(err)
		}
		if strings.HasPrefix(u.Path, "/static/") {
			return browser.Static(u.Path)
		}
		r := httptest.NewRequest(req.Method, req.URL, nil)
		for name, value := range req.Headers {
			r.Header.Set(name, value)
		}
		w := httptest.NewRecorder()
		app.renderHTML(w, withLanguage(r), "page", View{
			Notebook: book, Notebooks: []store.Notebook{book}, Writable: true,
			Editing: true, Key: "draft.md", ETag: "*", Body: "# Draft", MaxAttachmentBytes: 8 << 20,
		}, http.StatusOK)
		return browser.Response{Status: w.Code, Type: w.Header().Get("Content-Type"), Body: w.Body.Bytes(), Headers: map[string]string{
			"Content-Security-Policy": "default-src 'none'; style-src 'self'; img-src 'self'; script-src 'self'; connect-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'",
		}}
	})
	defer b.Close()
	b.Call("Network.enable", nil)
	b.Call("Network.setExtraHTTPHeaders", map[string]any{"headers": map[string]string{"Accept-Language": "hu-HU"}})
	b.Navigate("https://notes.example.test/edit")
	for _, theme := range []string{"light", "dark"} {
		b.Call("Emulation.setEmulatedMedia", map[string]any{"features": []map[string]string{{"name": "prefers-color-scheme", "value": theme}}})
		for _, width := range []int{390, 1440} {
			b.Viewport(width, 900)
			b.Run(`await frame(); assert(document.documentElement.scrollWidth <= innerWidth, 'localized layout overflow');`)
		}
	}
	b.Run(`
assert(document.documentElement.lang === 'hu' && el('h1').textContent === 'Új jegyzet', 'localized page');
assert(el('#note-breadcrumb-label').textContent === 'Navigációs útvonal', 'localized breadcrumb');
const files = new DataTransfer();
files.items.add(new File([new Uint8Array(1536)], 'Notes.txt'));
el('#attachment-files').files = files.files;
el('#attachment-files').dispatchEvent(new Event('change', {bubbles: true}));
assert(el('#pending-list .file-state').textContent === 'Várakozik', 'localized queue');
assert(el('#pending-size').textContent.includes('1,5 KB'), 'localized size');
assert(el('#pending-list button').getAttribute('aria-label') === 'Notes.txt eltávolítása', 'filename and accessible label');
window.confirm = message => { window.promptText = message; return false; };
el('.page-heading a').click();
assert(window.promptText === 'Elveted a jegyzet mentetlen módosításait?', 'localized draft guard');
assert(location.pathname === '/edit' && el('#note-content').value === '# Draft', 'draft lost');
`)
	b.AssertNoErrors()
}
