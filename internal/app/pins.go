package app

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/razzie-cloud/notes/internal/storage"
)

// Pins are personal preferences, including for read-only notebooks. They never
// write Markdown or depend on the lifetime of a derived object-index row.
func (a *App) pinNote(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 8192)
	if r.ParseForm() != nil {
		localizedError(w, r, "Invalid form", 400)
		return
	}
	bookID := r.URL.Query().Get("notebook")
	if _, err := a.Repo.Notebook(r.Context(), owner(r), bookID); err != nil {
		a.fail(w, r, err)
		return
	}
	key, pinned := r.PostForm.Get("key"), r.PostForm.Get("pinned")
	if !storage.Path(key) || len(key) > 1024 || !strings.HasSuffix(key, ".md") || (pinned != "true" && pinned != "false") {
		a.fail(w, r, storage.ErrPath)
		return
	}
	if pinned == "true" {
		result, err := a.Engine.Pool.Exec(r.Context(), `INSERT INTO pinned_notes(notebook_id,owner,key)
 SELECT scope,owner,relative_key FROM objects WHERE scope=$1 AND owner=$2 AND kind IN ('notes','diagrams') AND relative_key=$3
 ON CONFLICT(notebook_id,owner,key) DO UPDATE SET key=EXCLUDED.key`, bookID, owner(r), key)
		if err != nil {
			a.fail(w, r, err)
			return
		}
		if result.RowsAffected() == 0 {
			a.fail(w, r, storage.ErrNotFound)
			return
		}
	} else {
		if _, err := a.Engine.Pool.Exec(r.Context(), `DELETE FROM pinned_notes WHERE notebook_id=$1 AND owner=$2 AND key=$3`, bookID, owner(r), key); err != nil {
			a.fail(w, r, err)
			return
		}
	}
	destination := &url.URL{Path: "/", RawQuery: url.Values{"notebook": {bookID}}.Encode()}
	query := destination.Query()
	for _, name := range []string{"q", "tag", "offset", "limit"} {
		if value := r.PostForm.Get(name); value != "" {
			query.Set(name, value)
		}
	}
	if r.PostForm.Get("diagrams") == "true" {
		destination.Path = "/diagrams"
		query.Set("notebook", bookID)
		query.Set("type", r.PostForm.Get("type"))
	}
	destination.RawQuery = query.Encode()
	if r.Header.Get("HX-Request") != "true" {
		http.Redirect(w, r, destination.String(), http.StatusSeeOther)
		return
	}
	viewRequest := r.Clone(r.Context())
	viewRequest.Method, viewRequest.URL = http.MethodGet, destination
	if destination.Path == "/diagrams" {
		a.notebook((*App).diagramsPage)(w, viewRequest)
	} else {
		a.notebook((*App).home)(w, viewRequest)
	}
}
