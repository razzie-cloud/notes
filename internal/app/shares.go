package app

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"mime"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/razzie-cloud/notes/internal/index"
	"github.com/razzie-cloud/notes/internal/storage"
	"github.com/razzie-cloud/notes/internal/store"
	"golang.org/x/crypto/bcrypt"
)

const shareCookieName = "notes_share_session"
const shareSessionTTL = 12 * time.Hour

type shareCard struct {
	store.Share
	URL    string
	Active bool
}
type publicItem struct {
	Key, Title, DiagramType string
	Tags                    []string
	Modified                time.Time
}

func sameShareHost(host, origin string) bool {
	u, err := url.Parse(origin)
	return err == nil && strings.EqualFold(host, u.Host)
}
func shareLink(origin, id string) string { return origin + "/s/" + id }
func shareExpiration(value string, now time.Time) (*time.Time, error) {
	if value == "" {
		return nil, nil
	}
	minutes, err := strconv.ParseInt(value, 10, 64)
	if err != nil || minutes <= 0 || minutes > int64((1<<63-1)/time.Minute) {
		return nil, storage.ErrPath
	}
	end := now.Add(time.Duration(minutes) * time.Minute)
	return &end, nil
}
func shareObject(s store.Share, key string) (string, error) {
	if key == "" {
		key = s.Key
	}
	if !storage.Path(key) || !strings.HasSuffix(key, ".md") || s.Key != "" && key != s.Key {
		return "", store.ErrNotFound
	}
	return key, nil
}
func shareAttachment(s store.Share, key string) (string, error) {
	if s.IsDiagram() {
		return "", store.ErrNotFound
	}
	_, kind, _, note, ok := storage.Split("", s.Owner+"/attachments/"+key)
	if !ok || kind != "attachments" || s.Key != "" && note != s.Key {
		return "", store.ErrNotFound
	}
	return note, nil
}

func (a *App) shareList(w http.ResponseWriter, r *http.Request) {
	a.renderShares(w, r, View{ShareBook: r.URL.Query().Get("notebook"), ShareKey: r.URL.Query().Get("key")}, 200)
}
func (a *App) renderShares(w http.ResponseWriter, r *http.Request, v View, status int) {
	if a.Config.ShareOrigin == "" {
		http.NotFound(w, r)
		return
	}
	books, err := a.Repo.Notebooks(r.Context(), owner(r))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	if v.ShareBook != "" {
		found := false
		for _, b := range books {
			found = found || b.ID == v.ShareBook
		}
		if !found {
			http.NotFound(w, r)
			return
		}
	}
	if v.ShareKey != "" && (!storage.Path(v.ShareKey) || !strings.HasSuffix(v.ShareKey, ".md")) {
		a.fail(w, r, storage.ErrPath)
		return
	}
	limit, offset, err := page(r)
	if err != nil {
		a.fail(w, r, storage.ErrPath)
		return
	}
	items, err := a.Repo.Shares(r.Context(), owner(r), v.ShareBook, limit+1, offset)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	v.HasNext = len(items) > limit
	if v.HasNext {
		items = items[:limit]
	}
	for _, item := range items {
		v.ShareItems = append(v.ShareItems, shareCard{Share: item, URL: shareLink(a.Config.ShareOrigin, item.ID), Active: !item.Expired(time.Now())})
	}
	v.SharesPage = true
	v.Title = requestLanguage(r).T("Shares")
	v.Offset = offset
	v.Previous = max(0, offset-limit)
	v.Next = offset + limit
	child := &App{identityVerifier: a.identityVerifier, Config: a.Config, Engine: a.Engine, Repo: a.Repo, templates: a.templates, Notebooks: books}
	child.render(w, r, v, status)
}
func (a *App) createShare(w http.ResponseWriter, r *http.Request) {
	if a.Config.ShareOrigin == "" {
		http.NotFound(w, r)
		return
	}
	if !form(w, r) {
		return
	}
	v := View{ShareBook: r.PostForm.Get("notebook"), ShareKey: r.PostForm.Get("key"), ShareMinutes: r.PostForm.Get("minutes")}
	reject := func(message string) {
		if a.shareError(w, r, message, 422) {
			return
		}
		v.Message = message
		a.renderShares(w, r, v, 422)
	}
	book, err := a.Repo.Notebook(r.Context(), owner(r), v.ShareBook)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	if v.ShareKey != "" {
		if !storage.Path(v.ShareKey) || !strings.HasSuffix(v.ShareKey, ".md") {
			reject("Invalid object path")
			return
		}
		fs, _, err := a.Engine.Registry.Open(r.Context(), owner(r), book.ID)
		if err != nil {
			a.fail(w, r, err)
			return
		}
		if _, err = fs.Head(r.Context(), owner(r)+"/"+book.ContentKind()+"/"+v.ShareKey); err != nil {
			a.fail(w, r, err)
			return
		}
	}
	expiration, err := shareExpiration(v.ShareMinutes, time.Now())
	if err != nil {
		reject("Expiration must be a positive whole number of minutes.")
		return
	}
	password := r.PostForm.Get("password")
	if len(password) > 72 {
		reject("Password must be at most 72 UTF-8 bytes.")
		return
	}
	s := store.Share{Owner: owner(r), NotebookID: book.ID, Key: v.ShareKey, ExpiresAt: expiration}
	if password != "" {
		hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
		if err != nil {
			a.fail(w, r, err)
			return
		}
		s.PasswordHash = string(hash)
	}
	if err = a.Repo.CreateShare(r.Context(), &s); err != nil {
		a.fail(w, r, err)
		return
	}
	shareRedirect(w, r, "/shares?notebook="+url.QueryEscape(book.ID))
}
func (a *App) revokeShare(w http.ResponseWriter, r *http.Request) {
	if a.Config.ShareOrigin == "" {
		http.NotFound(w, r)
		return
	}
	if !form(w, r) {
		return
	}
	if r.PostForm.Get("confirm") != "on" {
		localizedError(w, r, "Confirm revocation to continue.", 422)
		return
	}
	if err := a.Repo.RemoveShare(r.Context(), owner(r), r.PathValue("share")); err != nil {
		a.fail(w, r, err)
		return
	}
	shareRedirect(w, r, "/shares")
}

