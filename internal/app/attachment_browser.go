package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/razzie-cloud/notes/internal/db"
	"github.com/razzie-cloud/notes/internal/storage"
	"github.com/razzie-cloud/notes/internal/store"
)

var errAttachmentParentExists = errors.New("attachment parent exists")

type BrowserAttachment struct {
	Attachment
	NoteKey, NoteTitle, Type, RemoveURL string
	Orphan, ParentUnknown               bool
}

func attachmentBrowseView(values url.Values, notebook string) (View, error) {
	v := View{AttachmentBrowser: true, Title: "Attachments", Query: values.Get("q"), AttachmentCategory: values.Get("category")}
	if v.AttachmentCategory == "" {
		v.AttachmentCategory = "all"
	}
	var err error
	if values.Get("offset") != "" {
		v.Offset, err = strconv.Atoi(values.Get("offset"))
	}
	if err != nil || v.Offset < 0 || v.Offset > 1000000 || len(v.Query) > 1024 || v.AttachmentCategory != "all" && v.AttachmentCategory != "orphaned" {
		return View{}, storage.ErrPath
	}
	v.Previous, v.Next = max(0, v.Offset-50), v.Offset+50
	v.BrowserURL = attachmentBrowseURL(notebook, v)
	return v, nil
}

func attachmentBrowseURL(notebook string, v View) string {
	values := url.Values{"notebook": {notebook}, "category": {v.AttachmentCategory}}
	if v.Query != "" {
		values.Set("q", v.Query)
	}
	if v.Offset > 0 {
		values.Set("offset", strconv.Itoa(v.Offset))
	}
	return "/attachments?" + values.Encode()
}

func (a *App) attachmentBrowser(w http.ResponseWriter, r *http.Request) {
	v, err := attachmentBrowseView(r.URL.Query(), a.Notebook.ID)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	// The index selects a bounded page of candidates; only storage can establish
	// absence. An unindexed note must never make its files deletable.
	rows, err := a.Engine.Pool.Query(r.Context(), `SELECT a.relative_key,a.note_key,a.size,a.etag,coalesce(n.title,'')
		FROM objects a LEFT JOIN objects n ON n.scope=a.scope AND n.owner=a.owner AND n.kind='notes' AND n.key=$5||'notes/'||a.note_key
		WHERE a.scope=$1 AND a.owner=$2 AND a.kind='attachments'
		AND ($3='' OR strpos(lower(a.relative_key||' '||a.note_key||' '||coalesce(n.title,'')),lower($3))>0)
		AND ($4='all' OR n.key IS NULL) ORDER BY a.key LIMIT 51 OFFSET $6`, a.Engine.Scope, owner(r), v.Query, v.AttachmentCategory, a.Engine.Prefix+owner(r)+"/", v.Offset)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	var candidates []BrowserAttachment
	for rows.Next() {
		var item BrowserAttachment
		if err = rows.Scan(&item.Key, &item.NoteKey, &item.Size, &item.ETag, &item.NoteTitle); err != nil {
			break
		}
		candidates = append(candidates, item)
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close() // Release the query connection before managed storage acquires one.
	if err != nil {
		a.fail(w, r, err)
		return
	}
	v.HasNext = len(candidates) > 50
	if v.HasNext {
		candidates = candidates[:50]
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	parents := map[string]error{}
	for _, item := range candidates {
		parentErr, checked := parents[item.NoteKey]
		if !checked {
			checkCtx, stop := context.WithTimeout(ctx, 2*time.Second)
			_, parentErr = a.Engine.Storage.Head(checkCtx, a.Engine.Prefix+owner(r)+"/notes/"+item.NoteKey)
			stop()
			parents[item.NoteKey] = parentErr
		}
		item.Orphan = errors.Is(parentErr, storage.ErrNotFound)
		item.ParentUnknown = parentErr != nil && !item.Orphan
		v.AttachmentChecksFailed = v.AttachmentChecksFailed || item.ParentUnknown
		if v.AttachmentCategory == "orphaned" && !item.Orphan {
			continue
		}
		if item.NoteTitle == "" {
			item.NoteTitle = path.Base(item.NoteKey)
		}
		item.Type = strings.TrimPrefix(strings.ToUpper(path.Ext(item.Key)), ".")
		if item.Type == "" || len(item.Type) > 12 {
			item.Type = "File"
		}
		if item.Orphan {
			checkCtx, stop := context.WithTimeout(ctx, 2*time.Second)
			meta, headErr := a.Engine.Storage.Head(checkCtx, a.Engine.Prefix+owner(r)+"/attachments/"+item.Key)
			stop()
			if errors.Is(headErr, storage.ErrNotFound) {
				continue // A stale index entry is not a stored orphan.
			}
			if headErr != nil {
				v.AttachmentChecksFailed = true
			} else {
				item.WriteETag, item.Size = meta.Validator(), meta.Size
				values := url.Values{"notebook": {a.Notebook.ID}, "key": {item.Key}, "etag": {item.WriteETag}, "q": {v.Query}, "category": {v.AttachmentCategory}, "offset": {strconv.Itoa(v.Offset)}}
				item.RemoveURL = "/attachments/remove?" + values.Encode()
			}
		}
		v.BrowseAttachments = append(v.BrowseAttachments, item)
	}
	a.render(w, r, v, http.StatusOK)
}

func (a *App) browserAttachment(r *http.Request, relative, etag string) (BrowserAttachment, error) {
	full := a.Engine.Prefix + owner(r) + "/attachments/" + relative
	_, kind, _, note, ok := storage.Split(a.Engine.Prefix, full)
	if !ok || kind != "attachments" {
		return BrowserAttachment{}, storage.ErrPath
	}
	if !validETag(etag) {
		return BrowserAttachment{}, storage.ErrConflict
	}
	return BrowserAttachment{Attachment: Attachment{Key: relative, WriteETag: etag}, NoteKey: note, Orphan: true}, nil
}

func (a *App) confirmOrphanRemoval(w http.ResponseWriter, r *http.Request) {
	if !a.Writable {
		a.fail(w, r, store.ErrReadOnly)
		return
	}
	v, err := attachmentBrowseView(r.URL.Query(), a.Notebook.ID)
	if err == nil {
		var item BrowserAttachment
		item, err = a.browserAttachment(r, r.URL.Query().Get("key"), r.URL.Query().Get("etag"))
		if err == nil {
			err = a.checkOrphan(r.Context(), r, item)
		}
		v.AttachmentDelete = &item
	}
	if err != nil {
		a.fail(w, r, err)
		return
	}
	if r.Header.Get("HX-Request") == "true" && r.Header.Get("HX-Target") == "attachment-dialog-content" {
		v.Notebook = a.Notebook
		v.AttachmentDialog = true
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := a.templates.ExecuteTemplate(w, "attachment-confirmation", v); err != nil {
			slog.Warn("Template failed", "event", "notes.render_failed")
		}
		return
	}
	v.Title = "Delete orphaned attachment"
	a.render(w, r, v, http.StatusOK)
}

func (a *App) checkOrphan(ctx context.Context, r *http.Request, item BrowserAttachment) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	_, err := a.Engine.Storage.Head(ctx, a.Engine.Prefix+owner(r)+"/notes/"+item.NoteKey)
	if err == nil {
		return errAttachmentParentExists
	}
	if !errors.Is(err, storage.ErrNotFound) {
		return err
	}
	meta, err := a.Engine.Storage.Head(ctx, a.Engine.Prefix+owner(r)+"/attachments/"+item.Key)
	if err == nil && meta.Validator() != item.WriteETag {
		return storage.ErrConflict
	}
	return err
}

func (a *App) deleteOrphanForm(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 8192)
	if r.ParseForm() != nil || r.PostForm.Get("confirm") != "on" {
		a.fail(w, r, storage.ErrPath)
		return
	}
	v, err := attachmentBrowseView(r.PostForm, a.Notebook.ID)
	var item BrowserAttachment
	if err == nil {
		item, err = a.browserAttachment(r, r.PostForm.Get("key"), r.PostForm.Get("etag"))
	}
	if err == nil {
		err = a.deleteOrphan(r, item)
	}
	if err != nil {
		a.fail(w, r, err)
		return
	}
	// Repair the derived listing immediately when possible. Failure cannot undo
	// the completed storage deletion; the queued index job will reconcile it.
	if err := a.Engine.Index(r.Context(), a.Engine.Prefix+owner(r)+"/attachments/"+item.Key); err != nil {
		slog.Warn("Attachment deleted; listing update pending", "event", "notes.attachment_index_pending")
	}
	if r.Header.Get("HX-Request") == "true" {
		trigger, _ := json.Marshal(map[string]string{"attachmentDeleted": v.BrowserURL})
		w.Header().Set("HX-Trigger", string(trigger))
		w.WriteHeader(http.StatusNoContent)
		return
	}
	http.Redirect(w, r, v.BrowserURL, http.StatusSeeOther)
}

