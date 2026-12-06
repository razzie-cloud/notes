//go:build ignore

// Run from notes/: CHROMIUM_EXECUTABLE_PATH=/usr/bin/brave go run tests/notebook-cards-mockup.go
package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/razzie-cloud/notes/tests/browser"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

func check(e error) {
	if e != nil {
		panic(e)
	}
}
func main() { browser.Main(run) }
func run() {
	server := httptest.NewServer(http.FileServer(http.Dir(filepath.Dir(browser.Root()))))
	defer server.Close()
	var mu sync.Mutex
	var bad []string
	b := browser.Start(func(r browser.Request) browser.Response {
		if strings.HasPrefix(r.URL, "chrome-extension://") {
			return browser.Response{Status: 204}
		}
		if !strings.HasPrefix(r.URL, server.URL+"/") || r.Method != "GET" || r.PostData != "" {
			mu.Lock()
			bad = append(bad, r.Method+" "+r.URL)
			mu.Unlock()
			return browser.Response{Status: 403}
		}
		res, e := server.Client().Get(r.URL)
		check(e)
		defer res.Body.Close()
		data, e := io.ReadAll(res.Body)
		check(e)
		if res.StatusCode != 200 {
			mu.Lock()
			bad = append(bad, r.URL)
			mu.Unlock()
		}
		return browser.Response{Status: res.StatusCode, Type: res.Header.Get("Content-Type"), Body: data}
	})
	defer b.Close()
	b.Call("Page.addScriptToEvaluateOnNewDocument", map[string]any{"source": `window.cspErrors=[];addEventListener('securitypolicyviolation',e=>cspErrors.push(e.violatedDirective));`})
	for _, prefix := range []string{"", "dark/"} {
		for _, width := range []int{320, 390, 768, 1440} {
			b.Viewport(width, 1000)
			b.Navigate(server.URL + "/notes/docs/mockups/" + prefix + "notebook-cards.html")
			b.Run(`await frame();assert(document.querySelectorAll('h1').length===1,'one heading');assert(document.documentElement.scrollWidth<=innerWidth,'no page overflow');assert([...document.images].every(i=>i.complete&&i.naturalWidth),'images loaded');assert(visible(el('.account-link'))&&visible(el('#attachments-nav')),'mobile shell');assert(!document.body.textContent.includes('Find a thread')&&!document.body.textContent.includes('Make room for an idea'),'panels removed');for(const card of document.querySelectorAll('.paper-card')){const r=card.getBoundingClientRect();assert(Math.abs(r.height/r.width-Math.SQRT2)<.02,'portrait paper ratio');const p=card.querySelector('.paper-preview');assert(p.classList.contains('is-overflowing')===(p.scrollHeight>p.clientHeight+1),'conditional fade');}assert(el('.paper-preview').classList.contains('is-overflowing'),'long note fades');assert(![...document.querySelectorAll('.paper-preview')].at(-1).classList.contains('is-overflowing'),'short note visible');assert(cspErrors.length===0,'CSP');`)
			if width == 1440 || width == 390 {
				shot(b, prefix, width)
			}
			b.Run(`const card=el('[data-rank="2"]'),pinButton=card.querySelector('button');pinButton.click();assert(pinButton.getAttribute('aria-pressed')==='true','pin');assert([...el('.paper-grid').children].slice(0,3).every(c=>c.dataset.pinned==='true'),'pins first');assert(document.activeElement===pinButton,'focus retained');assert(getComputedStyle(card).outlineStyle==='solid','focus outline');pinButton.click();assert(pinButton.getAttribute('aria-pressed')==='false','unpin');assert([...el('.paper-grid').children][2]===card,'recent order');el('#search').value='secret-search-no-match';el('#card-search').requestSubmit();assert(!el('#no-results').hidden&&el('#result-count').textContent==='0','empty search');el('#search').value='storage';el('#card-search').requestSubmit();assert([...el('.paper-grid').children].filter(c=>!c.hidden).length===1,'search');el('#search').value='';el('#card-search').requestSubmit();assert(el('#result-count').textContent==='6','reset');const tag=el('.paper-bottom .tag');tag.scrollIntoView();const tr=tag.getBoundingClientRect();assert(document.elementFromPoint(tr.x+tr.width/2,tr.y+tr.height/2).closest('a')===tag,'tag independent');const link=el('.paper-link'),preview=el('.paper-preview');preview.scrollIntoView();const pr=preview.getBoundingClientRect();assert(document.elementFromPoint(pr.x+pr.width/2,pr.y+pr.height/2).closest('a')===link,'whole card');link.focus();assert(getComputedStyle(link.closest('.paper-card')).outlineStyle==='solid','keyboard outline');assert(cspErrors.length===0,'interaction CSP');`)
		}
		b.Navigate(server.URL + "/notes/docs/mockups/" + prefix + "notebook-cards.html")
		var themeURL string
		check(json.Unmarshal(b.Eval(`document.querySelector('[data-theme-link]').href`), &themeURL))
		b.Navigate(themeURL)
		b.Run(`assert(document.documentElement.dataset.theme===` + browser.Quote(map[string]string{"": "dark", "dark/": "light"}[prefix]) + `,'theme');assert(document.querySelectorAll('.paper-card').length===6,'same screen');`)
	}
	b.AssertNoErrors()
	mu.Lock()
	defer mu.Unlock()
	if len(bad) > 0 {
		panic(strings.Join(bad, "\n"))
	}
	fmt.Println("PASS: eight light/dark layouts, ratios, fades, pins, search, focus, whole cards, tags, themes; local GETs only")
}
func shot(b *browser.Browser, prefix string, width int) {
	var layout struct {
		Size struct{ Height float64 } `json:"cssContentSize"`
	}
	check(json.Unmarshal(b.Call("Page.getLayoutMetrics", nil), &layout))
	var r struct{ Data string }
	check(json.Unmarshal(b.Call("Page.captureScreenshot", map[string]any{"format": "png", "captureBeyondViewport": true, "clip": map[string]any{"x": 0, "y": 0, "width": width, "height": layout.Size.Height, "scale": 1}}), &r))
	data, e := base64.StdEncoding.DecodeString(r.Data)
	check(e)
	suffix := "desktop"
	if width < 760 {
		suffix = "mobile"
	}
	check(os.WriteFile(filepath.Join(browser.Root(), "docs/mockups", prefix, "notebook-cards-"+suffix+".png"), data, 0644))
}
