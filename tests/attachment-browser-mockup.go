//go:build ignore

// Run from notes/: CHROMIUM_EXECUTABLE_PATH=/usr/bin/brave go run tests/attachment-browser-mockup.go
package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/razzie-cloud/notes/tests/browser"
)

func check(err error) {
	if err != nil {
		panic(err)
	}
}
func main() { browser.Main(run) }
func run() {
	root := filepath.Dir(browser.Root())
	server := httptest.NewServer(http.FileServer(http.Dir(root)))
	defer server.Close()
	var mu sync.Mutex
	var bad []string
	var requests int
	var failReceipt atomic.Bool
	for _, theme := range []string{"light", "dark"} {
		func() {
			b := browser.Start(func(r browser.Request) browser.Response {
				if strings.HasPrefix(r.URL, "chrome-extension://") {
					return browser.Response{Status: 204}
				}
				mu.Lock()
				requests++
				if !strings.HasPrefix(r.URL, server.URL+"/") || r.Method != "GET" || r.PostData != "" || strings.Contains(r.URL, "secret-search") {
					bad = append(bad, r.Method+" "+r.URL)
				}
				mu.Unlock()
				if !strings.HasPrefix(r.URL, server.URL+"/") {
					return browser.Response{Status: 403}
				}
				if failReceipt.Load() && strings.HasSuffix(r.URL, "attachment-browser-deleted.html") {
					return browser.Response{Status: 503, Type: "text/plain", Body: []byte("Intentional fixture failure")}
				}
				res, err := server.Client().Get(r.URL)
				check(err)
				defer res.Body.Close()
				data, err := io.ReadAll(res.Body)
				check(err)
				if res.StatusCode != 200 {
					mu.Lock()
					bad = append(bad, fmt.Sprint(res.StatusCode)+" "+r.URL)
					mu.Unlock()
				}
				return browser.Response{Status: res.StatusCode, Type: res.Header.Get("Content-Type"), Body: data}
			})
			defer b.Close()
			b.Call("Page.addScriptToEvaluateOnNewDocument", map[string]any{"source": `window.cspErrors=[];window.consoleErrors=[];addEventListener('securitypolicyviolation',e=>cspErrors.push(e.violatedDirective));const error=console.error;console.error=(...args)=>{consoleErrors.push(args.join(' '));error(...args)};`})
			prefix := ""
			if theme == "dark" {
				prefix = "dark/"
			}
			url := server.URL + "/notes/docs/mockups/" + prefix + "attachment-browser.html"
			for _, width := range []int{320, 390, 768, 1440} {
				b.Viewport(width, 1000)
				for _, book := range []string{"personal", "projects", "archive", "ideas"} {
					b.Navigate(url + "?notebook=" + book)
					b.Run(`await wait(()=>document.body.dataset.ready==='true');assert(el('#attachment-workspace').dataset.book===` + browser.Quote(book) + `,'notebook context');assert(document.querySelectorAll('h1').length===1,'one heading');assert(visible(el('.account-link'))&&visible(el('#attachments-nav')),'mobile account and attachment navigation');assert(document.documentElement.scrollWidth<=innerWidth,'page overflow');assert([...document.images].every(img=>img.complete&&img.naturalWidth),'loaded assets');assert(document.querySelectorAll('[data-book-link][aria-current]').length===1,'one selected notebook');const count=el('.notebooks-heading .nav-count').getBoundingClientRect(),heading=el('.notebooks-heading h2').getBoundingClientRect();assert(Math.abs(count.y+count.height/2-heading.y-heading.height/2)<2,'notebook heading alignment');for(const row of document.querySelectorAll('.browser-row')){const icon=row.querySelector('.browser-symbol').getBoundingClientRect(),copy=row.querySelector('.browser-file>div').getBoundingClientRect(),actions=row.querySelector('.browser-actions').getBoundingClientRect();assert(Math.abs(icon.y+icon.height/2-copy.y-copy.height/2)<2,'file icon center');assert(copy.right<=actions.left+1,'file and actions overlap');for(const action of row.querySelectorAll('.browser-actions>*'))assert(action.getBoundingClientRect().height>=44,'touch target');}assert(cspErrors.length===0&&consoleErrors.length===0,'browser/CSP errors');`)
					if book == "archive" {
						b.Run(`assert(!document.querySelector('[data-remove]'),'read-only deletion unavailable');assert(el('.readonly-note').textContent.includes('read-only'),'read-only explanation');`)
					}
					if book == "ideas" {
						b.Run(`assert(visible(el('#attachment-empty')),'empty notebook');el('[data-category=orphaned]').click();assert(el('#empty-title').textContent==='No orphaned attachments','empty orphan category');`)
					}
					if (width == 1440 || width == 390) && book != "projects" {
						shot(b, prefix, "attachment-browser-"+book, width)
					}
					if book != "personal" {
						continue
					}
					b.Run(`el('[data-category=orphaned]').focus();`)
					for _, event := range []string{"keyDown", "keyUp"} {
						b.Call("Input.dispatchKeyEvent", map[string]any{"type": event, "key": "Enter", "code": "Enter", "windowsVirtualKeyCode": 13, "text": "\r"})
					}
					b.Run(`assert([...document.querySelectorAll('.browser-row')].filter(visible).length===2,'keyboard orphan filter');assert(el('[data-category=orphaned]').getAttribute('aria-pressed')==='true','pressed state');assert(new URL(el('[data-theme-link]').href).searchParams.get('category')==='orphaned','theme preserves category');el('#attachment-search').value='secret-search';el('#attachment-search').dispatchEvent(new Event('input',{bubbles:true}));assert(visible(el('#attachment-empty')),'empty search');el('#clear-filters').click();assert(document.activeElement===el('#attachment-search'),'search focus');el('#attachment-search').value='old-server.md';el('#attachment-search').dispatchEvent(new Event('input',{bubbles:true}));assert([...document.querySelectorAll('.browser-row')].filter(visible).length===1,'parent path search');el('#attachment-search').value='';el('#attachment-search').dispatchEvent(new Event('input',{bubbles:true}));`)
					if width == 1440 || width == 390 {
						shot(b, prefix, "attachment-browser-orphaned", width)
					}
					b.Run(`el('[data-remove]').click();assert(el('#delete-attachment').open,'confirmation');assert(document.activeElement===el('#cancel-delete'),'safe initial focus');`)
					if width == 1440 || width == 390 {
						shot(b, prefix, "attachment-browser-delete", width)
					}
					b.Escape()
					b.Run(`assert(!el('#delete-attachment').open,'Escape cancels');assert(document.activeElement.matches('[data-remove]'),'return focus');assert(el('[data-orphans]').textContent==='2','cancel keeps file');`)
					for _, outcome := range []string{"changed", "restored", "failed"} {
						b.Run(`el('#delete-outcome').value=` + browser.Quote(outcome) + `;el('[data-remove]').click();el('#confirm-delete').click();await wait(()=>el('#delete-feedback').textContent.includes('` + map[string]string{"changed": "file changed", "restored": "parent note exists", "failed": "Storage is unavailable"}[outcome] + `'));assert(el('[data-orphans]').textContent==='2','failure retains attachment');el('#cancel-delete').click();`)
					}
					b.Run(`el('#delete-outcome').value='success';el('[data-remove]').click();el('#confirm-delete').click();await wait(()=>!el('#delete-attachment').open);assert(el('[data-orphans]').textContent==='1'&&el('[data-total]').textContent==='4','delete updates counts');assert(el('#browser-feedback').textContent.includes('No storage was changed'),'honest receipt');el('[data-remove]').click();el('#confirm-delete').click();await wait(()=>!el('#delete-attachment').open);assert(visible(el('#attachment-empty')),'last orphan removed');assert(cspErrors.length===0&&consoleErrors.length===0,'interaction browser/CSP errors');`)
				}
			}
			b.Navigate(url + "?notebook=archive&category=orphaned")
			b.Run(`await wait(()=>document.body.dataset.ready==='true');window.themeURL=el('[data-theme-link]').href;assert(new URL(themeURL).searchParams.get('notebook')==='archive','theme notebook');`)
			var themeURL string
			check(json.Unmarshal(b.Eval(`themeURL`), &themeURL))
			b.Navigate(themeURL)
			b.Run(`await wait(()=>document.body.dataset.ready==='true');assert(el('#attachment-workspace').dataset.book==='archive'&&el('[data-category=orphaned]').getAttribute('aria-pressed')==='true','theme roundtrip');`)
			b.Navigate(url)
			b.Run(`await wait(()=>document.body.dataset.ready==='true');const file=await fetch(el('a[download]').href);assert(file.ok&&(await file.text()).includes('Recovery'),'sample download');el('[data-remove]').click();`)
			failReceipt.Store(true)
			b.Run(`el('#confirm-delete').click();await wait(()=>el('#delete-feedback').textContent.includes('Could not delete'));assert(el('[data-orphans]').textContent==='2','HTTP failure keeps file');`)
			failReceipt.Store(false)
			b.Run(`consoleErrors=[];el('#confirm-delete').click();await wait(()=>!el('#delete-attachment').open);assert(el('[data-orphans]').textContent==='1','HTTP retry');assert(consoleErrors.length===0&&cspErrors.length===0,'final errors');`)
			b.AssertNoErrors()
			fmt.Println("PASS", theme, "16 notebook layouts, search, categories, confirmation, failures/retry, themes, focus and alignment")
		}()
	}
	mu.Lock()
	defer mu.Unlock()
	if len(bad) > 0 {
		panic(strings.Join(bad, "\n"))
	}
	fmt.Printf("PASS %d local GETs; no uploaded files or submitted search values\n", requests)
}
func shot(b *browser.Browser, prefix, name string, width int) {
	b.Run(`await frame();await Promise.all(document.getAnimations().map(animation=>animation.finished.catch(()=>{})));`)
	params := map[string]any{"format": "png", "captureBeyondViewport": false}
	if !strings.HasSuffix(name, "-delete") {
		var layout struct {
			Size struct{ Height float64 } `json:"cssContentSize"`
		}
		check(json.Unmarshal(b.Call("Page.getLayoutMetrics", nil), &layout))
		params["captureBeyondViewport"] = true
		params["clip"] = map[string]any{"x": 0, "y": 0, "width": width, "height": layout.Size.Height, "scale": 1}
	}
	var result struct {
		Data string `json:"data"`
	}
	check(json.Unmarshal(b.Call("Page.captureScreenshot", params), &result))
	data, err := base64.StdEncoding.DecodeString(result.Data)
	check(err)
	suffix := "desktop"
	if width < 760 {
		suffix = "mobile"
	}
	check(os.WriteFile(filepath.Join(browser.Root(), "docs/mockups", prefix, name+"-"+suffix+".png"), data, 0644))
}
