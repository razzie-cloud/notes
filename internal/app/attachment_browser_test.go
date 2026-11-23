package app

import (
	"context"
	"errors"
	"fmt"
	"html"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/razzie-cloud/notes/internal/index"
	"github.com/razzie-cloud/notes/internal/storage"
	"github.com/razzie-cloud/notes/internal/testutil"
)

func TestAttachmentBrowseInput(t *testing.T) {
	for _, raw := range []string{"category=unknown", "offset=-1", "offset=no", "offset=1000001", "q=" + strings.Repeat("x", 1025)} {
		values, _ := url.ParseQuery(raw)
		if _, err := attachmentBrowseView(values, "book"); err == nil {
			t.Fatal("accepted invalid filters", raw)
		}
	}
	v, err := attachmentBrowseView(url.Values{"q": {"a & b%_"}, "category": {"orphaned"}, "offset": {"50"}, "return_to": {"https://foreign.invalid"}}, "book")
	if err != nil || v.Previous != 0 || v.Next != 100 || !strings.HasPrefix(v.BrowserURL, "/attachments?") || strings.Contains(v.BrowserURL, "foreign") {
		t.Fatal(v, err)
	}
}

func TestAttachmentBrowserStorage(t *testing.T) {
	for _, strict := range []bool{true, false} {
		for _, encrypted := range []bool{false, true} {
			name := "s3"
			if !strict {
				name = "database"
			}
			if encrypted {
				name += "-crypt"
			}
			t.Run(name, func(t *testing.T) {
				ctx := context.Background()
				pool := testutil.Database(t)
				fixture, cfg := testutil.ObjectStore(t)
				registry, book := testutil.Attach(t, pool, fixture, cfg, testutil.Owner, "attachment-browser", encrypted, "test-password")
				if _, err := pool.Exec(ctx, `UPDATE storage_connections SET conditional_writes=$1 WHERE id=$2`, strict, book.ConnectionID); err != nil {
					t.Fatal(err)
				}
				fixture.RejectConditionalWrites.Store(!strict)
				root, err := index.New(pool, registry, cfg)
				if err != nil {
					t.Fatal(err)
				}
				e, err := root.Bind(ctx, testutil.Owner, book.ID)
				if err != nil {
					t.Fatal(err)
				}
				a, err := New(cfg, root)
				if err != nil {
					t.Fatal(err)
				}
				handler := a.Handler()
				request := func(method, route, owner string, values url.Values, target string) *httptest.ResponseRecorder {
					r := httptest.NewRequest(method, route, strings.NewReader(values.Encode()))
					r.Header.Set("X-Auth-Request-User", owner)
					r.Header.Set("Origin", cfg.Origin)
					r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
					if target != "" {
						r.Header.Set("HX-Request", "true")
						r.Header.Set("HX-Target", target)
					}
					w := httptest.NewRecorder()
					handler.ServeHTTP(w, r)
					return w
				}
				put := func(relative, body string, indexed bool) storage.Meta {
					t.Helper()
					key := testutil.Owner + "/" + relative
					meta, err := e.Storage.Put(ctx, key, []byte(body), "*", "application/octet-stream")
					if err != nil {
						t.Fatal(err)
					}
					if indexed {
						if err := e.Index(ctx, key); err != nil {
							t.Fatal(err)
						}
					}
					return meta
				}
				put("notes/present.md", "# Present note", true)
				put("attachments/present.md/attached.txt", "attached", true)
				put("notes/unindexed.md", "# Not indexed yet", false)
				put("attachments/unindexed.md/kept.txt", "kept", true)
				original := put("attachments/missing.md/receipt %_#.txt", "original", true)
				suffix := "?notebook=" + book.ID
				all := request("GET", "/attachments"+suffix, testutil.Owner, nil, "")
				if all.Code != 200 || strings.Count(all.Body.String(), `class="browser-row"`) != 3 || strings.Count(all.Body.String(), `class="remove-orphan"`) != 1 || !strings.Contains(all.Body.String(), "Present note") {
					t.Fatal(all.Code, all.Body.String())
				}
				if foreign := request("GET", "/attachments"+suffix, testutil.Other, nil, ""); foreign.Code != 404 {
					t.Fatal("foreign notebook", foreign.Code)
				}
				orphans := request("GET", "/attachments"+suffix+"&category=orphaned", testutil.Owner, nil, "")
				if orphans.Code != 200 || strings.Count(orphans.Body.String(), `class="browser-row"`) != 1 || strings.Contains(orphans.Body.String(), ">kept.txt</p>") {
					t.Fatal("unindexed parent became orphan", orphans.Body.String())
				}
				searched := request("GET", "/attachments"+suffix+"&q=%25_", testutil.Owner, nil, "")
				if strings.Count(searched.Body.String(), `class="browser-row"`) != 1 {
					t.Fatal("literal search", searched.Body.String())
				}
				missing := request("GET", "/attachments"+suffix+"&q=absent-name", testutil.Owner, nil, "")
				if missing.Code != 200 || !strings.Contains(missing.Body.String(), "No matching attachments") {
					t.Fatal(missing.Code, missing.Body.String())
				}
				match := regexp.MustCompile(`href="(/attachments/remove\?[^"]+)"`).FindStringSubmatch(orphans.Body.String())
				if len(match) != 2 {
					t.Fatal("missing confirmation link")
				}
				confirmation := html.UnescapeString(match[1])
				u, _ := url.Parse(confirmation)
				form := u.Query()
				form.Set("confirm", "on")
				form.Set("q", "%_")
				confirm := request("GET", confirmation, testutil.Owner, nil, "attachment-dialog-content")
				if confirm.Code != 200 || !strings.Contains(confirm.Body.String(), "data-orphan-delete") || strings.Contains(confirm.Body.String(), "<html") {
					t.Fatal(confirm.Code, confirm.Body.String())
				}
				if native := request("GET", confirmation, testutil.Owner, nil, ""); native.Code != 200 || !strings.Contains(native.Body.String(), "<h1") {
					t.Fatal("native confirmation", native.Code)
				}
				post := "/attachments/orphan/delete" + suffix
				if foreign := request("POST", post, testutil.Other, form, "attachment-delete-feedback"); foreign.Code != 404 {
					t.Fatal("foreign delete", foreign.Code)
				}
				for _, key := range []string{"../missing.md/receipt.txt", "present.md/../file.txt", "not-a-note/file.txt"} {
					invalid := maps.Clone(form)
					invalid.Set("key", key)
					if response := request("POST", post, testutil.Owner, invalid, "attachment-delete-feedback"); response.Code != 400 {
						t.Fatal("invalid attachment path", key, response.Code)
					}
				}
				fixture.FailHead.Store(true)
				unavailable := request("GET", "/attachments"+suffix, testutil.Owner, nil, "")
				if unavailable.Code != 200 || strings.Contains(unavailable.Body.String(), `class="remove-orphan"`) || strings.Contains(unavailable.Body.String(), `data-orphan="true"`) || !strings.Contains(unavailable.Body.String(), "could not be checked") {
					t.Fatal("failure implied absence", unavailable.Body.String())
				}
				failed := request("POST", post, testutil.Owner, form, "attachment-delete-feedback")
				if failed.Code != 503 || failed.Header().Get("HX-Retarget") != "#attachment-delete-feedback" {
					t.Fatal("unavailable delete", failed.Code, failed.Body.String())
				}
				fixture.FailHead.Store(false)
				parent := put("notes/missing.md", "# Restored", false)
				restored := request("POST", post, testutil.Owner, form, "attachment-delete-feedback")
				if restored.Code != 409 || !strings.Contains(restored.Body.String(), "parent note exists again") {
					t.Fatal("restored parent", restored.Code, restored.Body.String())
				}
				if err := e.Storage.Delete(ctx, testutil.Owner+"/notes/missing.md", parent.Validator()); err != nil {
					t.Fatal(err)
				}
				current, err := e.Storage.Put(ctx, testutil.Owner+"/attachments/missing.md/receipt %_#.txt", []byte("changed"), original.Validator(), "text/plain")
				if err != nil {
					t.Fatal(err)
				}
				changed := request("POST", post, testutil.Owner, form, "attachment-delete-feedback")
				if changed.Code != 412 || !strings.Contains(changed.Body.String(), "changed since listing") {
					t.Fatal("stale validator", changed.Code, changed.Body.String())
				}
				form.Set("etag", current.Validator())
				if _, err := pool.Exec(ctx, `UPDATE storage_connections SET read_only=true WHERE id=$1`, book.ConnectionID); err != nil {
					t.Fatal(err)
				}
				readonly := request("GET", "/attachments"+suffix, testutil.Owner, nil, "")
				if readonly.Code != 200 || strings.Contains(readonly.Body.String(), `class="remove-orphan"`) {
					t.Fatal("read-only controls", readonly.Code)
				}
				if response := request("POST", post, testutil.Owner, form, "attachment-delete-feedback"); response.Code != 403 {
					t.Fatal("read-only delete", response.Code)
				}
				if _, err := pool.Exec(ctx, `UPDATE storage_connections SET read_only=false WHERE id=$1`, book.ConnectionID); err != nil {
					t.Fatal(err)
				}
				var deleted *httptest.ResponseRecorder
				if strict && !encrypted {
					started, release := make(chan struct{}), make(chan struct{})
					var once sync.Once
					t.Cleanup(func() { once.Do(func() { close(release) }) })
					fixture.Before = func(r *http.Request) {
						if r.Method == "HEAD" && strings.HasSuffix(r.URL.Path, "/notes/missing.md") {
							close(started)
							<-release
						}
					}
					result := make(chan *httptest.ResponseRecorder, 1)
					go func() { result <- request("POST", post, testutil.Owner, form, "") }()
					select {
					case <-started:
					case <-time.After(5 * time.Second):
						t.Fatal("deletion did not reach parent check")
					}
					probe, err := pool.Begin(ctx)
					if err != nil {
						t.Fatal(err)
					}
					var unlocked bool
					err = probe.QueryRow(ctx, `SELECT pg_try_advisory_xact_lock(hashtextextended($1,0))`, book.ID+":"+testutil.Owner+"/notes/missing.md").Scan(&unlocked)
					probe.Rollback(ctx)
					once.Do(func() { close(release) })
					deleted = <-result
					fixture.Before = nil
					if err != nil || unlocked {
						t.Fatal("parent creation was not locked during deletion", unlocked, err)
					}
				} else {
					deleted = request("POST", post, testutil.Owner, form, "")
				}
				if deleted.Code != 303 || !strings.Contains(deleted.Header().Get("Location"), "category=orphaned") || !strings.Contains(deleted.Header().Get("Location"), "q=%25_") {
					t.Fatal("delete navigation", deleted.Code, deleted.Header())
				}
				if _, err := e.Storage.Head(ctx, testutil.Owner+"/attachments/missing.md/receipt %_#.txt"); !errors.Is(err, storage.ErrNotFound) {
					t.Fatal("file survived", err)
				}
				var count int
				if err := pool.QueryRow(ctx, `SELECT count(*) FROM objects WHERE scope=$1 AND kind='attachments'`, book.ID).Scan(&count); err != nil || count != 2 {
					t.Fatal("listing not refreshed", count, err)
				}
				// A parent awaiting indexing never makes its attachment disposable.
				if _, err := e.Storage.Head(ctx, testutil.Owner+"/attachments/unindexed.md/kept.txt"); err != nil {
					t.Fatal("unindexed-parent file lost", err)
				}
				if strict && !encrypted {
					for i := 0; i < 51; i++ {
						put(fmt.Sprintf("attachments/pages.md/file-%02d.txt", i), "page", true)
					}
					first := request("GET", "/attachments"+suffix+"&category=orphaned&q=pages.md", testutil.Owner, nil, "")
					last := request("GET", "/attachments"+suffix+"&category=orphaned&q=pages.md&offset=50", testutil.Owner, nil, "")
					if first.Code != 200 || strings.Count(first.Body.String(), `class="browser-row"`) != 50 || !strings.Contains(first.Body.String(), "Next →") {
						t.Fatal("bounded first page", first.Code)
					}
					if last.Code != 200 || strings.Count(last.Body.String(), `class="browser-row"`) != 1 || strings.Contains(last.Body.String(), "Next →") {
						t.Fatal("last attachment page", last.Code)
					}
				}
			})
		}
	}
}
