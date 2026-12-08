package app

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/razzie-cloud/notes/internal/testutil"
	"github.com/razzie-cloud/notes/tests/browser"
)

func TestSharesBrowser(t *testing.T) {
	if os.Getenv("NOTES_BROWSER_TEST") != "1" {
		t.Skip("set NOTES_BROWSER_TEST=1 and CHROMIUM_EXECUTABLE_PATH")
	}
	a, book, diagrams := shareFixture(t, true)
	mux := http.NewServeMux()
	server := httptest.NewServer(mux)
	defer server.Close()
	a.Config.ShareOrigin = server.URL
	a.Config.Origin = strings.Replace(server.URL, "127.0.0.1", "localhost", 1)
	h := a.Handler()
	mux.Handle("/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if sameShareHost(r.Host, a.Config.Origin) {
			r.Header.Set("X-Auth-Request-User", testutil.Owner)
			r.Header.Set("X-Auth-Request-Name", "razzie")
		}
		h.ServeHTTP(w, r)
	}))
	single := createTestShare(t, a, book, "a.md", "")
	whole := createTestShare(t, a, book, "", "")
	diagram := createTestShare(t, a, diagrams, "a.md", "")
	protected := createTestShare(t, a, diagrams, "", "password")
	b := browser.Start(nil)
	defer b.Close()
	defer func() {
		if failure := recover(); failure != nil {
			t.Log("browser diagnostics", string(b.Eval(`JSON.stringify({url:location.href,status:document.querySelector('.diagram-render-status')?.textContent,img:document.querySelector('[data-public-diagram] img')?.outerHTML,frames:[...document.querySelectorAll('iframe')].map(e=>e.outerHTML),errors:window.cspErrors})`)))
			b.AssertNoErrors()
			panic(failure)
		}
	}()
	b.Call("Page.addScriptToEvaluateOnNewDocument", map[string]any{"source": `window.cspErrors=[];addEventListener('securitypolicyviolation',e=>cspErrors.push(e.violatedDirective+': '+e.blockedURI));`})
	for _, theme := range []string{"light", "dark"} {
		b.Call("Emulation.setEmulatedMedia", map[string]any{"features": []map[string]string{{"name": "prefers-color-scheme", "value": theme}}})
		for _, width := range []int{390, 768, 1440} {
			b.Viewport(width, 1000)
			b.Navigate(a.Config.Origin + "/shares")
			b.Run(`assert(document.querySelector('[aria-label="Primary"] a[href="/shares"]').getBoundingClientRect().width>0,'shares visible');assert(document.documentElement.scrollWidth<=innerWidth+1,'management overflow');`)
			shareShot(t, b, theme, "management", width)
			b.Navigate(shareLink(a.Config.ShareOrigin, single.ID))
			b.Run(`assert(!document.querySelector('.sidebar,.identity,#editor'),'private controls exposed');assert(el('.document').textContent.includes('Content a.md'),'note reader');assert(!el('.document').innerHTML.includes('/v1/'),'private attachment URL');assert(document.documentElement.scrollWidth<=innerWidth+1,'note overflow');`)
			shareShot(t, b, theme, "note", width)
			b.Navigate(shareLink(a.Config.ShareOrigin, whole.ID))
			b.Run(`window.shareHeader=document.querySelector('header');el('.share-grid .tile-link').click();await wait(()=>location.search.includes('key=')&&document.querySelector('.document'));assert(shareHeader===document.querySelector('header'),'public header replaced');history.back();await wait(()=>!location.search&&document.querySelector('.share-grid'));history.forward();await wait(()=>location.search.includes('key=')&&document.querySelector('.document'));`)
			b.Navigate(shareLink(a.Config.ShareOrigin, diagram.ID))
			b.Run(`await wait(()=>document.querySelector('[data-public-diagram] img')?.naturalWidth>0);assert(document.querySelector('iframe').sandbox.value==='allow-scripts','renderer sandbox missing');assert(!document.querySelector('#editor'),'diagram editor exposed');assert(document.documentElement.scrollWidth<=innerWidth+1,'diagram overflow');el('[data-public-diagram-export=svg]').click();await wait(()=>el('[data-export-status]').textContent.length>0);`)
			shareShot(t, b, theme, "diagram", width)
		}
	}
	// Validation retains fields and passwords; success updates the panel and URL.
	b.Navigate(a.Config.Origin + "/shares?notebook=" + book.ID + "&key=a.md")
	b.Run(`window.managementHeader=document.querySelector('header');el('#share-expiration').value='10';el('#share-password').value='x'.repeat(73);el('form[action="/shares"]').requestSubmit();await wait(()=>el('#share-feedback').textContent.includes('72'));assert(el('#share-key').value==='a.md','scope draft lost');assert(el('#share-password').value.length===73,'password draft lost');el('#share-password').value='browser password';el('form[action="/shares"]').requestSubmit();await wait(()=>document.querySelectorAll('.share-card').length===3&&!el('#app-layout').classList.contains('htmx-settling'));assert(managementHeader===document.querySelector('header'),'create replaced header');const card=document.querySelector('.share-card');card.querySelector('details').open=true;card.querySelector('[name=confirm]').checked=true;card.querySelector('form').requestSubmit();await wait(()=>location.pathname==='/shares'&&document.querySelectorAll('.share-card').length===4);assert(managementHeader===document.querySelector('header'),'revoke replaced header');`)
	// The Share link participates in the existing editor draft guard.
	b.Navigate(a.Config.Origin + "/edit?notebook=" + book.ID + "&key=a.md")
	b.Run(`el('#editor [name=content]').value+=' draft';el('#editor [name=content]').dispatchEvent(new Event('input',{bubbles:true}));window.confirm=()=>false;document.querySelector('.editor-links a[href^="/shares"]').click();await new Promise(r=>setTimeout(r,150));assert(location.pathname==='/edit'&&el('#editor [name=content]').value.includes('draft'),'share navigation lost draft');window.confirm=()=>true;document.querySelector('.editor-links a[href^="/shares"]').click();await wait(()=>location.pathname==='/shares');`)
	// A first save reveals sharing without reloading either editor.
	for _, route := range []string{"/edit?notebook=" + book.ID, "/diagrams/edit?notebook=" + diagrams.ID} {
		b.Navigate(a.Config.Origin + route)
		b.Run(`assert(el('[data-share-object]').hidden,'unsaved share enabled');el('#editor [name=title]').value='New shared draft';const source=el('#editor [name=content]');if(!source.value)source.value='# Newly saved';source.dispatchEvent(new Event('input',{bubbles:true}));el('#editor').requestSubmit();await wait(()=>el('#editor [name=etag]').value!=='*'&&!el('[data-share-object]').hidden);assert(new URL(el('[data-share-object]').href).searchParams.get('key')===el('#editor [name=key]').value,'first save share path');el('[data-share-object]').click();await wait(()=>location.pathname==='/shares');`)
	}
	b.Navigate(shareLink(a.Config.ShareOrigin, protected.ID))
	b.Run(`assert(!document.querySelector('meta[property="og:title"]'),'protected metadata leaked');`)
	submitUnlock(t, b, "wrong", shareLink(a.Config.ShareOrigin, protected.ID)+"/unlock")
	b.Run(`assert(el('[role=alert]').textContent.includes('Incorrect'),'password retry feedback');`)
	submitUnlock(t, b, "password", shareLink(a.Config.ShareOrigin, protected.ID))
	b.Run(`assert(!document.querySelector('meta[property="og:title"]'),'unlocked protected metadata leaked');el('.share-grid .tile-link').click();await wait(()=>document.querySelector('[data-public-diagram] img')?.naturalWidth>0);`)
	if err := a.Repo.RemoveShare(t.Context(), protected.Owner, protected.ID); err != nil {
		t.Fatal(err)
	}
	b.Run(`el('.service-name').click();await wait(()=>!el('#public-navigation-status').hidden);assert(document.activeElement===el('#public-navigation-status'),'public failure feedback not focused');assert(!document.querySelector('.sidebar'),'public error exposed management');`)
	b.AssertNoErrors()
	fmt.Println("PASS: sharing browser flows, draft guards, sandboxed rendering, exports, password unlock, HTMX history, and both themes at three widths")
}
func shareShot(t *testing.T, b *browser.Browser, theme, screen string, width int) {
	t.Helper()
	if width == 768 {
		return
	}
	var result struct{ Data string }
	options := map[string]any{"format": "png"}
	if screen == "management" {
		var metrics struct {
			Size struct{ Height float64 } `json:"cssContentSize"`
		}
		if err := json.Unmarshal(b.Call("Page.getLayoutMetrics", nil), &metrics); err != nil {
			t.Fatal(err)
		}
		options["captureBeyondViewport"] = true
		options["clip"] = map[string]any{"x": 0, "y": 0, "width": width, "height": metrics.Size.Height, "scale": 1}
	}
	if err := json.Unmarshal(b.Call("Page.captureScreenshot", options), &result); err != nil {
		t.Fatal(err)
	}
	data, err := base64.StdEncoding.DecodeString(result.Data)
	if err != nil {
		t.Fatal(err)
	}
	destination := filepath.Join("../../docs/screenshots", fmt.Sprintf("shares-%s-%s-%d.png", screen, theme, width))
	if err = os.WriteFile(destination, data, 0644); err != nil {
		t.Fatal(err)
	}
}

func submitUnlock(t *testing.T, b *browser.Browser, password, target string) {
	t.Helper()
	type tree struct {
		FrameTree struct {
			Frame struct{ LoaderID, URL string }
		}
	}
	frame := func() tree {
		var v tree
		if err := json.Unmarshal(b.Call("Page.getFrameTree", nil), &v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	previous := frame().FrameTree.Frame.LoaderID
	b.Eval(`document.querySelector('#unlock-password').value=` + browser.Quote(password) + `;setTimeout(()=>document.querySelector('.share-unlock form').requestSubmit(),0)`)
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		current := frame().FrameTree.Frame
		if current.LoaderID != previous && current.URL == target && string(b.Eval(`document.readyState==='complete'`)) == "true" {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("unlock navigation timed out")
}
