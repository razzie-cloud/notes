package app

import (
	"bytes"
	"strings"
	"testing"

	"github.com/razzie-cloud/notes/internal/config"
	"github.com/razzie-cloud/notes/internal/store"
	"golang.org/x/net/html"
)

func TestNotebookSidebar(t *testing.T) {
	a, err := New(config.Config{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	books := []store.Notebook{{ID: "personal", Name: "Personal <notes>"}, {ID: "archive", Name: "Archive", ConnectionReadOnly: true}, {ID: "readonly", Name: "Notebook policy", ReadOnly: true}}
	for _, screen := range []string{"library", "tags", "reader", "editor", "notebooks", "connections", "empty"} {
		t.Run(screen, func(t *testing.T) {
			v := View{Notebook: books[0], Notebooks: books, Writable: true, Tags: []TagCount{{Name: "a & b"}, {Name: "<tag>"}}, Tag: "a & b", Total: 4}
			switch screen {
			case "tags":
				v.TagsPage = true
				v.Tag = ""
			case "reader":
				v.Reading = true
			case "editor":
				v.Editing = true
				v.ETag = "*"
			case "notebooks":
				v.NotebooksPage = true
				v.Notebook = store.Notebook{}
				v.EditNotebook = &store.Notebook{}
			case "connections":
				v.StoragePage = true
				v.Notebook = store.Notebook{}
				v.EditConnection = &store.Connection{}
			case "empty":
				v.StorageNeeded = true
				v.Notebook = store.Notebook{}
				v.Notebooks = nil
			}
			var out bytes.Buffer
			if err := a.templates.ExecuteTemplate(&out, "page", v); err != nil {
				t.Fatal(err)
			}
			raw := out.String()
			if strings.Contains(raw, `class="notebook-picker"`) || strings.Contains(raw, "<notes>") || strings.Contains(raw, ">#<tag><") {
				t.Fatal("old picker or unescaped metadata")
			}
			root, err := html.Parse(strings.NewReader(raw))
			if err != nil {
				t.Fatal(err)
			}
			var notebookLinks, locks, hashtags, selected int
			attr := func(n *html.Node, key string) string {
				for _, a := range n.Attr {
					if a.Key == key {
						return a.Val
					}
				}
				return ""
			}
			var visit func(*html.Node, string)
			visit = func(n *html.Node, nav string) {
				if n.Data == "nav" {
					nav = attr(n, "aria-label")
				}
				if nav == "Notebooks" && n.Data == "a" {
					notebookLinks++
					if !strings.HasPrefix(attr(n, "href"), "/?notebook=") || attr(n, "hx-target") != "#app-layout" {
						t.Fatal("notebook lost scoped panel link")
					}
					if attr(n, "aria-current") == "true" {
						selected++
					}
				}
				if attr(n, "class") == "notebook-lock" {
					locks++
				}
				if nav == "Tag collections" {
					if n.Data == "li" || n.Data == "svg" {
						t.Fatal("tags still have sidebar list rows/icons")
					}
					if n.Data == "a" {
						hashtags++
						if !strings.HasPrefix(attr(n, "href"), "/?notebook=personal&tag=") || n.FirstChild == nil || !strings.HasPrefix(n.FirstChild.Data, "#") {
							t.Fatal("hashtag lost notebook scope or label")
						}
					}
				}
				for c := n.FirstChild; c != nil; c = c.NextSibling {
					visit(c, nav)
				}
			}
			visit(root, "")
			if notebookLinks != len(v.Notebooks) {
				t.Fatalf("missing notebooks: %d", notebookLinks)
			}
			if screen != "empty" && locks != 2 {
				t.Fatalf("notebook/connection readonly indicators: %d", locks)
			}
			wantSelected, wantTags := 0, 0
			if v.Notebook.ID != "" {
				wantSelected = 1
				wantTags = 2
			}
			if selected != wantSelected || hashtags != wantTags {
				t.Fatalf("context: %d selections, %d hashtags", selected, hashtags)
			}
		})
	}
}
