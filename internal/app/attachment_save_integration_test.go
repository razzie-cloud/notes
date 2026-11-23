package app_test

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/razzie-cloud/notes/internal/app"
	"github.com/razzie-cloud/notes/internal/index"
	"github.com/razzie-cloud/notes/internal/testutil"
)

func TestQueuedAttachmentSaveContract(t *testing.T) {
	for _, strict := range []bool{true, false} {
		t.Run(map[bool]string{true: "conditional", false: "compatibility"}[strict], func(t *testing.T) {
			ctx := context.Background()
			pool := testutil.Database(t)
			fixture, cfg := testutil.ObjectStore(t)
			registry, book := testutil.Attach(t, pool, fixture, cfg, testutil.Owner, "queued", true, "crypt-test-password")
			if _, err := pool.Exec(ctx, `UPDATE storage_connections SET conditional_writes=$1 WHERE id=$2`, strict, book.ConnectionID); err != nil {
				t.Fatal(err)
			}
			fixture.RejectConditionalWrites.Store(!strict)
			root, err := index.New(pool, registry, cfg)
			if err != nil {
				t.Fatal(err)
			}
			a, err := app.New(cfg, root)
			if err != nil {
				t.Fatal(err)
			}
			handler := a.Handler()
			request := func(method, route, body, owner string, headers map[string]string) *httptest.ResponseRecorder {
				r := httptest.NewRequest(method, route+"?notebook="+book.ID, strings.NewReader(body))
				r.Header.Set("X-Auth-Request-User", owner)
				r.Header.Set("Origin", cfg.Origin)
				r.Header.Set("Accept", "application/json")
				for key, value := range headers {
					r.Header.Set(key, value)
				}
				w := httptest.NewRecorder()
				handler.ServeHTTP(w, r)
				return w
			}
			form := url.Values{"key": {"new.md"}, "etag": {"*"}, "metadata": {"on"}, "front_matter": {"id: portable\ncustom: preserve"}, "title": {"A new note"}, "tags": {"ideas"}, "content": {"## Body"}}
			formHeaders := map[string]string{"Content-Type": "application/x-www-form-urlencoded"}
			saved := request("POST", "/save", form.Encode(), testutil.Owner, formHeaders)
			var result map[string]string
			if saved.Code != 200 || json.Unmarshal(saved.Body.Bytes(), &result) != nil || result["key"] != "new.md" || result["etag"] == "" || !strings.Contains(result["front_matter"], "custom: preserve") || saved.Header().Get("Cache-Control") != "no-store" {
				t.Fatal(saved.Code, saved.Body.String())
			}
			if stale := request("POST", "/save", form.Encode(), testutil.Owner, formHeaders); stale.Code != 412 || !strings.Contains(stale.Body.String(), "changed elsewhere") {
				t.Fatal(stale.Code, stale.Body.String())
			}
			form.Set("etag", result["etag"])
			form.Set("front_matter", result["front_matter"])
			saved = request("POST", "/save", form.Encode(), testutil.Owner, formHeaders)
			if saved.Code != 200 {
				t.Fatal(saved.Code, saved.Body.String())
			}
			if err = json.Unmarshal(saved.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			form.Set("etag", result["etag"])
			fixture.FailPut.Store(true)
			failed := request("POST", "/save", form.Encode(), testutil.Owner, formHeaders)
			fixture.FailPut.Store(false)
			if failed.Code != 503 {
				t.Fatal(failed.Code, failed.Body.String())
			}
			headers := map[string]string{"If-None-Match": "*", "Content-Type": "application/octet-stream"}
			uploaded := request("PUT", "/v1/attachments/new.md/file.txt", "attachment bytes", testutil.Owner, headers)
			var attachment map[string]any
			if uploaded.Code != 201 || json.Unmarshal(uploaded.Body.Bytes(), &attachment) != nil || attachment["etag"] == "" {
				t.Fatal(uploaded.Code, uploaded.Body.String())
			}
			if duplicate := request("PUT", "/v1/attachments/new.md/file.txt", "overwrite", testutil.Owner, headers); duplicate.Code != 412 {
				t.Fatal("overwritten", duplicate.Code)
			}
			remove := url.Values{"note": {"new.md"}, "key": {"new.md/file.txt"}, "etag": {attachment["etag"].(string)}}
			if foreign := request("POST", "/attachments/delete", remove.Encode(), testutil.Other, formHeaders); foreign.Code != 404 {
				t.Fatal("foreign removal", foreign.Code)
			}
			if removed := request("POST", "/attachments/delete", remove.Encode(), testutil.Owner, formHeaders); removed.Code != 204 || removed.Header().Get("Location") != "" {
				t.Fatal(removed.Code, removed.Body.String())
			}
			if _, err = pool.Exec(ctx, `UPDATE storage_connections SET read_only=true WHERE id=$1`, book.ConnectionID); err != nil {
				t.Fatal(err)
			}
			if readonly := request("PUT", "/v1/attachments/new.md/blocked.txt", "bytes", testutil.Owner, headers); readonly.Code != 403 {
				t.Fatal("read-only upload", readonly.Code)
			}
		})
	}
}
