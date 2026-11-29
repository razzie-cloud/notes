package app

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/razzie-cloud/notes/internal/index"
	"github.com/razzie-cloud/notes/internal/web"
)

type languageKey struct{}

func withLanguage(r *http.Request) *http.Request {
	if strings.HasPrefix(r.URL.Path, "/v1/") || strings.HasPrefix(r.URL.Path, "/static/") {
		return r
	}
	locale := web.SelectLanguage(strings.Join(r.Header.Values("Accept-Language"), ","))
	return r.WithContext(context.WithValue(r.Context(), languageKey{}, locale))
}

func requestLanguage(r *http.Request) web.Language {
	locale, _ := r.Context().Value(languageKey{}).(web.Language)
	return locale
}

func languageHeaders(w http.ResponseWriter, locale web.Language) {
	w.Header().Set("Content-Language", locale.Tag())
	w.Header().Add("Vary", "Accept-Language")
}

func localizedError(w http.ResponseWriter, r *http.Request, message string, status int) {
	if !strings.HasPrefix(r.URL.Path, "/v1/") && !strings.HasPrefix(r.URL.Path, "/static/") {
		locale := requestLanguage(r)
		languageHeaders(w, locale)
		message = locale.T(message)
	}
	http.Error(w, message, status)
}

func (a *App) renderHTML(w http.ResponseWriter, r *http.Request, name string, view View, status int) {
	view.Language = requestLanguage(r)
	languageHeaders(w, view.Language)
	w.Header().Add("Vary", "HX-Request, HX-Target")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := a.templates.ExecuteTemplate(w, name, view); err != nil {
		slog.Warn("Template failed", "event", "notes.render_failed")
	}
}

type notebookActionView struct {
	web.Language
	Name string
}

func notebookAction(locale web.Language, name string) notebookActionView {
	return notebookActionView{Language: locale, Name: name}
}

func noteValidationMessage(err error) string {
	var issue index.ValidationError
	if errors.As(err, &issue) {
		return issue.Error()
	}
	return "Check the note metadata. Your draft is preserved below."
}
