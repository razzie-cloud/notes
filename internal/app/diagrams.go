package app

import (
	"errors"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/razzie-cloud/notes/internal/index"
	"github.com/razzie-cloud/notes/internal/storage"
	"github.com/razzie-cloud/notes/internal/store"
	"gopkg.in/yaml.v3"
)

type DiagramType struct{ ID, Name, Source string }

var diagramTypes = []DiagramType{
	{"flowchart", "Flowchart", "flowchart LR\n    browser[Browser] -->|Request| gateway[Access gateway]\n    gateway -->|Signed identity| notes[Notes]\n    gateway -->|No session| login[Sign in]\n    login --> browser"},
	{"sequence", "Sequence", "sequenceDiagram\n    participant Browser\n    participant Gateway\n    participant Notes\n    Browser->>Notes: Open notebook\n    Notes->>Gateway: Verify identity\n    Gateway-->>Notes: Valid assertion\n    Notes-->>Browser: Notebook content"},
	{"class", "Class", "classDiagram\n    Document <|-- Diagram\n    Notebook \"1\" --> \"*\" Diagram\n    class Diagram {\n        title\n        source\n    }"},
	{"state", "State", "stateDiagram-v2\n    [*] --> Queued\n    Queued --> Running: Start\n    Running --> Complete: Success\n    Running --> Retry: Failure\n    Retry --> Queued\n    Complete --> [*]"},
	{"er", "ER diagram", "erDiagram\n    notebooks ||--o{ diagrams : contains\n    notebooks {\n        uuid id PK\n        text name\n    }\n    diagrams {\n        uuid id PK\n        text title\n    }"},
	{"c4-context", "C4 context", `C4Context
    Person(user, "User", "Creates and reads notes")
    System(notes, "Notes", "Private notes and diagrams")
    System_Ext(gateway, "Access gateway", "Authenticates users")
    Rel(user, notes, "Uses", "HTTPS")
    Rel(notes, gateway, "Verifies identity")`},
	{"c4-container", "C4 container", `C4Container
    Person(user, "User")
    System_Boundary(cloud, "Razzie Cloud") {
        Container(web, "Web app", "Go / HTMX", "Serves the editor")
        ContainerDb(db, "Database", "PostgreSQL", "Stores settings and index")
    }
    Rel(user, web, "Uses", "HTTPS")
    Rel(web, db, "Reads and writes", "SQL")`},
	{"c4-component", "C4 component", `C4Component
    Container_Boundary(notes, "Notes service") {
        Component(api, "HTTP handlers", "Go", "Handles editor requests")
        Component(storage, "Storage adapter", "Go", "Reads and writes documents")
    }
    ContainerDb(bucket, "Documents", "S3", "Stores Markdown")
    Rel(api, storage, "Uses")
    Rel(storage, bucket, "Reads and writes", "HTTPS")`},
	{"c4-dynamic", "C4 dynamic", `C4Dynamic
    Container(web, "Browser", "HTMX", "Edits notes")
    Container(api, "Notes API", "Go", "Handles requests")
    ContainerDb(db, "Database", "PostgreSQL", "Indexes notes")
    RelIndex(1, web, api, "Saves note")
    RelIndex(2, api, db, "Updates index")
    RelIndex(3, api, web, "Confirms save")`},
	{"c4-deployment", "C4 deployment", `C4Deployment
    Deployment_Node(host, "Cloud host", "Linux") {
        Deployment_Node(app, "Application", "Docker") {
            Container(api, "Notes", "Go", "Serves notes and diagrams")
        }
        Deployment_Node(data, "Data", "Docker") {
            ContainerDb(db, "Database", "PostgreSQL", "Stores settings and index")
        }
    }
    Rel(api, db, "Reads and writes", "SQL")`},
}

type DiagramCard struct {
	Note
	NotebookID, NotebookName, DiagramType, Source string
}

func (d DiagramCard) TypeName() string {
	for _, kind := range diagramTypes {
		if kind.ID == d.DiagramType {
			return kind.Name
		}
	}
	return d.DiagramType
}

func composeDiagram(front, source, title, tags, kind string) (string, error) {
	if !index.DiagramType(kind) || strings.TrimSpace(title) == "" || len(source) > index.MaxDiagramBytes {
		return "", errors.New("invalid diagram")
	}
	content, err := composeMarkdown(front, index.MermaidMarkdown(source), title, tags)
	if err != nil {
		return "", err
	}
	// composeMarkdown validates the YAML mapping and retains imported metadata.
	// Set the marker through YAML rather than concatenating untrusted fields.
	front, body := splitFrontMatter(content)
	return setDiagramMarker(front, body, kind)
}

