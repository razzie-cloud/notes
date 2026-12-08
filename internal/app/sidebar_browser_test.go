package app

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/razzie-cloud/notes/internal/config"
	"github.com/razzie-cloud/notes/internal/store"
	"github.com/razzie-cloud/notes/tests/browser"
)

func TestNotebookSidebarBrowser(t *testing.T) {
	if os.Getenv("NOTES_BROWSER_TEST") != "1" {
		t.Skip("set NOTES_BROWSER_TEST=1 and CHROMIUM_EXECUTABLE_PATH for local browser regression")
	}
	a, err := New(config.Config{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	books := []store.Notebook{{ID: "personal", Name: "Personal"}, {ID: "projects", Name: "Projects"}, {ID: "archive", Name: "Team archive", ConnectionReadOnly: true}, {ID: "ideas", Name: "Weekend ideas"}, {ID: "diagrams", Name: "Diagrams", Kind: "diagrams"}}
	b := browser.Start(func(r browser.Request) browser.Response {
		if strings.HasPrefix(r.URL, "chrome-extension://") {
			return browser.Response{Status: 204}
		}
		u, err := url.Parse(r.URL)
		if err != nil {
			panic(err)
		}
		if strings.HasPrefix(u.Path, "/static/") {
			return browser.Static(u.Path)
		}
		book := books[0]
		for _, candidate := range books {
			if u.Query().Get("notebook") == candidate.ID {
				book = candidate
			}
		}
		v := View{LandingOrigin: "https://cloud.example.test", AccountURL: "https://auth.example.test/", User: "razzie", Admin: true, Notebook: book, Notebooks: books, Writable: !book.ConnectionReadOnly, Diagrams: book.IsDiagramBook(), DiagramNotebook: book.ID, Tag: u.Query().Get("tag"), Notes: []Note{{Title: "Home server field notes", Key: "server.md", Excerpt: "Storage layout, backups, and a recovery checklist.", Tags: []string{"homelab"}}}, Total: 1, Tags: []TagCount{{Name: book.ID + "-tag", Count: 1}, {Name: "homelab", Count: 1}, {Name: "a & b", Count: 1}}}
		if book.ID == "ideas" {
			v.Notes = nil
			v.Tags = nil
			v.Total = 0
		}
		var out bytes.Buffer
		if err := a.templates.ExecuteTemplate(&out, "page", v); err != nil {
			panic(err)
		}
		return browser.Response{Type: "text/html", Body: out.Bytes(), Headers: map[string]string{"Cache-Control": "no-store", "Content-Security-Policy": "default-src 'none'; style-src 'self'; img-src 'self'; script-src 'self'; connect-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'"}}
	})
	defer b.Close()
	b.Call("Page.addScriptToEvaluateOnNewDocument", map[string]any{"source": `window.cspErrors=[];addEventListener('securitypolicyviolation',e=>cspErrors.push(e.violatedDirective));`})
	cases := 0
	for _, theme := range []string{"light", "dark"} {
		b.Call("Emulation.setEmulatedMedia", map[string]any{"features": []map[string]string{{"name": "prefers-color-scheme", "value": theme}}})
		for _, width := range []int{320, 390, 768, 1440, 1920} {
			b.Viewport(width, 1000)
			b.Navigate("https://notes.example.test/?notebook=personal")
			b.Run(`const header=el('.topbar').getBoundingClientRect(),layout=el('#app-layout').getBoundingClientRect();assert(Math.abs(header.left-layout.left)<2&&Math.abs(header.right-layout.right)<2,'header must span the application frame');`)
			b.Run(`window.shell=document.querySelector('header');assert(!document.querySelector('.notebook-picker'),'old dropdown');assert([...document.querySelectorAll('[aria-label=Notebooks] a')].every(visible),'notebooks hidden');assert(visible(el('.account-link'))&&visible(el('.identity .badge')),'account header hidden');assert(el('.brand-mark').naturalWidth===256,'logo asset');`)
			for _, id := range []string{"projects", "archive", "ideas", "personal"} {
				b.Run(`el('[aria-label=Notebooks] a[href="/?notebook=` + id + `"]').click();await wait(()=>el('#main').dataset.notebook==='` + id + `'&&el('[aria-label=Notebooks] [aria-current=true]').getAttribute('href')==='/?notebook=` + id + `');await frame();assert(shell===document.querySelector('header'),'header reloaded');assert(document.documentElement.scrollWidth<=document.documentElement.clientWidth,'page overflow');assert(document.querySelectorAll('h1').length===1,'one heading');assert(el('.service-name').getAttribute('href')==='/','service opens default');assert(document.querySelectorAll('[aria-label=Notebooks] [aria-current=true]').length===1,'selection');assert(visible(el('.tag-browser summary')),'tag browser visible');const head=el('.notebooks-heading h2').getBoundingClientRect(),plus=el('.notebooks-heading .sidebar-add svg').getBoundingClientRect();assert(!document.querySelector('.notebooks-heading .nav-count'),'book counts removed');assert(Math.abs(head.y+head.height/2-plus.y-plus.height/2)<2,'heading plus alignment');for(const link of document.querySelectorAll('[aria-label=Notebooks] a')){const icon=link.querySelector('svg').getBoundingClientRect(),name=link.querySelector('.notebook-name').getBoundingClientRect();assert(Math.abs(icon.y+icon.height/2-name.y-name.height/2)<2,'notebook icon alignment');}assert(cspErrors.length===0,'CSP errors');`)
				if id == "archive" {
					b.Run(`assert(el('.policy-note').textContent.includes('read-only'),'read-only guidance');assert(el('[href="/?notebook=archive"] .notebook-lock'),'connection policy lock');assert(!document.querySelector('.page-heading .create-action'),'read-only new note');`)
				}
				if id == "ideas" {
					b.Run(`assert(el('.empty-state').textContent.includes('first idea'),'empty state');assert(el('.context-tags').textContent.includes('Your tags'),'empty tags');`)
				}
				cases++
			}
			if width >= 320 {
				b.Run(`el('.context-tags a').click();await wait(()=>location.search.includes('tag=personal-tag'));assert(el('.context-tags [aria-current=page] .tag-name').textContent==='personal-tag','selected hashtag');assert(el('.context-tags [aria-current=page] .nav-count').textContent==='1','tag count');assert(el('.library-tools [name=tag]').value==='personal-tag','tag filter');el('.current-library').click();await wait(()=>!location.search.includes('tag='));`)
			}
			b.Run(`const summary=el('.tag-browser summary'),summaryBox=summary.getBoundingClientRect(),chevron=el('.tag-chevron').getBoundingClientRect();assert(chevron.width===14&&Math.abs(chevron.top+chevron.height/2-summaryBox.top-summaryBox.height/2)<2,'tag chevron alignment');summary.click();await frame();assert(!el('.tag-browser').open,'tag list collapses');summary.click();await frame();assert(el('.tag-browser').open&&visible(el('.context-tags')),'tag list expands');for(const row of document.querySelectorAll('.context-tags a')){const name=row.querySelector('.tag-name').getBoundingClientRect(),count=row.querySelector('.nav-count').getBoundingClientRect();assert(Math.abs(name.top+name.height/2-count.top-count.height/2)<2,'tag count alignment');}const special=[...document.querySelectorAll('.context-tags a')].find(a=>a.querySelector('.tag-name').textContent==='a & b');special.click();await wait(()=>new URL(location.href).searchParams.get('tag')==='a & b');assert(el('.context-tags [aria-current=page] .tag-name').textContent==='a & b','special tag scope');el('.current-library').click();await wait(()=>!location.search.includes('tag='));`)
			if width == 390 || width == 1440 {
				b.Run(`await new Promise(r=>setTimeout(r,250));`)
				var shot struct {
					Data string `json:"data"`
				}
				if err := json.Unmarshal(b.Call("Page.captureScreenshot", map[string]any{"format": "png", "captureBeyondViewport": false}), &shot); err != nil {
					t.Fatal(err)
				}
				image, err := base64.StdEncoding.DecodeString(shot.Data)
				if err != nil {
					t.Fatal(err)
				}
				name := "desktop"
				if width == 390 {
					name = "mobile"
				}
				if err := os.WriteFile("/tmp/notes-sidebar-"+theme+"-"+name+".png", image, 0600); err != nil {
					t.Fatal(err)
				}
			}
			b.Run(`el('[aria-label="Diagram books"] a').click();await wait(()=>location.pathname==='/diagrams'&&el('#main').dataset.notebook==='diagrams');assert(visible(el('.tag-browser summary')),'diagram tag browser');assert(!document.querySelector('[data-current-notebook]'),'diagram sidebar has no note subpages');el('.context-tags a').click();await wait(()=>location.pathname==='/diagrams'&&new URL(location.href).searchParams.get('tag')==='diagrams-tag');assert(el('.context-tags [aria-current=page] .tag-name').textContent==='diagrams-tag','diagram selected tag');assert(el('.diagram-filters [name=tag]').value==='diagrams-tag','diagram search retains tag');assert(shell===document.querySelector('header'),'diagram tags preserve shell');assert(document.documentElement.scrollWidth<=document.documentElement.clientWidth,'diagram tag overflow');`)
			if width == 390 || width == 1440 {
				var shot struct{ Data string }
				if err := json.Unmarshal(b.Call("Page.captureScreenshot", map[string]any{"format": "png"}), &shot); err != nil {
					t.Fatal(err)
				}
				raw, err := base64.StdEncoding.DecodeString(shot.Data)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile("/tmp/diagram-tags-"+theme+"-"+strconv.Itoa(width)+".png", raw, 0600); err != nil {
					t.Fatal(err)
				}
			}
			b.Run(`const name=el('.notebook-name'),previous=name.textContent;name.textContent='VeryLongNotebookName'.repeat(8);assert(document.documentElement.scrollWidth<=document.documentElement.clientWidth,'long notebook overflow');name.textContent=previous;`)
		}
	}
	b.AssertNoErrors()
	t.Logf("Sidebar acceptance: %d notebook/theme/width cases; expandable tag rows, selected state, policy, empty states and alignment", cases)
}
