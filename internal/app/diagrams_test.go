package app

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/razzie-cloud/notes/internal/index"
	"github.com/razzie-cloud/notes/internal/testutil"
)

func TestComposeDiagram(t *testing.T) {
	source := "flowchart LR\n A[~~~] --> B\n"
	body, err := composeDiagram("id: original\ncustom: keep-me\n# Retained comment", source, "My diagram", "systems, auth", "flowchart")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := index.Parse("test.md", []byte(body))
	if err != nil || doc.ID != "original" || doc.Diagram != "flowchart" || doc.Title != "My diagram" || len(doc.Tags) != 2 || index.MermaidSource(doc.Body) != source || !strings.Contains(body, "custom: keep-me") {
		t.Fatal(doc, err, body)
	}
	for _, args := range [][3]string{{"", "flowchart", source}, {"Title", "bad", source}, {"Title", "flowchart", strings.Repeat("a", index.MaxDiagramBytes+1)}} {
		if _, err := composeDiagram("", args[2], args[0], "", args[1]); err == nil {
			t.Fatal("accepted invalid metadata")
		}
	}
	// Syntax validation belongs to the preview; unfinished drafts must still save.
	if _, err := composeDiagram("", "flowchart LR\n A[", "Draft", "", "flowchart"); err != nil {
		t.Fatal(err)
	}
}

