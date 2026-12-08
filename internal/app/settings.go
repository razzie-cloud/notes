package app

import (
	"context"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/razzie-cloud/notes/internal/storage"
	"github.com/razzie-cloud/notes/internal/store"
)

func (a *App) notebook(fn func(*App, http.ResponseWriter, *http.Request)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		books, err := a.Repo.Notebooks(r.Context(), owner(r))
		if err != nil {
			a.fail(w, r, err)
			return
		}
		want := "notes"
		if strings.HasPrefix(r.URL.Path, "/diagrams") || strings.HasPrefix(r.URL.Path, "/v1/diagrams") {
			want = "diagrams"
		}
		if r.URL.Path == "/" || strings.HasPrefix(r.URL.Path, "/v1/admin/") {
			want = ""
		}
		candidates := []store.Notebook{}
		for _, book := range books {
			if want == "" || book.ContentKind() == want {
				candidates = append(candidates, book)
			}
		}
		id := r.URL.Query().Get("notebook")
		if id == "" {
			if len(candidates) == 0 {
				if r.Method == "GET" && (r.URL.Path == "/" || r.URL.Path == "/diagrams") {
					connections, err := a.Repo.Connections(r.Context(), owner(r))
					if err != nil {
						a.fail(w, r, err)
						return
					}
					child := &App{identityVerifier: a.identityVerifier, Config: a.Config, Engine: a.Engine, Repo: a.Repo, templates: a.templates, Notebooks: books}
					child.render(w, r, View{StorageNeeded: want != "diagrams", Diagrams: want == "diagrams", DiagramSetup: want == "diagrams", Connections: connections}, 200)
				} else {
					localizedError(w, r, "Add a book first", 409)
				}
				return
			}
			if len(candidates) > 1 && strings.HasPrefix(r.URL.Path, "/v1/") {
				http.Error(w, "Select a notebook with ?notebook=<id>", 400)
				return
			}
			id = candidates[0].ID
			for _, book := range candidates {
				if book.Default {
					id = book.ID
					break
				}
			}
		}
		n, err := a.Repo.Notebook(r.Context(), owner(r), id)
		if err != nil {
			a.fail(w, r, err)
			return
		}
		if want != "" && n.ContentKind() != want {
			a.fail(w, r, store.ErrNotFound)
			return
		}
		for _, book := range books {
			if book.ID == n.ID {
				n.Default = book.Default
				break
			}
		}
		bound, err := a.Engine.Bind(r.Context(), owner(r), id)
		if err != nil {
			a.fail(w, r, err)
			return
		}
		c, err := a.Repo.Connection(r.Context(), owner(r), n.ConnectionID)
		if err != nil {
			a.fail(w, r, err)
			return
		}
		child := &App{identityVerifier: a.identityVerifier, Config: a.Config, Engine: bound, Repo: a.Repo, templates: a.templates, Notebook: n, Notebooks: books, Writable: n.Writable(c)}
		if r.Method != "GET" && r.Method != "HEAD" && !child.Writable && !strings.HasPrefix(r.URL.Path, "/v1/admin/") {
			a.fail(w, r, store.ErrReadOnly)
			return
		}
		fn(child, w, r)
	}
}

type defaultNotebookSavedKey struct{}

