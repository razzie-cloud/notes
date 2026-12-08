package app

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/razzie-cloud/notes/internal/config"
	"github.com/razzie-cloud/notes/internal/store"
)

func TestShareScopeAndMarkdown(t *testing.T) {
	single := store.Share{ID: strings.Repeat("a", 64), Owner: "11111111-1111-4111-8111-111111111111", Key: "folder/a.md", Kind: "notes"}
	for _, key := range []string{"b.md", "../a.md", "folder/../a.md", "/folder/a.md", "folder/a.md/secret", "folder/a.md%00"} {
		if _, err := shareObject(single, key); err == nil {
			t.Errorf("accepted object %s", key)
		}
	}
	for _, key := range []string{"folder/b.md/file.png", "folder/a.md/../b.md/file.png", "folder/a.md/sub/file.png", "folder/a.md/file.png/extra", "folder/a.md/../../file.png"} {
		if _, err := shareAttachment(single, key); err == nil {
			t.Errorf("accepted attachment %s", key)
		}
	}
	if note, err := shareAttachment(single, "folder/a.md/map.png"); err != nil || note != single.Key {
		t.Fatal(note, err)
	}
	body := "![Map](map.png) [Other](b.md) [Self](a.md) [File](file.pdf) <script>alert(1)</script> ![Remote](https://tracker.test/a.png)"
	out := string(renderSharedMarkdown(body, single, single.Key))
	if strings.Contains(out, "/v1/") || strings.Contains(out, "/note?") || strings.Contains(out, "<script>") || strings.Contains(out, `src="https://`) || strings.Contains(out, "key=folder%2Fb.md") {
		t.Fatal(out)
	}
	for _, want := range []string{"/s/" + single.ID + "/attachment?inline=1&amp;key=folder%2Fa.md%2Fmap.png", "?key=folder%2Fa.md"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %s: %s", want, out)
		}
	}
	whole := single
	whole.Key = ""
	if out := string(renderSharedMarkdown("[Other](b.md)", whole, single.Key)); !strings.Contains(out, "key=folder%2Fb.md") {
		t.Fatal(out)
	}
	whole.Kind = "diagrams"
	if _, err := shareAttachment(whole, "folder/a.md/map.png"); err == nil {
		t.Fatal("diagram attachments allowed")
	}
}
func TestShareSessionAndExpiration(t *testing.T) {
	now := time.Now()
	s := store.Share{ID: strings.Repeat("a", 64), SessionKey: []byte(strings.Repeat("k", 32))}
	cookie := func(s store.Share, expiry string) *http.Request {
		r := httptest.NewRequest("GET", "https://shared.test/s/"+s.ID, nil)
		r.AddCookie(&http.Cookie{Name: shareCookieName, Value: expiry + "." + shareMAC(s, expiry)})
		return r
	}
	for _, duration := range []time.Duration{-time.Second, time.Hour, 13 * time.Hour} {
		expiry := strconv.FormatInt(now.Add(duration).Unix(), 10)
		r := cookie(s, expiry)
		if got := validShareSession(r, s, now); got != (duration == time.Hour) {
			t.Fatal(duration, got)
		}
		other := s
		other.ID = strings.Repeat("b", 64)
		if validShareSession(r, other, now) {
			t.Fatal("cross-share cookie")
		}
		expired := now.Add(-time.Second)
		s.ExpiresAt = &expired
		if validShareSession(r, s, now) {
			t.Fatal("expired share cookie")
		}
		s.ExpiresAt = nil
	}
	for _, value := range []string{"0", "-1", "0.1", "bad", "999999999999999999999"} {
		if _, err := shareExpiration(value, now); err == nil {
			t.Fatal(value)
		}
	}
	if end, err := shareExpiration("1", now); err != nil || !end.Equal(now.Add(time.Minute)) {
		t.Fatal(end, err)
	}
}
func TestPublicHostNeverRoutesManagement(t *testing.T) {
	a, err := New(config.Config{Origin: "https://notes.test", ShareOrigin: "https://shared.test"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/", "/shares", "/storage", "/notebooks", "/v1/notes/private.md", "/healthz", "/_auth/callback"} {
		r := httptest.NewRequest("GET", "https://shared.test"+path, nil)
		r.Header.Set("X-Auth-Request-User", "11111111-1111-4111-8111-111111111111")
		w := httptest.NewRecorder()
		a.Handler().ServeHTTP(w, r)
		if w.Code != 404 {
			t.Fatal(path, w.Code)
		}
	}
	r := httptest.NewRequest("GET", "https://notes.test/s/"+strings.Repeat("a", 64), nil)
	w := httptest.NewRecorder()
	a.Handler().ServeHTTP(w, r)
	if w.Code != 401 {
		t.Fatal("management-host capability bypass", w.Code)
	}
}