func TestDiagramsPersistenceAndScope(t *testing.T) {
	for _, encrypted := range []bool{false, true} {
		t.Run(map[bool]string{false: "plain", true: "encrypted"}[encrypted], func(t *testing.T) {
			ctx := context.Background()
			pool := testutil.Database(t)
			fixture, cfg := testutil.ObjectStore(t)
			registry, book := testutil.AttachBook(t, pool, fixture, cfg, testutil.Owner, "diagrams", encrypted, "diagram-recovery", "diagrams")
			root, err := index.New(pool, registry, cfg)
			if err != nil {
				t.Fatal(err)
			}
			engine, err := root.Bind(ctx, testutil.Owner, book.ID)
			if err != nil {
				t.Fatal(err)
			}
			a, err := New(cfg, root)
			if err != nil {
				t.Fatal(err)
			}
			handler := a.Handler()
			request := func(method, path, user string, form url.Values, jsonSave bool) *httptest.ResponseRecorder {
				t.Helper()
				r := httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
				r.Header.Set("X-Auth-Request-User", user)
				r.Header.Set("Origin", cfg.Origin)
				r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
				if jsonSave {
					r.Header.Set("Accept", "application/json")
				}
				w := httptest.NewRecorder()
				handler.ServeHTTP(w, r)
				return w
			}
			suffix := "?notebook=" + book.ID
			form := url.Values{"key": {"diagram.md"}, "etag": {"*"}, "title": {"Routing <safe>"}, "tags": {"architecture"}, "diagram_type": {"flowchart"}, "content": {"flowchart LR\n A[Browser] --> B[Notes]"}, "front_matter": {"id: original\ncustom: keep-me"}}
			saved := request("POST", "/diagrams/save"+suffix, testutil.Owner, form, true)
			if saved.Code != 200 {
				t.Fatal(saved.Code, saved.Body.String())
			}
			var receipt map[string]string
			if err = json.Unmarshal(saved.Body.Bytes(), &receipt); err != nil {
				t.Fatal(err)
			}
			full := testutil.Owner + "/diagrams/diagram.md"
			raw, _, err := engine.Storage.Get(ctx, full, "", cfg.MaxNoteBytes)
			if err != nil {
				t.Fatal(err)
			}
			doc, err := index.Parse("diagram.md", raw)
			if err != nil || doc.Diagram != "flowchart" || index.MermaidSource(doc.Body) != form.Get("content") || !strings.Contains(string(raw), "custom: keep-me") {
				t.Fatal(doc, err)
			}
			if err = engine.Index(ctx, full); err != nil {
				t.Fatal(err)
			}
			list := request("GET", "/diagrams", testutil.Owner, nil, false)
			if list.Code != 200 || !strings.Contains(list.Body.String(), "Routing &lt;safe&gt;") || !strings.Contains(list.Body.String(), "data-diagram-preview") {
				t.Fatal(list.Code, list.Body.String())
			}
			for _, tc := range []struct {
				tag   string
				count int
			}{{"architecture", 1}, {"architect", 0}, {"missing", 0}} {
				tagged := request("GET", "/diagrams"+suffix+"&tag="+url.QueryEscape(tc.tag), testutil.Owner, nil, false)
				if tagged.Code != 200 || strings.Count(tagged.Body.String(), `class="diagram-card linked-tile"`) != tc.count {
					t.Fatalf("tag %q: status %d, wrong diagram count", tc.tag, tagged.Code)
				}
				if !strings.Contains(tagged.Body.String(), `class="tag-name">architecture</span><span class="nav-count">1</span>`) {
					t.Fatal("diagram tag summary must remain unfiltered")
				}
			}
			filteredPin := request("POST", "/pins"+suffix, testutil.Owner, url.Values{"key": {"diagram.md"}, "pinned": {"true"}, "diagrams": {"true"}, "tag": {"architecture"}}, false)
			if filteredPin.Code != 303 || !strings.Contains(filteredPin.Header().Get("Location"), "tag=architecture") {
				t.Fatal("pin lost tag filter", filteredPin.Code)
			}
			notes := request("GET", "/"+suffix, testutil.Owner, nil, false)
			if notes.Code != 200 || !strings.Contains(notes.Body.String(), "data-diagram-preview") {
				t.Fatal("diagram appeared as a note", notes.Code)
			}
			opened := request("GET", "/diagrams/edit"+suffix+"&key=diagram.md", testutil.Owner, nil, false)
			if opened.Code != 200 || strings.Contains(opened.Body.String(), "editor-attachments") || strings.Contains(opened.Body.String(), "checkpoint") {
				t.Fatal("diagram editor", opened.Code, opened.Body.String())
			}
			foreign := request("GET", "/diagrams/edit"+suffix+"&key=diagram.md", testutil.Other, nil, false)
			if foreign.Code != 404 {
				t.Fatal("foreign notebook", foreign.Code)
			}
			foreignList := request("GET", "/diagrams", testutil.Other, nil, false)
			if foreignList.Code != 200 || strings.Contains(foreignList.Body.String(), "Routing") {
				t.Fatal("foreign list", foreignList.Code)
			}
			conflict := request("POST", "/diagrams/save"+suffix, testutil.Owner, form, false)
			if conflict.Code != 412 || !strings.Contains(conflict.Body.String(), "data-diagram=\"true\"") || !strings.Contains(conflict.Body.String(), "changed elsewhere") {
				t.Fatal("conflict", conflict.Code, conflict.Body.String())
			}
			form.Set("etag", receipt["etag"])
			form.Set("content", "flowchart LR\n A[")
			saved = request("POST", "/diagrams/save"+suffix, testutil.Owner, form, true)
			if saved.Code != 200 {
				t.Fatal("unfinished syntax", saved.Code, saved.Body.String())
			}
			json.Unmarshal(saved.Body.Bytes(), &receipt)
			// Rebuild derived rows from authoritative S3 without losing classification.
			if _, err = pool.Exec(ctx, "DELETE FROM objects WHERE scope=$1", book.ID); err != nil {
				t.Fatal(err)
			}
			if err = engine.Index(ctx, full); err != nil {
				t.Fatal(err)
			}
			var kind string
			if err = pool.QueryRow(ctx, "SELECT diagram_type FROM objects WHERE scope=$1 AND key=$2", book.ID, full).Scan(&kind); err != nil || kind != "flowchart" {
				t.Fatal(kind, err)
			}
			var kindStored string
			for _, kind := range diagramTypes {
				if !strings.HasPrefix(kind.ID, "c4-") {
					continue
				}
				c4 := url.Values{"key": {kind.ID + ".md"}, "etag": {"*"}, "title": {kind.Name}, "diagram_type": {kind.ID}, "content": {kind.Source}}
				response := request("POST", "/diagrams/save"+suffix, testutil.Owner, c4, true)
				if response.Code != 200 {
					t.Fatal(kind.ID, response.Code, response.Body.String())
				}
				key := testutil.Owner + "/diagrams/" + kind.ID + ".md"
				if err = engine.Index(ctx, key); err != nil {
					t.Fatal(err)
				}
				if err = pool.QueryRow(ctx, "SELECT diagram_type FROM objects WHERE scope=$1 AND key=$2", book.ID, key).Scan(&kindStored); err != nil || kindStored != kind.ID {
					t.Fatal(kindStored, err)
				}
				opened := request("GET", "/diagrams/edit"+suffix+"&key="+kind.ID+".md", testutil.Owner, nil, false)
				if opened.Code != 200 || !strings.Contains(opened.Body.String(), `value="`+kind.ID+`" selected`) {
					t.Fatal("C4 editor", kind.ID, opened.Code)
				}
				filtered := request("GET", "/diagrams"+suffix+"&type="+kind.ID, testutil.Owner, nil, false)
				if filtered.Code != 200 || strings.Count(filtered.Body.String(), `class="diagram-card linked-tile"`) != 1 || !strings.Contains(filtered.Body.String(), kind.Name) {
					t.Fatal("C4 filter", kind.ID, filtered.Code)
				}
			}
			if _, err = pool.Exec(ctx, "UPDATE storage_connections SET read_only=true WHERE id=$1", book.ConnectionID); err != nil {
				t.Fatal(err)
			}
			denied := request("POST", "/diagrams/save"+suffix, testutil.Owner, form, true)
			if denied.Code != 403 {
				t.Fatal("read only", denied.Code)
			}
			readonly := request("GET", "/diagrams/edit"+suffix+"&key=diagram.md", testutil.Owner, nil, false)
			if readonly.Code != 200 || strings.Contains(readonly.Body.String(), `id="save-note"`) {
				t.Fatal("readonly UI", readonly.Code)
			}
			pin := request("POST", "/pins"+suffix, testutil.Owner, url.Values{"key": {"diagram.md"}, "pinned": {"true"}, "diagrams": {"true"}}, false)
			if pin.Code != 303 || !strings.HasPrefix(pin.Header().Get("Location"), "/diagrams?") {
				t.Fatal("readonly pin", pin.Code, pin.Body.String())
			}
			if _, err = pool.Exec(ctx, "UPDATE storage_connections SET read_only=false WHERE id=$1", book.ConnectionID); err != nil {
				t.Fatal(err)
			}
			del := request("POST", "/diagrams/delete"+suffix, testutil.Owner, url.Values{"key": {"diagram.md"}, "etag": {receipt["etag"]}}, false)
			if del.Code != 303 || !strings.HasPrefix(del.Header().Get("Location"), "/diagrams?") {
				t.Fatal("delete", del.Code, del.Body.String())
			}
		})
	}
}