func (a *App) makeDefaultNotebook(w http.ResponseWriter, r *http.Request) {
	if !form(w, r) {
		return
	}
	id := r.PathValue("id")
	if err := a.Repo.SetDefaultNotebook(r.Context(), owner(r), id); err != nil {
		a.fail(w, r, err)
		return
	}
	destination := &url.URL{Path: "/notebooks"}
	if r.PostForm.Get("return_to") == "diagram-books" {
		destination.Path = "/diagram-books"
	}
	if r.PostForm.Get("return_to") == "library" || r.PostForm.Get("return_to") == "diagram-library" {
		destination.Path = "/"
		if r.PostForm.Get("return_to") == "diagram-library" {
			destination.Path = "/diagrams"
		}
		query := url.Values{"notebook": {id}}
		for _, key := range []string{"q", "tag", "offset"} {
			if value := r.PostForm.Get(key); value != "" {
				query.Set(key, value)
			}
		}
		destination.RawQuery = query.Encode()
	}
	if r.Header.Get("HX-Request") != "true" {
		http.Redirect(w, r, destination.String(), http.StatusSeeOther)
		return
	}
	// Render current server state without adding a POST URL to browser history.
	viewRequest := r.Clone(context.WithValue(r.Context(), defaultNotebookSavedKey{}, true))
	viewRequest.Method, viewRequest.URL = http.MethodGet, destination
	w.Header().Set("HX-Retarget", "#app-layout")
	w.Header().Set("HX-Reswap", "outerHTML")
	w.Header().Set("HX-Reselect", "#app-layout")
	if destination.Path == "/diagrams" {
		a.notebook((*App).diagramsPage)(w, viewRequest)
	} else if destination.Path == "/" {
		a.notebook((*App).home)(w, viewRequest)
	} else {
		a.notebooksPage(w, viewRequest)
	}
}

