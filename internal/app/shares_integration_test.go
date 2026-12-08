package app

import (
	"context"
	"fmt"
	"github.com/razzie-cloud/notes/internal/web"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/razzie-cloud/notes/internal/index"
	"github.com/razzie-cloud/notes/internal/store"
	"github.com/razzie-cloud/notes/internal/testutil"
	"golang.org/x/time/rate"
)

func shareFixture(t *testing.T, encrypted bool) (*App, store.Notebook, store.Notebook) {
	t.Helper()
	ctx := context.Background()
	pool := testutil.Database(t)
	fixture, cfg := testutil.ObjectStore(t)
	registry, book := testutil.Attach(t, pool, fixture, cfg, testutil.Owner, "shared-root", encrypted, "crypt-password")
	diagramBook := book
	diagramBook.ID = ""
	diagramBook.Kind = "diagrams"
	diagramBook.Name = "Diagrams"
	diagramBook.SecretID = ""
	if err := registry.Repo.SaveNotebook(ctx, &diagramBook, store.Secrets{Password: "crypt-password"}); err != nil {
		t.Fatal(err)
	}
	cfg.ShareOrigin = "https://shared.test"
	root, err := index.New(pool, registry, cfg)
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range []store.Notebook{book, diagramBook} {
		e, err := root.Bind(ctx, b.Owner, b.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, key := range []string{"a.md", "b.md"} {
			content := "---\ntitle: Shared " + key + "\ntags: [example]\ncustom: preserved\n---\n# Content " + key + "\n\n[Other](b.md) ![Image](image.png)"
			if b.IsDiagramBook() {
				content, err = composeDiagram("", "flowchart LR\n A[Browser]-->B[Notes]", "Diagram "+key, "example", "flowchart")
				if err != nil {
					t.Fatal(err)
				}
			}
			full := b.Owner + "/" + b.ContentKind() + "/" + key
			if _, err = e.Storage.Put(ctx, full, []byte(content), "*", "text/markdown"); err != nil {
				t.Fatal(err)
			}
			if err = e.Index(ctx, full); err != nil {
				t.Fatal(err)
			}
		}
		if !b.IsDiagramBook() {
			for _, key := range []string{"a.md/image.png", "b.md/private.txt", "orphan.md/file.txt"} {
				body := []byte("attachment contents")
				if strings.HasSuffix(key, "png") {
					body, err = fs.ReadFile(web.Static, "razzie-cloud-logo-favicon.png")
					if err != nil {
						t.Fatal(err)
					}
				}
				full := b.Owner + "/attachments/" + key
				if _, err = e.Storage.Put(ctx, full, body, "*", "application/octet-stream"); err != nil {
					t.Fatal(err)
				}
				if err = e.Index(ctx, full); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	a, err := New(cfg, root)
	if err != nil {
		t.Fatal(err)
	}
	return a, book, diagramBook
}
func shareRequest(handler http.Handler, method, destination, user string, form url.Values, cookie *http.Cookie) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, destination, strings.NewReader(form.Encode()))
	if user != "" {
		r.Header.Set("X-Auth-Request-User", user)
	}
	if method == "POST" {
		u, _ := url.Parse(destination)
		r.Header.Set("Origin", u.Scheme+"://"+u.Host)
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if cookie != nil {
		r.AddCookie(cookie)
	}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	return w
}
func createTestShare(t *testing.T, a *App, book store.Notebook, key, password string) store.Share {
	t.Helper()
	w := shareRequest(a.Handler(), "POST", a.Config.Origin+"/shares", book.Owner, url.Values{"notebook": {book.ID}, "key": {key}, "password": {password}, "minutes": {"60"}}, nil)
	if w.Code != 303 {
		t.Fatal("create", w.Code, w.Body.String())
	}
	shares, err := a.Repo.Shares(context.Background(), book.Owner, book.ID, 100, 0)
	if err != nil || len(shares) == 0 {
		t.Fatal(shares, err)
	}
	return shares[0]
}
func TestSharesIntegration(t *testing.T) {
	for _, encrypted := range []bool{false, true} {
		t.Run(fmt.Sprint("encrypted=", encrypted), func(t *testing.T) {
			a, book, diagrams := shareFixture(t, encrypted)
			ctx := context.Background()
			h := a.Handler()
			for _, b := range []store.Notebook{book, diagrams} {
				for _, key := range []string{"a.md", ""} {
					s := createTestShare(t, a, b, key, "")
					base := shareLink(a.Config.ShareOrigin, s.ID)
					w := shareRequest(h, "GET", base, "", nil, nil)
					if w.Code != 200 {
						t.Fatal(w.Code, w.Body.String())
					}
					for _, bad := range []string{`class="sidebar"`, `class="identity"`, `/storage`, "crypt-password", s.Owner, "custom: preserved", `id="editor"`} {
						if strings.Contains(w.Body.String(), bad) {
							t.Fatalf("public exposure %s: %s", bad, w.Body.String())
						}
					}
					if !strings.Contains(w.Body.String(), `property="og:title"`) {
						t.Fatal("missing link preview")
					}
					if key == "" {
						if !strings.Contains(w.Body.String(), "?key=b.md") {
							t.Fatal("missing public library", w.Body.String())
						}
						w = shareRequest(h, "GET", base+"?key=b.md", "", nil, nil)
						if w.Code != 200 {
							t.Fatal(w.Code, w.Body.String())
						}
						if b.IsDiagramBook() && (!strings.Contains(w.Body.String(), "data-public-diagram") || strings.Contains(w.Body.String(), "Content b.md")) {
							t.Fatal("wrong namespace", w.Body.String())
						}
						w = shareRequest(h, "GET", base+"?q=missingword", "", nil, nil)
						if w.Code != 200 || strings.Contains(w.Body.String(), "?key=a.md") {
							t.Fatal("search", w.Code, w.Body.String())
						}
						w = shareRequest(h, "GET", base+"?limit=1", "", nil, nil)
						if w.Code != 200 || !strings.Contains(w.Body.String(), "offset=1") || strings.Contains(w.Body.String(), "?key=b.md") && strings.Contains(w.Body.String(), "?key=a.md") {
							t.Fatal("pagination", w.Code, w.Body.String())
						}
					} else {
						w = shareRequest(h, "GET", base+"?key=b.md", testutil.Other, nil, nil)
						if w.Code != 404 {
							t.Fatal("single escaped scope", w.Code)
						}
						w = shareRequest(h, "GET", base+"/download?key=b.md", "", nil, nil)
						if w.Code != 404 {
							t.Fatal("single download escaped scope", w.Code)
						}
					}
					w = shareRequest(h, "GET", base+"/download?key=a.md", "", nil, nil)
					if w.Code != 200 || !strings.Contains(w.Header().Get("Content-Disposition"), "attachment") {
						t.Fatal("download", w.Code)
					}
					w = shareRequest(h, "GET", base+"/attachment?key=a.md%2Fimage.png&inline=1", "", nil, nil)
					want := 200
					if b.IsDiagramBook() {
						want = 404
					}
					if w.Code != want {
						t.Fatal("attachment kind", w.Code, w.Body.String())
					}
					w = shareRequest(h, "GET", base+"/attachment?key=b.md%2Fprivate.txt", "", nil, nil)
					want = 200
					if key != "" || b.IsDiagramBook() {
						want = 404
					}
					if w.Code != want {
						t.Fatal("attachment scope", w.Code)
					}
					w = shareRequest(h, "GET", base+"/attachment?key=orphan.md%2Ffile.txt", "", nil, nil)
					if w.Code != 404 {
						t.Fatal("orphan exposed", w.Code)
					}
					for _, escape := range []string{"../b.md", "/b.md", "a.md/../../b.md", "%2e%2e/b.md"} {
						w = shareRequest(h, "GET", base+"?key="+url.QueryEscape(escape), "", nil, nil)
						if w.Code != 404 {
							t.Fatal("path escape", escape, w.Code)
						}
					}
				}
			}
			// Management lists read metadata without contacting S3; read-only policy does not disable sharing.
			if _, err := a.Engine.Pool.Exec(ctx, `UPDATE storage_connections SET read_only=true WHERE id=$1`, book.ConnectionID); err != nil {
				t.Fatal(err)
			}
			readonly := createTestShare(t, a, book, "a.md", "")
			if w := shareRequest(h, "GET", a.Config.Origin+"/shares", book.Owner, nil, nil); w.Code != 200 || !strings.Contains(w.Body.String(), "Copy link") {
				t.Fatal("management", w.Code, w.Body.String())
			}
			if w := shareRequest(h, "POST", a.Config.Origin+"/shares", testutil.Other, url.Values{"notebook": {book.ID}}, nil); w.Code != 404 {
				t.Fatal("foreign creation", w.Code)
			}
			revoke := a.Config.Origin + "/shares/" + readonly.ID + "/revoke"
			if w := shareRequest(h, "POST", revoke, testutil.Other, url.Values{"confirm": {"on"}}, nil); w.Code != 404 {
				t.Fatal("foreign revocation", w.Code)
			}
			if w := shareRequest(h, "POST", revoke, book.Owner, url.Values{"confirm": {"on"}}, nil); w.Code != 303 {
				t.Fatal("revoke", w.Code)
			}
			peer, err := New(a.Config, a.Engine)
			if err != nil {
				t.Fatal(err)
			}
			if w := shareRequest(peer.Handler(), "GET", shareLink(a.Config.ShareOrigin, readonly.ID), "", nil, nil); w.Code != 404 {
				t.Fatal("peer retained access", w.Code)
			}
		})
	}
}
func TestSharePasswordLifecycle(t *testing.T) {
	a, book, _ := shareFixture(t, true)
	h := a.Handler()
	ctx := context.Background()
	s := createTestShare(t, a, book, "a.md", "private password")
	base := shareLink(a.Config.ShareOrigin, s.ID)
	for _, suffix := range []string{"", "/download", "/attachment?key=a.md%2Fimage.png"} {
		w := shareRequest(h, "GET", base+suffix, testutil.Other, nil, nil)
		if w.Code != 200 || !strings.Contains(w.Body.String(), "Password required") || strings.Contains(w.Body.String(), "Shared a.md") || strings.Contains(w.Body.String(), "og:title") {
			t.Fatal("password bypass/leak", w.Code, w.Body.String())
		}
	}
	r := httptest.NewRequest("POST", base+"/unlock", strings.NewReader("password=private+password"))
	r.Header.Set("Origin", "https://evil.test")
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatal("cross-origin unlock", w.Code)
	}
	if w := shareRequest(h, "POST", base+"/unlock", "", url.Values{"password": {"wrong"}}, nil); w.Code != 403 {
		t.Fatal(w.Code)
	}
	w = shareRequest(h, "POST", base+"/unlock", "", url.Values{"password": {"private password"}}, nil)
	if w.Code != 303 || len(w.Result().Cookies()) != 1 {
		t.Fatal("unlock", w.Code, w.Body.String())
	}
	cookie := w.Result().Cookies()[0]
	if !cookie.Secure || !cookie.HttpOnly || cookie.Domain != "" || cookie.Path != "/s/"+s.ID || cookie.SameSite != http.SameSiteLaxMode {
		t.Fatal(cookie)
	}
	peer, err := New(a.Config, a.Engine)
	if err != nil {
		t.Fatal(err)
	}
	w = shareRequest(peer.Handler(), "GET", base, "", nil, cookie)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Content a.md") || strings.Contains(w.Body.String(), "og:title") {
		t.Fatal("replica cookie", w.Code, w.Body.String())
	}
	// Rate and concurrency limits reject work before bcrypt.
	a.passwordRate = rate.NewLimiter(0, 0)
	if w := shareRequest(h, "POST", base+"/unlock", "", url.Values{"password": {"private password"}}, nil); w.Code != 429 {
		t.Fatal("rate limit", w.Code)
	}
	a.passwordRate = rate.NewLimiter(rate.Inf, 5)
	a.passwordSlots <- struct{}{}
	a.passwordSlots <- struct{}{}
	if w := shareRequest(h, "POST", base+"/unlock", "", url.Values{"password": {"private password"}}, nil); w.Code != 429 {
		t.Fatal("concurrency limit", w.Code)
	}
	<-a.passwordSlots
	<-a.passwordSlots
	// Expiry is enforced for every route even with a valid cookie.
	if _, err := a.Engine.Pool.Exec(ctx, `UPDATE shares SET expires_at=$2 WHERE id=$1`, s.ID, time.Now().Add(-time.Second)); err != nil {
		t.Fatal(err)
	}
	for _, suffix := range []string{"", "/download", "/attachment?key=a.md%2Fimage.png", "/unlock"} {
		method := "GET"
		if suffix == "/unlock" {
			method = "POST"
		}
		if w := shareRequest(h, method, base+suffix, "", url.Values{"password": {"private password"}}, cookie); w.Code != 404 {
			t.Fatal("expired", suffix, w.Code)
		}
	}
	w = shareRequest(h, "GET", a.Config.Origin+"/shares", book.Owner, nil, nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Expired") || strings.Contains(w.Body.String(), s.PasswordHash) || strings.Contains(w.Body.String(), "private password") {
		t.Fatal("owner expired listing", w.Code, w.Body.String())
	}
}
func TestSharesSurviveIndexRebuildAndCascade(t *testing.T) {
	a, book, _ := shareFixture(t, false)
	ctx := context.Background()
	s := createTestShare(t, a, book, "a.md", "")
	if _, err := a.Engine.Pool.Exec(ctx, `DELETE FROM objects WHERE scope=$1`, book.ID); err != nil {
		t.Fatal(err)
	}
	base := shareLink(a.Config.ShareOrigin, s.ID)
	if w := shareRequest(a.Handler(), "GET", base, "", nil, nil); w.Code != 200 {
		t.Fatal("index rebuild lost share", w.Code)
	}
	// Note deletion retains the attachment in S3, but denies new public requests.
	e, err := a.Engine.Bind(ctx, book.Owner, book.ID)
	if err != nil {
		t.Fatal(err)
	}
	full := book.Owner + "/notes/a.md"
	m, err := e.Storage.Head(ctx, full)
	if err != nil {
		t.Fatal(err)
	}
	if err = e.Storage.Delete(ctx, full, m.Validator()); err != nil {
		t.Fatal(err)
	}
	if w := shareRequest(a.Handler(), "GET", base+"/attachment?key=a.md%2Fimage.png", "", nil, nil); w.Code != 404 {
		t.Fatal("deleted parent attachment", w.Code)
	}
	// Restoring an object at the same path restores a live path-bound share.
	if _, err = e.Storage.Put(ctx, full, []byte("# Restored"), "*", "text/markdown"); err != nil {
		t.Fatal(err)
	}
	if w := shareRequest(a.Handler(), "GET", base, "", nil, nil); w.Code != 200 || !strings.Contains(w.Body.String(), "Restored") {
		t.Fatal(w.Code, w.Body.String())
	}
	if err = a.Repo.RemoveNotebook(ctx, book.Owner, book.ID, book.Revision); err != nil {
		t.Fatal(err)
	}
	if _, err = a.Repo.PublicShare(ctx, s.ID); err == nil {
		t.Fatal("share survived mapping deletion")
	}
	book.ID = ""
	if err = a.Repo.SaveNotebook(ctx, &book, store.Secrets{}); err != nil {
		t.Fatal(err)
	}
	if w := shareRequest(a.Handler(), "GET", base, "", nil, nil); w.Code != 404 {
		t.Fatal("reattach restored capability", w.Code)
	}
}

func TestShareManagedConnectionAndSignedGateway(t *testing.T) {
	a, base, _ := shareFixture(t, false)
	ctx := context.Background()
	c, err := a.Repo.Credentials(ctx, base.Owner, base.ConnectionID)
	if err != nil {
		t.Fatal(err)
	}
	c.ID = ""
	c.Name = "Managed shared connection"
	c.Shared = true
	c.UserIDPrefix = true
	c.ReadOnly = true
	if err = a.Repo.SaveConnection(store.WithAdmin(ctx, true), &c); err != nil {
		t.Fatal(err)
	}
	book := store.Notebook{Owner: testutil.Other, Name: "Member book", ConnectionID: c.ID, Bucket: "test", Prefix: "member", Encrypted: true, FilenameEncryption: "standard", FilenameEncoding: "base32", DirectoryEncryption: true, Suffix: ".bin"}
	secret := store.Secrets{Password: "member crypt password"}
	if err = a.Repo.SaveNotebook(ctx, &book, secret); err != nil {
		t.Fatal(err)
	}
	mapped, closeStorage, err := a.Engine.Registry.Direct(c, book, secret)
	if err != nil {
		t.Fatal(err)
	}
	defer closeStorage()
	if _, err = mapped.Put(ctx, book.Owner+"/notes/member.md", []byte("# Member's encrypted note"), "*", "text/markdown"); err != nil {
		t.Fatal(err)
	}
	share := createTestShare(t, a, book, "member.md", "")
	gateway, sign := sharedGateway(t, a.Config.Origin)
	cfg := a.Config
	cfg.AccessGatewayURL = gateway
	signed, err := New(cfg, a.Engine)
	if err != nil {
		t.Fatal(err)
	}
	handler := signed.Handler()
	public := shareLink(cfg.ShareOrigin, share.ID)
	w := shareRequest(handler, "GET", public, testutil.Owner, nil, nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Member&#39;s encrypted note") && !strings.Contains(w.Body.String(), "Member’s encrypted note") && !strings.Contains(w.Body.String(), "Member's encrypted note") {
		t.Fatal("public share needs no gateway identity and uses member's crypt", w.Code, w.Body.String())
	}
	if w := shareRequest(handler, "GET", cfg.Origin+"/shares", book.Owner, nil, nil); w.Code != 401 {
		t.Fatal("unsigned management allowed", w.Code)
	}
	r := httptest.NewRequest("GET", cfg.Origin+"/shares", nil)
	sign(r, book.Owner, false)
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	if w.Code != 200 || !strings.Contains(w.Body.String(), share.ID) {
		t.Fatal("signed owner list", w.Code, w.Body.String())
	}
	// Public range requests are bounded and retain content-disposition safeguards.
	r = httptest.NewRequest("GET", public+"/download", nil)
	r.Header.Set("Range", "bytes=0-7")
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	if w.Code != 206 || len(w.Body.Bytes()) != 8 || !strings.HasPrefix(w.Header().Get("Content-Range"), "bytes 0-7/") {
		t.Fatal("public range", w.Code, w.Header(), w.Body.String())
	}
}
