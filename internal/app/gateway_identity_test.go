package app

import (
	"aidanwoods.dev/go-paseto"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"github.com/razzie-cloud/notes/internal/config"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestSignedIdentityRequired(t *testing.T) {
	const origin = "https://notes.example"
	const ownerID = "aaaaaaaa-aaaa-4aaa-aaaa-aaaaaaaaaaaa"
	key := paseto.NewV4AsymmetricSecretKey()
	sum := sha256.Sum256(key.Public().ExportBytes())
	kid := hex.EncodeToString(sum[:16])
	now := time.Now().UTC().Truncate(time.Second)
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"issuer": "https://auth.example", "expires_at": now.Add(5 * time.Minute), "keys": []any{map[string]any{"kid": kid, "public_key": key.Public().ExportHex(), "not_before": now.Add(-time.Hour), "expires_at": now.Add(time.Hour)}}})
	}))
	defer gateway.Close()
	server, err := New(config.Config{Origin: origin, AccessGatewayURL: gateway.URL}, nil)
	if err != nil {
		t.Fatal(err)
	}
	handler := server.Handler()
	request := func(method, path string, signed, admin bool) *http.Request {
		r := httptest.NewRequest(method, origin+path, nil)
		r.Header.Set("X-Auth-Request-User", ownerID)
		r.Header.Set("X-Auth-Request-Name", "alice")
		if signed {
			token := paseto.NewToken()
			token.SetIssuer("https://auth.example")
			token.SetAudience(origin)
			token.SetSubject(ownerID)
			token.SetIssuedAt(now)
			token.SetNotBefore(now)
			token.SetExpiration(now.Add(time.Minute))
			token.SetString("name", "alice")
			token.SetString("method", method)
			token.SetString("uri", path)
			_ = token.Set("admin", admin)
			token.SetFooter([]byte(kid))
			r.Header.Set("X-Auth-Request-Token", token.V4Sign(key, nil))
		}
		return r
	}
	asset := httptest.NewRecorder()
	handler.ServeHTTP(asset, request(http.MethodGet, "/static/app.css", false, false))
	if asset.Code != 200 || asset.Header().Get("Cache-Control") != "public, max-age=60, s-maxage=300" || asset.Header().Get("Set-Cookie") != "" {
		t.Fatalf("public asset: %d %v", asset.Code, asset.Header())
	}
	r := request(http.MethodGet, "/connections", true, false)
	r.Header.Set("X-Auth-Request-Name", "mallory")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	if w.Code != 401 {
		t.Fatal("tampered name accepted")
	}
	r = httptest.NewRequest("GET", origin+"/healthz", nil)
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatal("health probe requires signature")
	}
	for _, endpoint := range []struct{ method, path string }{
		{http.MethodGet, "/v1/admin/index"},
		{http.MethodPost, "/v1/admin/rebuild"},
	} {
		for _, signed := range []bool{false, true} {
			r = request(endpoint.method, endpoint.path, signed, false)
			r.Header.Set("X-Notes-Admin", "true")
			r.Header.Set("X-Auth-Request-Admin", "true")
			w = httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			want := http.StatusUnauthorized
			if signed {
				want = http.StatusForbidden
			}
			if w.Code != want {
				t.Fatalf("path=%s signed=%v: got %d want %d: %s", endpoint.path, signed, w.Code, want, w.Body.String())
			}
		}
	}
	// An unknown admin route reaches the router only for a signed administrator,
	// without needing a database fixture or any proxy role marker.
	r = request(http.MethodGet, "/v1/admin/unknown", true, true)
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	if w.Code != http.StatusNotFound {
		t.Fatalf("signed admin without marker: got %d: %s", w.Code, w.Body.String())
	}
}