func shareMAC(s store.Share, expiry string) string {
	mac := hmac.New(sha256.New, s.SessionKey)
	mac.Write([]byte(s.ID + ":" + expiry))
	return hex.EncodeToString(mac.Sum(nil))
}
func validShareSession(r *http.Request, s store.Share, now time.Time) bool {
	if s.Expired(now) {
		return false
	}
	c, err := r.Cookie(shareCookieName)
	if err != nil || len(c.Value) > 128 || len(s.SessionKey) != 32 {
		return false
	}
	parts := strings.Split(c.Value, ".")
	if len(parts) != 2 {
		return false
	}
	expiry, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || expiry <= now.Unix() || expiry > now.Add(shareSessionTTL).Unix() {
		return false
	}
	return hmac.Equal([]byte(parts[1]), []byte(shareMAC(s, parts[0])))
}
func (a *App) publicHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /s/{share}", a.publicShare)
	mux.HandleFunc("GET /s/{share}/download", a.publicShare)
	mux.HandleFunc("GET /s/{share}/attachment", a.publicShare)
	mux.HandleFunc("POST /s/{share}/unlock", a.publicShare)
	return mux
}
func (a *App) renderPublic(w http.ResponseWriter, r *http.Request, v View, status int) {
	v.LandingOrigin = a.Config.LandingOrigin
	if v.LandingOrigin == "" {
		v.LandingOrigin = "https://razzie.cloud"
	}
	a.renderHTML(w, r, "public-share", v, status)
}
func (a *App) publicShare(w http.ResponseWriter, r *http.Request) {
	// No content, credentials, or authorization snapshots are cached. Revocation
	// affects the next request on every replica; in-flight responses may finish.
	s, err := a.Repo.PublicShare(r.Context(), r.PathValue("share"))
	if err != nil {
		a.publicFailure(w, r, err)
		return
	}
	if s.Expired(time.Now()) {
		http.NotFound(w, r)
		return
	}
	base := shareLink("", s.ID)
	prompt := func(message string, status int) {
		a.renderPublic(w, r, View{Title: requestLanguage(r).T("Shared content"), ShareURL: base, SharePassword: true, Message: message}, status)
	}
	if r.Method == http.MethodPost {
		if len(r.Header.Values("Origin")) != 1 || r.Header.Get("Origin") != a.Config.ShareOrigin {
			localizedError(w, r, "Same-origin request required", 403)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		if r.ParseForm() != nil {
			localizedError(w, r, "Invalid form", 422)
			return
		}
		if s.PasswordHash == "" {
			http.Redirect(w, r, base, 303)
			return
		}
		if !a.passwordRate.Allow() {
			w.Header().Set("Retry-After", "1")
			prompt("Try again shortly", 429)
			return
		}
		select {
		case a.passwordSlots <- struct{}{}:
			defer func() { <-a.passwordSlots }()
		default:
			w.Header().Set("Retry-After", "1")
			prompt("Try again shortly", 429)
			return
		}
		password := r.PostForm.Get("password")
		if len(password) > 72 || bcrypt.CompareHashAndPassword([]byte(s.PasswordHash), []byte(password)) != nil {
			prompt("Incorrect password.", 403)
			return
		}
		now := time.Now()
		end := now.Add(shareSessionTTL)
		if s.ExpiresAt != nil && s.ExpiresAt.Before(end) {
			end = *s.ExpiresAt
		}
		if !now.Before(end) {
			http.NotFound(w, r)
			return
		}
		expiry := strconv.FormatInt(end.Unix(), 10)
		http.SetCookie(w, &http.Cookie{Name: shareCookieName, Value: expiry + "." + shareMAC(s, expiry), Path: base, Secure: strings.HasPrefix(a.Config.ShareOrigin, "https://"), HttpOnly: true, SameSite: http.SameSiteLaxMode, Expires: end, MaxAge: int(end.Sub(now).Seconds())})
		http.Redirect(w, r, base, 303)
		return
	}
	if s.PasswordHash != "" && !validShareSession(r, s, time.Now()) {
		prompt("", 200)
		return
	}
	fs, book, err := a.Engine.Registry.Open(r.Context(), s.Owner, s.NotebookID)
	if err != nil {
		a.publicFailure(w, r, err)
		return
	}
	// The immutable book kind defines the namespace even for coincident S3 roots.
	if book.ContentKind() != s.Kind {
		http.NotFound(w, r)
		return
	}
	if strings.HasSuffix(r.URL.Path, "/attachment") {
		a.publicAttachment(w, r, s, fs)
		return
	}
	key := r.URL.Query().Get("key")
	v := View{Share: s, ShareURL: base, Title: s.BookName, Diagrams: s.IsDiagram()}
	if key == "" && s.WholeBook() && !strings.HasSuffix(r.URL.Path, "/download") {
		a.publicLibrary(w, r, v)
		return
	}
	key, err = shareObject(s, key)
	if err != nil {
		a.publicFailure(w, r, err)
		return
	}
	body, meta, err := fs.Get(r.Context(), s.Owner+"/"+s.Kind+"/"+key, "", a.Config.MaxNoteBytes)
	if err != nil {
		a.publicFailure(w, r, err)
		return
	}
	if strings.HasSuffix(r.URL.Path, "/download") {
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": path.Base(key)}))
		http.ServeContent(w, r, path.Base(key), meta.Modified, bytes.NewReader(body))
		return
	}
	doc, err := index.Parse(key, body)
	if err != nil {
		localizedError(w, r, "Content could not be rendered", 422)
		return
	}
	v.Key = key
	v.Title = doc.Title
	v.NoteTags = doc.Tags
	v.Modified = meta.Modified
	if s.IsDiagram() {
		v.Body = index.MermaidSource(doc.Body)
	} else {
		v.Rendered = renderSharedMarkdown(doc.Body, s, key)
		rows, err := a.Engine.Pool.Query(r.Context(), `SELECT relative_key,size FROM objects WHERE scope=$1 AND owner=$2 AND kind='attachments' AND note_key=$3 ORDER BY key LIMIT 100`, s.NotebookID, s.Owner, key)
		if err != nil {
			a.publicFailure(w, r, err)
			return
		}
		for rows.Next() {
			var item Attachment
			if err = rows.Scan(&item.Key, &item.Size); err != nil {
				break
			}
			v.Attachments = append(v.Attachments, item)
		}
		if err == nil {
			err = rows.Err()
		}
		rows.Close()
		if err != nil {
			a.publicFailure(w, r, err)
			return
		}
	}
	a.renderPublic(w, r, v, 200)
}
func (a *App) publicAttachment(w http.ResponseWriter, r *http.Request, s store.Share, fs storage.Store) {
	key := r.URL.Query().Get("key")
	note, err := shareAttachment(s, key)
	if err != nil {
		a.publicFailure(w, r, err)
		return
	}
	// Attachments retained after note deletion are never public by themselves.
	if _, err = fs.Head(r.Context(), s.Owner+"/notes/"+note); err != nil {
		a.publicFailure(w, r, err)
		return
	}
	body, meta, err := fs.Get(r.Context(), s.Owner+"/attachments/"+key, "", a.Config.MaxAttachmentBytes)
	if err != nil {
		a.publicFailure(w, r, err)
		return
	}
	contentType := "application/octet-stream"
	disposition := "attachment"
	if r.URL.Query().Get("inline") == "1" {
		contentType = http.DetectContentType(body)
		switch contentType {
		case "image/jpeg", "image/png", "image/gif", "image/webp", "image/avif", "image/bmp", "image/x-icon":
		default:
			localizedError(w, r, "Attachment is not a supported image", 415)
			return
		}
		disposition = "inline"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{"filename": path.Base(key)}))
	http.ServeContent(w, r, path.Base(key), meta.Modified, bytes.NewReader(body))
}
func (a *App) publicLibrary(w http.ResponseWriter, r *http.Request, v View) {
	limit, offset, err := page(r)
	q, tag, kind := r.URL.Query().Get("q"), r.URL.Query().Get("tag"), r.URL.Query().Get("type")
	if err != nil || len(q) > 1024 || len(tag) > 128 || kind != "" && (!v.Diagrams || !index.DiagramType(kind)) {
		localizedError(w, r, "Invalid search", 400)
		return
	}
	rows, err := a.Engine.Pool.Query(r.Context(), `SELECT relative_key,title,tags,modified,diagram_type FROM objects
 WHERE scope=$1 AND owner=$2 AND kind=$3 AND ($4='' OR search @@ websearch_to_tsquery('simple',$4))
 AND ($5='' OR tags @> ARRAY[$5]::text[]) AND ($6='' OR diagram_type=$6)
 ORDER BY modified DESC,key LIMIT $7 OFFSET $8`, v.Share.NotebookID, v.Share.Owner, v.Share.Kind, q, tag, kind, limit+1, offset)
	if err != nil {
		a.publicFailure(w, r, err)
		return
	}
	for rows.Next() {
		var item publicItem
		if err = rows.Scan(&item.Key, &item.Title, &item.Tags, &item.Modified, &item.DiagramType); err != nil {
			break
		}
		v.PublicItems = append(v.PublicItems, item)
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		a.publicFailure(w, r, err)
		return
	}
	v.HasNext = len(v.PublicItems) > limit
	if v.HasNext {
		v.PublicItems = v.PublicItems[:limit]
	}
	v.PublicLibrary = true
	v.Query = q
	v.Tag = tag
	v.DiagramType = kind
	v.DiagramTypes = diagramTypes
	v.Offset = offset
	v.Previous = max(0, offset-limit)
	v.Next = offset + limit
	a.renderPublic(w, r, v, 200)
}
func (a *App) publicFailure(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, store.ErrNotFound) || errors.Is(err, storage.ErrNotFound) || errors.Is(err, storage.ErrPath) {
		http.NotFound(w, r)
		return
	}
	a.logFailure(w, r, err)
	localizedError(w, r, "Content unavailable; retry later", 503)
}

func shareRedirect(w http.ResponseWriter, r *http.Request, destination string) {
	if r.Header.Get("HX-Request") == "true" {
		value, _ := json.Marshal(map[string]string{"path": destination, "target": "#app-layout", "select": "#app-layout", "swap": "outerHTML"})
		w.Header().Set("HX-Location", string(value))
		return
	}
	http.Redirect(w, r, destination, http.StatusSeeOther)
}
func (a *App) shareError(w http.ResponseWriter, r *http.Request, message string, status int) bool {
	target := r.Header.Get("HX-Target")
	if r.Method != "POST" || !strings.HasPrefix(r.URL.Path, "/shares") || r.Header.Get("HX-Request") != "true" || !(target == "share-feedback" || strings.HasPrefix(target, "share-revoke-feedback-")) {
		return false
	}
	a.renderHTML(w, r, "share-error", View{Message: message}, status)
	return true
}
