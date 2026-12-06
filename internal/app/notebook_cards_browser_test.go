package app

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/razzie-cloud/notes/internal/testutil"
	"github.com/razzie-cloud/notes/tests/browser"
)

func TestNotebookCardsBrowser(t *testing.T) {
	if os.Getenv("NOTES_BROWSER_TEST") != "1" {
		t.Skip("set NOTES_BROWSER_TEST=1 and CHROMIUM_EXECUTABLE_PATH")
	}
	a, books := defaultNotebookFixture(t)
	a.Config.Origin = "https://notes.example.test"
	bound, err := a.Engine.Bind(context.Background(), testutil.Owner, books[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	for i := range 5 {
		body := "A short note."
		if i == 0 {
			body = strings.Repeat("## Section\n\n**Formatted** text with [another note](example.md).\n\n- One\n- Two\n\n", 25)
		}
		raw := fmt.Sprintf("---\ntitle: Note %d\ntags: [homelab]\n---\n%s", i, body)
		key := fmt.Sprintf("%s/notes/note-%d.md", testutil.Owner, i)
		if _, err = bound.Storage.Put(context.Background(), key, []byte(raw), "*", "text/markdown"); err != nil {
			t.Fatal(err)
		}
		if err = bound.Index(context.Background(), key); err != nil {
			t.Fatal(err)
		}
	}
	var failPin atomic.Bool
	handler := a.Handler()
	b := browser.Start(func(req browser.Request) browser.Response {
		if strings.HasPrefix(req.URL, "chrome-extension://") {
			return browser.Response{Status: 204}
		}
		if !strings.HasPrefix(req.URL, a.Config.Origin+"/") {
			panic("unexpected external request: " + req.URL)
		}
		if failPin.Load() && strings.Contains(req.URL, "/pins?") {
			return browser.Response{Status: 503, Type: "text/plain", Body: []byte("Fixture dependency failure")}
		}
		r := httptest.NewRequest(req.Method, req.URL, strings.NewReader(req.PostData))
		for name, value := range req.Headers {
			r.Header.Set(name, value)
		}
		r.Header.Set("X-Auth-Request-User", testutil.Owner)
		r.Header.Set("X-Auth-Request-Name", "razzie")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		headers := map[string]string{}
		for k, v := range w.Header() {
			headers[k] = strings.Join(v, ", ")
		}
		if w.Code >= 400 {
			panic(fmt.Sprintf("unexpected %d for %s: %s", w.Code, req.URL, w.Body.String()))
		}
		return browser.Response{Status: w.Code, Type: w.Header().Get("Content-Type"), Body: w.Body.Bytes(), Headers: headers}
	})
	defer b.Close()
	b.Call("Page.addScriptToEvaluateOnNewDocument", map[string]any{"source": `window.cspErrors=[];addEventListener('securitypolicyviolation',e=>cspErrors.push(e.violatedDirective));`})
	home := a.Config.Origin + "/?notebook=" + books[0].ID
	for _, theme := range []string{"light", "dark"} {
		b.Call("Emulation.setEmulatedMedia", map[string]any{"features": []map[string]string{{"name": "prefers-color-scheme", "value": theme}}})
		for _, width := range []int{320, 390, 768, 1440, 1920} {
			b.Viewport(width, 1000)
			b.Navigate(home)
			b.Run(`await frame();window.shell=el('header');assert(document.documentElement.scrollWidth<=innerWidth,'page overflow');assert(document.querySelectorAll('h1').length===1,'one heading');assert(document.querySelectorAll('.paper-card').length===6,'real note cards');assert(el('.pin-toggle').getBoundingClientRect().width>=36,'pin target width');for(const c of document.querySelectorAll('.paper-card')){const r=c.getBoundingClientRect();assert(Math.abs(r.height/r.width-Math.SQRT2)<.02,'paper ratio');}assert(!document.body.textContent.includes('Make room for an idea')&&!document.body.textContent.includes('Find a thread'),'panels removed');const long=el('[id="pin-note-0.md"]').closest('.paper-card').querySelector('.paper-preview');assert(!long.classList.contains('fits'),'long note fades');assert(long.querySelector('strong'),'real formatted Markdown');assert([...long.querySelectorAll('a')].some(a=>a.tabIndex===-1),'clipped links excluded from keyboard');assert(el('[id="pin-note-1.md"]').closest('.paper-card').querySelector('.paper-preview').classList.contains('fits'),'short note visible');assert(cspErrors.length===0,'CSP');`)
			b.Run(`el('[id="pin-note-2.md"]').click();await wait(()=>el('[id="pin-note-2.md"]').getAttribute('aria-pressed')==='true');await wait(()=>document.activeElement.id==='pin-note-2.md');assert(el('.paper-grid').firstElementChild.querySelector('[name=key]').value==='note-2.md','pin moved first');assert(shell===el('header'),'stable header');assert(!location.pathname.includes('pins'),'POST not in history');`)
			if width == 1440 || width == 390 {
				cardsScreenshot(t, b, theme, width)
			}
			b.Navigate(home)
			b.Run(`assert(el('[id="pin-note-2.md"]').getAttribute('aria-pressed')==='true','pin survives reload');el('[id="pin-note-2.md"]').click();await wait(()=>el('[id="pin-note-2.md"]').getAttribute('aria-pressed')==='false');await wait(()=>document.activeElement.id==='pin-note-2.md');`)
			failPin.Store(true)
			b.Run(`el('[id="pin-note-2.md"]').click();await wait(()=>!el('#navigation-status').hidden);assert(el('[id="pin-note-2.md"]').getAttribute('aria-pressed')==='false','failed pin retains state');`)
			failPin.Store(false)
			b.Run(`el('[id="pin-note-2.md"]').click();await wait(()=>el('[id="pin-note-2.md"]').getAttribute('aria-pressed')==='true');el('[id="pin-note-2.md"]').click();await wait(()=>el('[id="pin-note-2.md"]').getAttribute('aria-pressed')==='false');const card=el('[id="pin-note-1.md"]').closest('.paper-card'),preview=card.querySelector('.paper-preview');preview.scrollIntoView();const r=preview.getBoundingClientRect();assert(document.elementFromPoint(r.x+r.width/2,r.y+r.height/2).closest('a')===card.querySelector('.tile-link'),'whole card target');const tag=card.querySelector('.tag');tag.scrollIntoView();const tr=tag.getBoundingClientRect();assert(document.elementFromPoint(tr.x+tr.width/2,tr.y+tr.height/2).closest('a')===tag,'tag independent');assert(cspErrors.length===0,'interaction CSP');`)
		}
	}
	// Reach the library through HTMX, then use a card and exercise history/search.
	b.Navigate(home)
	b.Run(`window.shell=el('header');el('.paper-card .tile-link').click();await wait(()=>location.pathname==='/note');assert(el('.document'),'reader');el('.current-library').click();await wait(()=>location.pathname==='/');assert(el('.paper-grid'),'cards initialized after swap');el('#search-notes').value='impossible-search-term';el('.library-tools').requestSubmit();await wait(()=>!!document.querySelector('.empty-state'));assert(!document.querySelector('.paper-card'),'empty search');history.back();await wait(()=>!!document.querySelector('.paper-grid'));assert(shell===el('header'),'history retains header');assert(cspErrors.length===0,'navigation CSP');`)
	b.AssertNoErrors()
	t.Log("Ten production theme/width layouts with PostgreSQL-backed pins, reload, failure/retry, focus, HTMX navigation and history passed")
}
func cardsScreenshot(t *testing.T, b *browser.Browser, theme string, width int) {
	t.Helper()
	b.Run(`await frame();`)
	var layout struct {
		Size struct{ Height float64 } `json:"cssContentSize"`
	}
	if err := json.Unmarshal(b.Call("Page.getLayoutMetrics", nil), &layout); err != nil {
		t.Fatal(err)
	}
	var shot struct{ Data string }
	if err := json.Unmarshal(b.Call("Page.captureScreenshot", map[string]any{"format": "png", "captureBeyondViewport": true, "clip": map[string]any{"x": 0, "y": 0, "width": width, "height": layout.Size.Height, "scale": 1}}), &shot); err != nil {
		t.Fatal(err)
	}
	data, err := base64.StdEncoding.DecodeString(shot.Data)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join("..", "..", "docs", "screenshots")
	if err = os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, fmt.Sprintf("notebook-cards-%s-%d.png", theme, width)), data, 0644); err != nil {
		t.Fatal(err)
	}
}
