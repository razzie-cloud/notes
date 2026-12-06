package app

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/razzie-cloud/notes/internal/testutil"
	"github.com/razzie-cloud/notes/tests/browser"
)

func TestDefaultNotebookBrowser(t *testing.T) {
	if os.Getenv("NOTES_BROWSER_TEST") != "1" {
		t.Skip("set NOTES_BROWSER_TEST=1 and CHROMIUM_EXECUTABLE_PATH")
	}
	a, books := defaultNotebookFixture(t)
	a.Config.Origin = "https://notes.example.test"
	handler := a.Handler()
	var failNext atomic.Bool
	var requests atomic.Int32
	b := browser.Start(func(r browser.Request) browser.Response {
		if strings.HasPrefix(r.URL, "chrome-extension://") {
			return browser.Response{Status: 204}
		}
		requests.Add(1)
		u, err := url.Parse(r.URL)
		if err != nil {
			panic(err)
		}
		if u.Scheme+"://"+u.Host != a.Config.Origin {
			panic("unexpected external request: " + r.URL)
		}
		req := httptest.NewRequest(r.Method, r.URL, strings.NewReader(r.PostData))
		for key, value := range r.Headers {
			req.Header.Set(key, value)
		}
		req.Header.Set("X-Auth-Request-User", testutil.Owner)
		req.Header.Set("X-Auth-Request-Name", "razzie")
		if r.Method == "POST" && failNext.CompareAndSwap(true, false) {
			ctx, cancel := context.WithCancel(req.Context())
			cancel()
			req = req.WithContext(ctx)
		}
		out := httptest.NewRecorder()
		handler.ServeHTTP(out, req)
		headers := map[string]string{}
		for name, values := range out.Header() {
			headers[name] = strings.Join(values, ", ")
		}
		if out.Code >= 400 && out.Code != 503 {
			panic(fmt.Sprintf("unexpected HTTP %d: %s %s", out.Code, r.URL, out.Body.String()))
		}
		return browser.Response{Status: out.Code, Type: out.Header().Get("Content-Type"), Headers: headers, Body: out.Body.Bytes()}
	})
	defer b.Close()
	b.Call("Page.addScriptToEvaluateOnNewDocument", map[string]any{"source": `window.cspErrors=[];window.consoleErrors=[];addEventListener('securitypolicyviolation',e=>cspErrors.push(e.violatedDirective));const originalError=console.error;console.error=(...args)=>{consoleErrors.push(args.join(' '));originalError(...args)};`})
	root := a.Config.Origin
	count := 0
	for _, theme := range []string{"light", "dark"} {
		b.Call("Emulation.setEmulatedMedia", map[string]any{"features": []map[string]string{{"name": "prefers-color-scheme", "value": theme}}})
		for _, width := range []int{320, 390, 768, 1440} {
			if err := a.Repo.SetDefaultNotebook(context.Background(), testutil.Owner, books[0].ID); err != nil {
				t.Fatal(err)
			}
			b.Viewport(width, 1000)
			b.Navigate(root + "/?notebook=" + books[0].ID)
			b.Run(`window.shell=document.querySelector('header');`)
			for _, book := range books {
				b.Run(`el('[aria-label=Notebooks] a[href="/?notebook=` + book.ID + `"]').click();await wait(()=>el('#main').dataset.notebook==='` + book.ID + `');await frame();assert(shell===document.querySelector('header'),'header reloaded');assert(document.documentElement.scrollWidth<=innerWidth,'overflow');assert(document.querySelectorAll('h1').length===1,'one h1');assert(document.querySelectorAll('.sidebar-default').length===1,'one default star');assert(visible(el('.account-link')),'account hidden');assert(el('.brand-mark').naturalWidth===256,'logo missing');assert(cspErrors.length===0,'CSP');const heading=el('.default-title h1').getBoundingClientRect(),control=el('.default-title .default-action,.default-title .default-badge').getBoundingClientRect();if(Math.abs(heading.y-control.y)<heading.height)assert(Math.abs(heading.y+heading.height/2-control.y-control.height/2)<2,'heading alignment');`)
				count++
			}
			b.Run(`el('[aria-label=Notebooks] a[href="/?notebook=` + books[1].ID + `"]').click();await wait(()=>el('#main').dataset.notebook==='` + books[1].ID + `');window.beforeDefaultURL=location.href;window.beforeDefaultHistory=history.length;`)
			if width == 390 || width == 1440 {
				defaultScreenshot(t, b, theme, "action", width)
			}
			b.Run(`el('.default-action').focus();assert(document.activeElement.matches('.default-action'),'keyboard focus');`)
			for _, kind := range []string{"keyDown", "keyUp"} {
				params := map[string]any{"type": kind, "key": "Enter", "code": "Enter", "windowsVirtualKeyCode": 13}
				if kind == "keyDown" {
					params["text"] = "\r"
					params["unmodifiedText"] = "\r"
				}
				b.Call("Input.dispatchKeyEvent", params)
			}
			b.Run(`await wait(()=>document.querySelector('#default-confirmation')&&document.querySelector('.default-title .default-badge'));await frame();assert(location.href===beforeDefaultURL,'mutation changed URL');assert(history.length===beforeDefaultHistory,'mutation pushed history');assert(shell===document.querySelector('header'),'mutation reloaded header');assert(el('.sidebar-default').closest('a').getAttribute('href')==='/?notebook=` + books[1].ID + `','stale sidebar star');assert(document.activeElement.id==='default-confirmation','confirmation focus');assert(cspErrors.length===0&&consoleErrors.length===0,'browser errors');`)
			if width == 390 || width == 1440 {
				defaultScreenshot(t, b, theme, "saved", width)
			}
			b.Run(`el('[aria-label=Notebooks] a[href="/?notebook=` + books[0].ID + `"]').click();await wait(()=>el('#main').dataset.notebook==='` + books[0].ID + `');el('.service-name').click();await wait(()=>location.pathname==='/'&&location.search===''&&el('#main').dataset.notebook==='` + books[1].ID + `');assert(el('.paper-card h2').textContent.includes('Projects'),'wrong default contents');`)
			// Direct URLs must keep their requested notebook.
			b.Navigate(root + "/?notebook=" + books[2].ID)
			b.Run(`assert(el('#main').dataset.notebook==='` + books[2].ID + `','deep link overridden');assert(visible(el('.default-action')),'read-only default missing');assert(!document.querySelector('.page-heading>a[role=button]'),'read-only create');el('[aria-label=Primary] a[href="/notebooks"]').click();await wait(()=>el('h1').textContent==='Notebooks');assert(document.querySelectorAll('.notebook-card').length===4,'cards missing');assert(document.querySelectorAll('[data-is-default]').length===1,'multiple defaults');assert(el('[data-is-default]').dataset.notebookId==='` + books[1].ID + `','card mismatch');assert(document.documentElement.scrollWidth<=innerWidth,'settings overflow');assert(document.querySelectorAll('#add-notebook').length===1,'add missing');assert(document.querySelectorAll('.notebook-removal').length===4,'remove missing');window.settingsURL=location.href;window.settingsHistory=history.length;`)
			count++
			if width == 390 || width == 1440 {
				defaultScreenshot(t, b, theme, "notebooks", width)
			}
			for _, i := range []int{2, 3, 0} {
				b.Run(`el('[data-notebook-id="` + books[i].ID + `"] .default-action').click();await wait(()=>el('[data-is-default]').dataset.notebookId==='` + books[i].ID + `');await frame();assert(location.href===settingsURL&&history.length===settingsHistory,'settings mutation history');assert(document.querySelectorAll('.notebook-card .default-action').length===3,'wrong action count');assert(el('.service-name').getAttribute('href')==='/','home destination');assert(document.documentElement.scrollWidth<=innerWidth,'settings overflow after swap');`)
			}
			// Current settings survive a failed real handler request.
			failNext.Store(true)
			b.Run(`el('[data-notebook-id="` + books[1].ID + `"] .default-action').click();await wait(()=>el('#default-feedback').textContent.includes('Dependency unavailable'));assert(el('[data-is-default]').dataset.notebookId==='` + books[0].ID + `','failure changed default');assert(el('h1').textContent==='Notebooks','failure replaced page');el('[data-notebook-id="` + books[1].ID + `"] .default-action').click();await wait(()=>el('[data-is-default]').dataset.notebookId==='` + books[1].ID + `');assert(cspErrors.length===0&&consoleErrors.length===0,'retry errors');`)
			// Open and cancel editing after the layout has been refreshed by a default change.
			b.Run(`el('[data-notebook-id="` + books[0].ID + `"] a[aria-haspopup=dialog]').click();await wait(()=>el('#notebook-dialog').open);assert(el('[name=name]').value==='Personal','wrong edit mapping');`)
			b.Escape()
			b.Run(`assert(!el('#notebook-dialog').open,'edit cancel');`)
		}
	}
	b.AssertNoErrors()
	t.Logf("%d layouts, both themes, four widths; real default writes, launch, direct links, keyboard, retained URL/history, dialogs and eight expected dependency failures/retries; %d requests", count, requests.Load())
}

func defaultScreenshot(t *testing.T, b *browser.Browser, theme, state string, width int) {
	t.Helper()
	b.Run(`await frame();`)
	var shot struct {
		Data string `json:"data"`
	}
	if err := json.Unmarshal(b.Call("Page.captureScreenshot", map[string]any{"format": "png", "captureBeyondViewport": false}), &shot); err != nil {
		t.Fatal(err)
	}
	raw, err := base64.StdEncoding.DecodeString(shot.Data)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(fmt.Sprintf("/tmp/notes-default-%s-%s-%d.png", theme, state, width), raw, 0600); err != nil {
		t.Fatal(err)
	}
}