func (a *App) defaultNotebookError(w http.ResponseWriter, r *http.Request, message string, status int) bool {
	if r.Header.Get("HX-Request") != "true" || r.Header.Get("HX-Target") != "default-feedback" {
		return false
	}
	if r.Context().Value(defaultNotebookSavedKey{}) == true {
		message = "Default notebook saved, but this view could not be refreshed. Reload the page to continue."
	}
	w.Header().Set("HX-Retarget", "#default-feedback")
	w.Header().Del("HX-Reselect")
	w.Header().Set("HX-Reswap", "innerHTML")
	a.renderHTML(w, r, "notebook-error", View{Message: message}, status)
	return true
}
func (a *App) storagePage(w http.ResponseWriter, r *http.Request) {
	// Preserve existing bookmarked notebook edit links with the new presentation.
	if r.URL.Query().Get("notebook") != "" {
		a.notebooksPage(w, r)
		return
	}
	connections, e := a.Repo.Connections(r.Context(), owner(r))
	if e != nil {
		a.fail(w, r, e)
		return
	}
	books, e := a.Repo.Notebooks(r.Context(), owner(r))
	if e != nil {
		a.fail(w, r, e)
		return
	}
	v := View{StoragePage: true, Connections: connections, EditConnection: &store.Connection{Provider: "AWS", Region: "us-east-1", ConditionalWrites: true}}
	v.ConnectionForm = r.URL.Query().Get("connection") != ""
	if id := r.URL.Query().Get("connection"); id != "" && id != "new" {
		c, e := a.Repo.Connection(r.Context(), owner(r), id)
		if e != nil {
			a.fail(w, r, e)
			return
		}
		if c.Shared && !store.IsAdmin(r.Context()) {
			a.fail(w, r, store.ErrForbidden)
			return
		}
		v.EditConnection = &c
		v.ConnectionLocked = c.InUse
		for _, book := range books {
			v.ConnectionLocked = v.ConnectionLocked || book.ConnectionID == c.ID
		}
	}

	a.renderStorage(w, r, v, books)
}
func (a *App) renderStorage(w http.ResponseWriter, r *http.Request, v View, books []store.Notebook) {
	v.Admin = store.IsAdmin(r.Context())
	if r.Header.Get("HX-Request") == "true" && r.Header.Get("HX-Target") == "connection-dialog-content" {
		v.ConnectionDialog = true
		a.renderHTML(w, r, "connection-dialog", v, http.StatusOK)
		return
	}
	child := &App{identityVerifier: a.identityVerifier, Config: a.Config, Engine: a.Engine, Repo: a.Repo, templates: a.templates, Notebooks: books}
	child.render(w, r, v, 200)
}
func form(w http.ResponseWriter, r *http.Request) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if r.ParseForm() != nil {
		localizedError(w, r, "Invalid settings form", 400)
		return false
	}
	return true
}
func checked(r *http.Request, key string) bool { return r.PostForm.Get(key) == "on" }
func revision(r *http.Request) int64 {
	v, _ := strconv.ParseInt(r.PostForm.Get("revision"), 10, 64)
	return v
}
func (a *App) saveConnection(w http.ResponseWriter, r *http.Request) {
	if !form(w, r) {
		return
	}
	c := store.Connection{ID: r.PathValue("id"), Owner: owner(r), Name: strings.TrimSpace(r.PostForm.Get("name")), Provider: r.PostForm.Get("provider"), Endpoint: strings.TrimSpace(r.PostForm.Get("endpoint")), Region: strings.TrimSpace(r.PostForm.Get("region")), PathStyle: checked(r, "path_style"), ReadOnly: checked(r, "read_only"), ConditionalWrites: checked(r, "conditional_writes"), AccessKey: r.PostForm.Get("access_key"), SecretKey: r.PostForm.Get("secret_key"), SessionToken: r.PostForm.Get("session_token"), Revision: revision(r)}
	c.Bucket = strings.TrimSpace(r.PostForm.Get("bucket"))
	c.Shared = checked(r, "shared")
	c.UserIDPrefix = checked(r, "user_id_prefix")
	if c.ID != "" {
		old, err := a.Repo.Connection(r.Context(), owner(r), c.ID)
		if err != nil {
			a.fail(w, r, err)
			return
		}
		if old.Shared && !store.IsAdmin(r.Context()) {
			a.fail(w, r, store.ErrForbidden)
			return
		}
		if _, submitted := r.PostForm["shared"]; submitted && c.Shared != old.Shared {
			a.fail(w, r, store.ErrConflict)
			return
		}
		c.Shared, c.Owner = old.Shared, old.Owner
	}
	if c.Shared && !store.IsAdmin(r.Context()) {
		a.fail(w, r, store.ErrForbidden)
		return
	}
	if c.UserIDPrefix && !c.Shared {
		a.connectionValidation(w, r, "User ID prefixes require a shared connection")
		return
	}
	if c.Bucket != "" && (!bucketPattern.MatchString(c.Bucket) || strings.Contains(c.Bucket, "..")) {
		a.connectionValidation(w, r, "Enter a valid fixed S3 bucket name, or leave it blank")
		return
	}
	if !store.ValidName(c.Name) || len(c.Region) > 100 || c.Region == "" || (c.Provider != "AWS" && c.Provider != "Other" && c.Provider != "Backblaze") || len(c.AccessKey) > 4096 || len(c.SecretKey) > 8192 || len(c.SessionToken) > 16384 {
		a.connectionValidation(w, r, "Enter a name, provider, region and valid credentials")
		return
	}
	if c.Endpoint == "" && c.Provider != "AWS" {
		a.connectionValidation(w, r, "This provider requires an S3 endpoint")
		return
	}
	policy, e := storage.HTTPClient(c.Endpoint, a.Config.PrivateEndpoints, a.Config.AllowHTTP)
	if e != nil {
		a.connectionValidation(w, r, "Endpoint must use HTTPS; private/HTTP endpoints require operator configuration")
		return
	}
	policy.CloseIdleConnections()
	if c.ID == "" && (c.AccessKey == "" || c.SecretKey == "") {
		a.connectionValidation(w, r, "Access key and secret key are required")
		return
	}
	c.RetainSession = c.ID != "" && c.SessionToken == "" && !checked(r, "clear_session_token")
	if e = a.Repo.SaveConnection(r.Context(), &c); e != nil {
		a.fail(w, r, e)
		return
	}
	if r.Header.Get("HX-Request") == "true" {
		w.Header().Set("HX-Location", `{"path":"/storage","target":"#app-layout","select":"#app-layout","swap":"outerHTML"}`)
		return
	}
	http.Redirect(w, r, "/storage", 303)
}