func (a *App) deleteOrphan(r *http.Request, item BrowserAttachment) error {
	full := a.Engine.Prefix + owner(r) + "/attachments/" + item.Key
	tx, err := db.ObjectLock(r.Context(), a.Engine.Pool, a.Engine.Scope, full)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.WithoutCancel(r.Context()))
	// Attachments sort before notes. Lock both before policy/physical locks so a
	// concurrent note creation in this notebook cannot pass the absence check.
	if err = db.LockObject(r.Context(), tx, a.Engine.Scope, a.Engine.Prefix+owner(r)+"/notes/"+item.NoteKey); err != nil {
		return err
	}
	ctx := store.WithTransaction(r.Context(), tx)
	if err = a.checkOrphan(ctx, r, item); err != nil {
		return err
	}
	if err = a.Engine.Storage.Delete(ctx, full, item.WriteETag); err != nil {
		return err
	}
	a.queueAfterWrite(ctx, tx, full)
	return nil
}

func (a *App) attachmentBrowserError(w http.ResponseWriter, r *http.Request, message string, status int) bool {
	if r.Header.Get("HX-Request") != "true" {
		return false
	}
	target := r.Header.Get("HX-Target")
	if target != "attachment-dialog-content" && target != "attachment-delete-feedback" {
		return false
	}
	if target == "attachment-dialog-content" {
		target = "attachment-list-feedback"
	}
	w.Header().Set("HX-Retarget", "#"+target)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	book := a.Notebook.ID
	if book == "" {
		book = r.URL.Query().Get("notebook")
	}
	values := r.URL.Query()
	if r.Method == "POST" {
		values = r.PostForm
	}
	v, err := attachmentBrowseView(values, book)
	if err != nil {
		v, _ = attachmentBrowseView(url.Values{}, book)
	}
	v.Message = message
	if err := a.templates.ExecuteTemplate(w, "attachment-error", v); err != nil {
		slog.Warn("Template failed", "event", "notes.render_failed")
	}
	return true
}

func attachmentSize(size int64) string {
	if size < 1024 {
		return fmt.Sprintf("%d B", size)
	}
	n := float64(size)
	for _, unit := range []string{"KB", "MB", "GB", "TB"} {
		n /= 1024
		if n < 1024 || unit == "TB" {
			return fmt.Sprintf("%.1f %s", n, unit)
		}
	}
	return ""
}