func (a *App) editDiagram(w http.ResponseWriter, r *http.Request) {
	v := View{Diagrams: true, Editing: true, Metadata: true, Key: r.URL.Query().Get("key"), ETag: "*", DiagramType: "flowchart", Title: "Untitled diagram", Body: diagramTypes[0].Source}
	if v.Key != "" {
		key := a.Engine.Prefix + owner(r) + "/diagrams/" + v.Key
		if _, _, _, _, ok := storage.Split(a.Engine.Prefix, key); !ok {
			a.fail(w, r, storage.ErrPath)
			return
		}
		body, meta, err := a.Engine.Storage.Get(r.Context(), key, "", a.Config.MaxNoteBytes)
		if err != nil {
			a.fail(w, r, err)
			return
		}
		doc, err := index.Parse(v.Key, body)
		if err != nil {
			a.fail(w, r, err)
			return
		}
		if !index.DiagramType(doc.Diagram) {
			doc.Diagram = "flowchart"
		}
		v.Title, v.TagsText, v.DiagramType, v.Body, v.ETag = doc.Title, strings.Join(doc.Tags, ", "), doc.Diagram, index.MermaidSource(doc.Body), meta.Validator()
		v.FrontMatter, _ = splitFrontMatter(string(body))
	} else {
		v.Key = uuid.NewString() + ".md"
	}
	a.render(w, r, v, http.StatusOK)
}

func (a *App) diagramsPage(w http.ResponseWriter, r *http.Request) {
	books, err := a.Repo.Notebooks(r.Context(), owner(r))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	bookID, kind, q, tag := a.Notebook.ID, r.URL.Query().Get("type"), r.URL.Query().Get("q"), r.URL.Query().Get("tag")
	if len(q) > 1024 || len(tag) > 128 || kind != "" && !index.DiagramType(kind) {
		a.fail(w, r, storage.ErrPath)
		return
	}
	if bookID != "" {
		found := false
		for _, book := range books {
			if book.ID == bookID {
				found = true
			}
		}
		if !found {
			a.fail(w, r, store.ErrNotFound)
			return
		}
	}
	limit, offset, err := page(r)
	if err != nil {
		a.fail(w, r, storage.ErrPath)
		return
	}
	rows, err := a.Engine.Pool.Query(r.Context(), `SELECT o.relative_key,o.title,o.tags,o.modified,o.diagram_type,left(o.body,131072),o.scope,n.name,o.index_error,
 EXISTS(SELECT 1 FROM pinned_notes p WHERE p.notebook_id=o.scope AND p.owner=o.owner AND p.key=o.relative_key) AS pinned
 FROM objects o JOIN notebooks n ON n.id=o.scope AND n.owner=o.owner
 WHERE o.owner=$1 AND o.kind='diagrams' AND ($2='' OR o.scope=$2) AND ($3='' OR o.diagram_type=$3)
 AND ($4='' OR o.search @@ websearch_to_tsquery('simple',$4) OR o.tags @> ARRAY[ltrim($4,'#')]::text[])
 AND ($7='' OR o.tags @> ARRAY[$7]::text[])
 ORDER BY pinned DESC,o.modified DESC,o.key LIMIT $5 OFFSET $6`, owner(r), bookID, kind, q, limit+1, offset, tag)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	items := []DiagramCard{}
	for rows.Next() {
		var card DiagramCard
		var body string
		if err = rows.Scan(&card.Key, &card.Title, &card.Tags, &card.Modified, &card.DiagramType, &body, &card.NotebookID, &card.NotebookName, &card.Error, &card.Pinned); err != nil {
			rows.Close()
			a.fail(w, r, err)
			return
		}
		card.Source = index.MermaidSource(body)
		items = append(items, card)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		a.fail(w, r, err)
		return
	}
	var count int
	if err = a.Engine.Pool.QueryRow(r.Context(), `SELECT count(*) FROM objects WHERE owner=$1 AND kind='diagrams' AND ($2='' OR scope=$2) AND ($3='' OR diagram_type=$3) AND ($4='' OR search @@ websearch_to_tsquery('simple',$4) OR tags @> ARRAY[ltrim($4,'#')]::text[]) AND ($5='' OR tags @> ARRAY[$5]::text[])`, owner(r), bookID, kind, q, tag).Scan(&count); err != nil {
		a.fail(w, r, err)
		return
	}
	v := View{Diagrams: true, Title: a.Notebook.Name, DiagramItems: items, DiagramCount: count, DiagramNotebook: bookID, DiagramType: kind, Query: q, Tag: tag, Offset: offset, Previous: max(0, offset-limit), Next: offset + limit, HasNext: len(items) > limit}
	if v.HasNext {
		v.DiagramItems = items[:limit]
	}
	a.render(w, r, v, 200)
}

func setDiagramMarker(front, body, kind string) (string, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(front), &doc); err != nil {
		return "", err
	}
	mapping := doc.Content[0]
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == "diagram" {
			mapping.Content[i+1] = &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: kind}
			b, err := yaml.Marshal(&doc)
			return "---\n" + string(b) + "---\n" + body, err
		}
	}
	mapping.Content = append(mapping.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "diagram"}, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: kind})
	b, err := yaml.Marshal(&doc)
	return "---\n" + string(b) + "---\n" + body, err
}

// Both book categories use the same setup forms and durable default preference.
func (v View) Books(diagrams bool) []store.Notebook {
	books := []store.Notebook{}
	for _, book := range v.Notebooks {
		if book.IsDiagramBook() == diagrams {
			books = append(books, book)
		}
	}
	return books
}
func (v View) BooksURL() string {
	if v.DiagramBooks {
		return "/diagram-books"
	}
	return "/notebooks"
}
func (v View) BookText(source string) string {
	if v.DiagramBooks {
		source = strings.NewReplacer("Notebooks", "Diagram books", "Notebook", "Diagram book", "notebooks", "diagram books", "notebook", "diagram book", "notes", "diagrams").Replace(source)
	}
	return v.T(source)
}