// Keep connection drafts in the browser, including newly entered credentials.
// Error responses contain only a safe message, never submitted or stored secrets.
func (a *App) connectionError(w http.ResponseWriter, r *http.Request, message string, status int) bool {
	if r.Header.Get("HX-Request") != "true" {
		return false
	}
	target := r.Header.Get("HX-Target")
	if target != "connection-feedback" && target != "connection-dialog-content" {
		return false
	}
	if target == "connection-dialog-content" {
		target = "connection-list-feedback"
	}
	w.Header().Set("HX-Retarget", "#"+target)
	a.renderHTML(w, r, "connection-error", View{Message: message}, status)
	return true
}

func (a *App) connectionValidation(w http.ResponseWriter, r *http.Request, message string) {
	if !a.connectionError(w, r, message, http.StatusUnprocessableEntity) {
		localizedError(w, r, message, http.StatusUnprocessableEntity)
	}
}

var bucketPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$`)

func (a *App) saveNotebook(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if r.ParseForm() != nil {
		a.notebookValidation(w, r, "Invalid notebook form")
		return
	}
	if id := r.PathValue("id"); id != "" {
		n, e := a.Repo.Notebook(r.Context(), owner(r), id)
		if e != nil {
			a.fail(w, r, e)
			return
		}
		if n.Revision != revision(r) {
			a.fail(w, r, store.ErrConflict)
			return
		}
		r.PostForm.Set("kind", n.ContentKind())
		n.Name = strings.TrimSpace(r.PostForm.Get("name"))
		n.ReadOnly = checked(r, "read_only")
		if !store.ValidName(n.Name) {
			a.notebookValidation(w, r, "Enter a notebook name")
			return
		}
		if e = a.Repo.SaveNotebook(r.Context(), &n, store.Secrets{}); e != nil {
			a.fail(w, r, e)
			return
		}
		notebookSaved(w, r)
		return
	}
	n := store.Notebook{Kind: r.PostForm.Get("kind"), Owner: owner(r), Name: strings.TrimSpace(r.PostForm.Get("name")), ConnectionID: r.PostForm.Get("connection_id"), Bucket: strings.TrimSpace(r.PostForm.Get("bucket")), Prefix: strings.TrimSuffix(strings.TrimSpace(r.PostForm.Get("prefix")), "/"), ReadOnly: checked(r, "read_only"), Encrypted: checked(r, "encrypted"), FilenameEncryption: r.PostForm.Get("filename_encryption"), FilenameEncoding: r.PostForm.Get("filename_encoding"), DirectoryEncryption: checked(r, "directory_encryption"), Suffix: r.PostForm.Get("suffix")}
	if n.Kind != "" && n.Kind != "notes" && n.Kind != "diagrams" {
		a.notebookValidation(w, r, "Invalid book type")
		return
	}
	if !store.ValidName(n.Name) || (n.Prefix != "" && !storage.Path(n.Prefix)) {
		a.notebookValidation(w, r, "Enter a notebook name, bucket and safe relative prefix")
		return
	}
	c, e := a.Repo.Credentials(r.Context(), owner(r), n.ConnectionID)
	if e != nil {
		a.fail(w, r, e)
		return
	}
	n.Bucket, e = c.BucketFor(n.Bucket)
	if e != nil {
		a.notebookValidation(w, r, "Bucket is fixed by the connection")
		return
	}
	if !bucketPattern.MatchString(n.Bucket) || strings.Contains(n.Bucket, "..") {
		a.notebookValidation(w, r, "Enter a valid S3 bucket name")
		return
	}
	n.ConnectionRevision = c.Revision
	secret := store.Secrets{Password: r.PostForm.Get("crypt_password"), Password2: r.PostForm.Get("crypt_password2")}
	if n.Encrypted && (secret.Password == "" || len(secret.Password) > 4096 || len(secret.Password2) > 4096 || (n.FilenameEncryption != "standard" && n.FilenameEncryption != "off") || (n.FilenameEncoding != "base32" && n.FilenameEncoding != "base64" && n.FilenameEncoding != "base32768") || !strings.HasPrefix(n.Suffix, ".") || len(n.Suffix) > 20 || strings.ContainsAny(n.Suffix, "/\\\x00\r\n") || !storage.Path("file"+n.Suffix)) {
		a.notebookValidation(w, r, "Enter a crypt password and valid crypt options")
		return
	}
	if !n.Encrypted {
		n.FilenameEncryption = "standard"
		n.FilenameEncoding = "base32"
		n.Suffix = ".bin"
	}
	mapped, close, e := a.Engine.Registry.Direct(c, n, secret)
	if e != nil {
		a.fail(w, r, e)
		return
	}
	defer close()
	// Always check credentials/bucket accessibility. For a new crypt mapping,
	// inspect raw storage so a wrong password cannot hide pre-existing objects.
	p, e := mapped.Raw.List(r.Context(), mapped.Prefix, "")
	if e != nil {
		a.fail(w, r, e)
		return
	}
	if n.Encrypted {
		if checked(r, "new_crypt_prefix") {
			if len(p.Objects) != 0 || p.Next != "" {
				a.notebookValidation(w, r, "Prefix contains data. Verify an existing encrypted file instead")
				return
			}
		} else {
			verify := r.PostForm.Get("verify_path")
			if !storage.Path(verify) {
				a.notebookValidation(w, r, "Enter a known decrypted file path, or confirm a new empty prefix")
				return
			}
			b, _, e := mapped.Get(r.Context(), owner(r)+"/"+verify, "", a.Config.MaxAttachmentBytes)
			if e != nil || len(b) == 0 {
				a.notebookValidation(w, r, "Cannot verify crypt settings with that nonempty file")
				return
			}
		}
	}
	if e = a.Repo.SaveNotebook(r.Context(), &n, secret); e != nil {
		a.fail(w, r, e)
		return
	}
	bound, e := a.Engine.Bind(r.Context(), owner(r), n.ID)
	if e == nil {
		e = bound.Rebuild(r.Context())
	}
	if e != nil {
		slog.Warn("Notebook saved; automatic reconciliation will schedule indexing", "event", "notes.scan_enqueue_failed", "error_kind", "dependency")
	}
	notebookSaved(w, r)
}
func (a *App) removeNotebook(w http.ResponseWriter, r *http.Request) {
	if !form(w, r) {
		return
	}
	if !checked(r, "confirm") {
		localizedError(w, r, "Confirm removal of this mapping", 422)
		return
	}
	n, err := a.Repo.Notebook(r.Context(), owner(r), r.PathValue("id"))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	if e := a.Repo.RemoveNotebook(r.Context(), owner(r), r.PathValue("id"), revision(r)); e != nil {
		a.fail(w, r, e)
		return
	}
	destination := "/notebooks"
	if n.IsDiagramBook() {
		destination = "/diagram-books"
	}
	http.Redirect(w, r, destination, 303)
}
func (a *App) removeConnection(w http.ResponseWriter, r *http.Request) {
	if !form(w, r) {
		return
	}
	c, err := a.Repo.Connection(r.Context(), owner(r), r.PathValue("id"))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	if c.Shared && !store.IsAdmin(r.Context()) {
		a.fail(w, r, store.ErrForbidden)
		return
	}
	if !checked(r, "confirm") {
		localizedError(w, r, "Confirm removal of this connection", 422)
		return
	}
	if e := a.Repo.RemoveConnection(r.Context(), owner(r), r.PathValue("id"), revision(r)); e != nil {
		a.fail(w, r, e)
		return
	}
	http.Redirect(w, r, "/storage", 303)
}
func (a *App) recovery(w http.ResponseWriter, r *http.Request) {
	b, e := a.Repo.Recovery(r.Context(), owner(r), r.PathValue("id"))
	if e != nil {
		a.fail(w, r, e)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", `attachment; filename="notes-crypt-recovery.json"`)
	w.Write(b)
}

// NotebookCard contains only owner-scoped public settings, never crypt secrets.
type NotebookCard struct {
	store.Notebook
	ConnectionName                        string
	ConnectionReadOnly, EffectiveReadOnly bool
}

func (a *App) notebooksPage(w http.ResponseWriter, r *http.Request) {
	connections, err := a.Repo.Connections(r.Context(), owner(r))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	books, err := a.Repo.Notebooks(r.Context(), owner(r))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	recoveries, err := a.Repo.Recoveries(r.Context(), owner(r))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	diagramBooks := r.URL.Path == "/diagram-books"
	v := View{DiagramBooks: diagramBooks, NotebooksPage: true, Connections: connections, Recoveries: recoveries,
		EditNotebook: &store.Notebook{Kind: map[bool]string{true: "diagrams", false: "notes"}[diagramBooks], FilenameEncryption: "standard", FilenameEncoding: "base32", DirectoryEncryption: true, Suffix: ".bin"}}
	byID := make(map[string]store.Connection, len(connections))
	for _, c := range connections {
		byID[c.ID] = c
	}
	for _, n := range books {
		if n.IsDiagramBook() != diagramBooks {
			continue
		}
		c := byID[n.ConnectionID]
		v.NotebookCards = append(v.NotebookCards, NotebookCard{Notebook: n, ConnectionName: c.Name, ConnectionReadOnly: c.ReadOnly, EffectiveReadOnly: !n.Writable(c)})
	}
	if len(connections) > 0 {
		v.EditNotebook.ConnectionID = connections[0].ID
	}
	if connectionID := r.URL.Query().Get("connection"); connectionID != "" {
		if c, ok := byID[connectionID]; ok {
			v.EditNotebook.ConnectionID = c.ID
		}
	}
	v.NotebookConnection = byID[v.EditNotebook.ConnectionID]
	v.EditNotebook.Bucket = v.NotebookConnection.Bucket
	id := r.URL.Query().Get("notebook")
	v.NotebookForm = id != ""
	if id != "" && id != "new" {
		n, err := a.Repo.Notebook(r.Context(), owner(r), id)
		if err != nil {
			a.fail(w, r, err)
			return
		}
		if n.IsDiagramBook() != diagramBooks {
			a.fail(w, r, store.ErrNotFound)
			return
		}
		v.EditNotebook = &n
		v.NotebookConnection = byID[n.ConnectionID]
	}
	a.renderNotebooks(w, r, v, books)
}

func (a *App) renderNotebooks(w http.ResponseWriter, r *http.Request, v View, books []store.Notebook) {
	if r.Header.Get("HX-Request") == "true" && r.Header.Get("HX-Target") == "notebook-dialog-content" {
		v.NotebookDialog = true
		v.OwnerID = owner(r)
		a.renderHTML(w, r, "notebook-dialog", v, http.StatusOK)
		return
	}
	child := &App{identityVerifier: a.identityVerifier, Config: a.Config, Engine: a.Engine, Repo: a.Repo, templates: a.templates, Notebooks: books}
	child.render(w, r, v, http.StatusOK)
}

func notebookSaved(w http.ResponseWriter, r *http.Request) {
	destination := "/notebooks"
	if r.PostForm.Get("kind") == "diagrams" {
		destination = "/diagram-books"
	}
	if r.Header.Get("HX-Request") == "true" {
		w.Header().Set("HX-Location", `{"path":"`+destination+`","target":"#app-layout","select":"#app-layout","swap":"outerHTML"}`)
		return
	}
	http.Redirect(w, r, destination, http.StatusSeeOther)
}

// Keep drafts and crypt passwords in the browser. Only safe feedback is returned.
func (a *App) notebookError(w http.ResponseWriter, r *http.Request, message string, status int) bool {
	if r.Header.Get("HX-Request") != "true" {
		return false
	}
	target := r.Header.Get("HX-Target")
	if target != "notebook-feedback" && target != "notebook-dialog-content" {
		return false
	}
	if target == "notebook-dialog-content" {
		target = "notebook-list-feedback"
	}
	w.Header().Set("HX-Retarget", "#"+target)
	a.renderHTML(w, r, "notebook-error", View{Message: message}, status)
	return true
}

func (a *App) notebookValidation(w http.ResponseWriter, r *http.Request, message string) {
	if !a.notebookError(w, r, message, http.StatusUnprocessableEntity) {
		localizedError(w, r, message, http.StatusUnprocessableEntity)
	}
}
