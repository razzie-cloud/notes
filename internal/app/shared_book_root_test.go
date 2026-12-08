package app

import (
	"context"
	"errors"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/razzie-cloud/notes/internal/index"
	"github.com/razzie-cloud/notes/internal/store"
	"github.com/razzie-cloud/notes/internal/testutil"
)

func TestNotebookAndDiagramBookSharedRoot(t *testing.T) {
	for _, encrypted := range []bool{false, true} {
		for _, strict := range []bool{false, true} {
			name := "plain"
			if encrypted {
				name = "encrypted"
			}
			if !strict {
				name += "-compatibility"
			}
			t.Run(name, func(t *testing.T) {
				ctx := context.Background()
				pool := testutil.Database(t)
				fixture, cfg := testutil.ObjectStore(t)
				registry, note := testutil.Attach(t, pool, fixture, cfg, testutil.Owner, "", encrypted, "same-password")
				note.Name = "demo"
				if err := registry.Repo.SaveNotebook(ctx, &note, store.Secrets{}); err != nil {
					t.Fatal(err)
				}
				if _, err := pool.Exec(ctx, "UPDATE storage_connections SET conditional_writes=$1 WHERE id=$2", strict, note.ConnectionID); err != nil {
					t.Fatal(err)
				}
				fixture.RejectConditionalWrites.Store(!strict)
				root, err := index.New(pool, registry, cfg)
				if err != nil {
					t.Fatal(err)
				}
				notes, err := root.Bind(ctx, note.Owner, note.ID)
				if err != nil {
					t.Fatal(err)
				}
				noteKey := note.Owner + "/notes/same.md"
				if _, err = notes.Storage.Put(ctx, noteKey, []byte("# Keep this note"), "*", "text/markdown"); err != nil {
					t.Fatal(err)
				}
				a, err := New(cfg, root)
				if err != nil {
					t.Fatal(err)
				}
				handler := a.Handler()
				request := func(path string, data url.Values) *httptest.ResponseRecorder {
					t.Helper()
					r := httptest.NewRequest("POST", path, strings.NewReader(data.Encode()))
					r.Header.Set("Origin", cfg.Origin)
					r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
					r.Header.Set("X-Auth-Request-User", note.Owner)
					w := httptest.NewRecorder()
					handler.ServeHTTP(w, r)
					return w
				}
				form := url.Values{"kind": {"diagrams"}, "name": {"demo"}, "connection_id": {note.ConnectionID}, "bucket": {note.Bucket}, "prefix": {""}}
				if encrypted {
					form.Set("encrypted", "on")
					form.Set("crypt_password", "same-password")
					form.Set("filename_encryption", note.FilenameEncryption)
					form.Set("filename_encoding", note.FilenameEncoding)
					form.Set("directory_encryption", "on")
					form.Set("suffix", note.Suffix)
					form.Set("verify_path", "notes/same.md")
				}
				w := request("/notebooks", form)
				if w.Code != 303 || w.Header().Get("Location") != "/diagram-books" {
					t.Fatal("same name and root", w.Code, w.Body.String())
				}
				books, err := registry.Repo.Notebooks(ctx, note.Owner)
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
					t.Fatal("missing diagram book")
				}
				diagrams, err := root.Bind(ctx, note.Owner, diagram.ID)
				if err != nil {
					t.Fatal(err)
				}
				diagramKey := note.Owner + "/diagrams/same.md"
				saved := request("/diagrams/save?notebook="+diagram.ID, url.Values{"key": {"same.md"}, "etag": {"*"}, "title": {"Saved diagram"}, "diagram_type": {"flowchart"}, "content": {"flowchart LR\n A --> B"}})
				if saved.Code != 200 {
					t.Fatal(saved.Code, saved.Body.String())
				}
				raw, _, err := notes.Storage.Get(ctx, noteKey, "", cfg.MaxNoteBytes)
				if err != nil || string(raw) != "# Keep this note" {
					t.Fatal("note overwritten", err)
				}
				raw, _, err = diagrams.Storage.Get(ctx, diagramKey, "", cfg.MaxNoteBytes)
				if err != nil || !strings.Contains(string(raw), "A --> B") {
					t.Fatal("diagram missing", err)
				}
				for _, engine := range []*index.Engine{notes, diagrams} {
					// Listing the shared encrypted root must decrypt both namespaces safely.
					objects, err := engine.Storage.List(ctx, "", "")
					if err != nil || len(objects.Objects) != 2 {
						t.Fatal("shared root listing", len(objects.Objects), err)
					}
					for _, object := range objects.Objects {
						if err = engine.Index(ctx, object.Key); err != nil {
							t.Fatal(err)
						}
					}
					var count int
					var kind string
					if err = pool.QueryRow(ctx, "SELECT count(*),min(kind) FROM objects WHERE scope=$1", engine.Scope).Scan(&count, &kind); err != nil || count != 1 || kind != engine.ContentKind {
						t.Fatal("namespace isolation", count, kind, err)
					}
				}
				if !encrypted {
					for _, key := range []string{"notes/same.md", "diagrams/same.md"} {
						if _, err = fixture.Raw.Head(ctx, key); err != nil {
							t.Fatal("physical namespace", key, err)
						}
					}
				}
				// Remove only the new mapping so rejection checks exercise the notes root,
				// rather than being rejected by another diagram book with the same root.
				if err = registry.Repo.RemoveNotebook(ctx, diagram.Owner, diagram.ID, diagram.Revision); err != nil {
					t.Fatal(err)
				}
				base := note
				base.ID = ""
				base.Revision = 0
				base.SecretID = ""
				base.Name = "Other"
				base.Kind = "diagrams"
				secret := store.Secrets{Password: "same-password"}
				for _, tc := range []struct {
					name   string
					change func(*store.Notebook, *store.Secrets)
				}{
					{"same kind", func(n *store.Notebook, s *store.Secrets) { n.Kind = "notes" }},
					{"nested prefix", func(n *store.Notebook, s *store.Secrets) { n.Prefix = "notes" }},
					{"different encryption", func(n *store.Notebook, s *store.Secrets) { n.Encrypted = !encrypted }},
				} {
					candidate, keys := base, secret
					tc.change(&candidate, &keys)
					if err = registry.Repo.SaveNotebook(ctx, &candidate, keys); !errors.Is(err, store.ErrPrefixOverlap) {
						t.Fatal(tc.name, err)
					}
				}
				if encrypted {
					for _, tc := range []struct {
						name   string
						change func(*store.Notebook, *store.Secrets)
					}{
						{"password", func(n *store.Notebook, s *store.Secrets) { s.Password = "wrong-password" }},
						{"salt", func(n *store.Notebook, s *store.Secrets) { s.Password2 = "other-salt" }},
						{"encoding", func(n *store.Notebook, s *store.Secrets) { n.FilenameEncoding = "base64" }},
						{"filename mode", func(n *store.Notebook, s *store.Secrets) { n.FilenameEncryption = "off" }},
						{"directory mode", func(n *store.Notebook, s *store.Secrets) { n.DirectoryEncryption = false }},
						{"suffix", func(n *store.Notebook, s *store.Secrets) { n.Suffix = ".other" }},
					} {
						candidate, keys := base, secret
						tc.change(&candidate, &keys)
						if err = registry.Repo.SaveNotebook(ctx, &candidate, keys); !errors.Is(err, store.ErrPrefixOverlap) {
							t.Fatal(tc.name, err)
						}
					}
				}
			})
		}
	}
}
