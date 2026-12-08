package app

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/razzie-cloud/notes/internal/store"
	"github.com/razzie-cloud/notes/internal/testutil"
	"github.com/razzie-cloud/notes/tests/browser"
)

func TestDiagramsBrowser(t *testing.T) {
	if os.Getenv("NOTES_BROWSER_TEST") != "1" {
		t.Skip("set NOTES_BROWSER_TEST=1 and CHROMIUM_EXECUTABLE_PATH")
	}
	ctx := context.Background()
	a, books := defaultNotebookFixture(t)
	fixture, cfg := testutil.ObjectStore(t)
	_, primary := testutil.AttachBook(t, a.Engine.Pool, fixture, cfg, testutil.Owner, "diagram-book", false, "", "diagrams")
	_, secondary := testutil.AttachBook(t, a.Engine.Pool, fixture, cfg, testutil.Owner, "diagram-book-two", false, "", "diagrams")
	cfg.PrivateEndpoints += "," + a.Engine.Registry.Config.PrivateEndpoints
	a.Engine.Registry.Config = cfg
	primary.Name = "Engineering"
	secondary.Name = "Infrastructure"
	for _, book := range []*store.Notebook{&primary, &secondary} {
		if err := a.Repo.SaveNotebook(ctx, book, store.Secrets{}); err != nil {
			t.Fatal(err)
		}
	}
	notesBook := books[0]
	books = []store.Notebook{primary, secondary}
	engine, err := a.Engine.Bind(ctx, testutil.Owner, books[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range diagramTypes {
		raw, err := composeDiagram("", kind.Source, kind.Name+" example", "engineering", kind.ID)
		if err != nil {
			t.Fatal(err)
		}
		key := testutil.Owner + "/diagrams/" + kind.ID + ".md"
		if _, err = engine.Storage.Put(ctx, key, []byte(raw), "*", "text/markdown"); err != nil {
			t.Fatal(err)
		}
		if err = engine.Index(ctx, key); err != nil {
			t.Fatal(err)
		}
	}
	mux := http.NewServeMux()
	server := httptest.NewServer(mux)
	defer server.Close()
	a.Config.Origin = server.URL
	handler := a.Handler()
	var nextSave atomic.Int32
	mux.Handle("/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Set("X-Auth-Request-User", testutil.Owner)
		r.Header.Set("X-Auth-Request-Name", "razzie")
		if r.URL.Path == "/diagrams/save" {
			if status := nextSave.Swap(0); status != 0 {
				http.Error(w, "Fixture save failure", int(status))
				return
			}
		}
		handler.ServeHTTP(w, r)
	}))
	for _, theme := range []string{"light", "dark"} {
		func() {
			b := browser.Start(nil)
			defer b.Close()
			b.Call("Page.addScriptToEvaluateOnNewDocument", map[string]any{"source": `window.cspErrors=[];addEventListener('securitypolicyviolation',e=>cspErrors.push(e.violatedDirective));`})
			b.Call("Emulation.setEmulatedMedia", map[string]any{"features": []map[string]string{{"name": "prefers-color-scheme", "value": theme}}})
			for _, width := range []int{320, 390, 768, 1440} {
				b.Viewport(width, 1000)
				b.Navigate(server.URL + "/?notebook=" + notesBook.ID)
				b.Run(`window.shell=el('header');el('.diagram-book-list nav a').click();await wait(()=>location.pathname==='/diagrams'&&document.querySelectorAll('.diagram-card').length===10);await wait(()=>[...document.querySelectorAll('.diagram-thumbnail img')].every(i=>!i.hidden&&i.complete&&i.naturalWidth));assert(el('header')===shell,'stable header');assert(document.documentElement.scrollWidth<=innerWidth,'library overflow');assert(document.querySelectorAll('h1').length===1,'one heading');assert(visible(el('.diagram-book-list'))&&visible(el('.account-link')),'mobile navigation/identity');for(const card of document.querySelectorAll('.diagram-card')){const r=card.getBoundingClientRect();assert(r.width>r.height,'landscape cards');}assert(!document.querySelector('.notebook-context'),'no note attachment controls');assert(cspErrors.length===0,'library CSP');`)
				b.Run(`const layout=el('#app-layout'),url=location.href,length=history.length;for(const [selector,kind,label]of [['.notebook-list:not(.diagram-book-list) .sidebar-add','notes','Add notebook'],['.diagram-book-list .sidebar-add','diagrams','Add diagram book']]){const plus=el(selector);plus.focus();plus.click();await wait(()=>el('#notebook-dialog').open&&!document.querySelector('#notebook-dialog .htmx-settling'));await frame();assert(el('#notebook-dialog-title').textContent===label&&el('#notebook-dialog [name=kind]').value===kind,'sidebar opens correct book dialog');assert(document.activeElement===el('#notebook-name'),'dialog name focus');assert(document.documentElement.scrollWidth<=innerWidth,'sidebar dialog overflow');el('[data-close-notebook]').click();await frame();assert(!el('#notebook-dialog').open&&document.activeElement===plus,'close returns sidebar focus');assert(el('#app-layout')===layout&&location.href===url&&history.length===length,'dialog preserves page and history');}`)
				if width == 390 || width == 1440 {
					diagramShot(t, b, theme, "library", width)
				}
				b.Run(`el('.diagram-card .tile-link').focus();assert(getComputedStyle(el('.diagram-card')).outlineStyle==='solid','keyboard gold outline');el('.diagram-card .tile-link[href*="key=flowchart.md"]').click();await wait(()=>location.pathname==='/diagrams/edit'&&!!document.querySelector('#diagram-source'));await wait(()=>!el('#diagram-canvas img').hidden&&el('#diagram-canvas img').naturalWidth>0);assert(document.documentElement.scrollWidth<=innerWidth,'editor overflow');assert(!document.querySelector('#editor-attachments'),'no attachments');assert(!document.body.textContent.toLowerCase().includes('checkpoint'),'no checkpoints');assert(cspErrors.length===0,'editor CSP');if(innerWidth>1200){const left=el('.source-panel .studio-toolbar').getBoundingClientRect(),right=el('.preview-panel .studio-toolbar').getBoundingClientRect(),code=el('.code-field').getBoundingClientRect(),canvas=el('#diagram-canvas').getBoundingClientRect(),tools=el('.source-tools').getBoundingClientRect(),status=el('#diagram-preview-status').getBoundingClientRect();for(const [a,b]of [[left.top,right.top],[left.bottom,right.bottom],[code.top,canvas.top],[code.bottom,canvas.bottom],[tools.top,status.top],[tools.bottom,status.bottom]])assert(Math.abs(a-b)<1.1,'aligned pane boundary');el('.syntax-help').open=true;await frame();assert(Math.abs(el('.source-tools').getBoundingClientRect().bottom-el('#diagram-preview-status').getBoundingClientRect().bottom)<1.1,'expanded help alignment');el('.syntax-help').open=false;}`)
				b.Run(`const centers=[...document.querySelectorAll('.zoom-controls button,.zoom-controls output')].map(control=>{const range=document.createRange();range.selectNodeContents(control);const rect=range.getBoundingClientRect();return rect.top+rect.height/2;});assert(Math.max(...centers)-Math.min(...centers)<1,'zoom text aligned');`)
				if width == 390 || width == 1440 {
					diagramShot(t, b, theme, "editor", width)
				}
				b.Run(`window.editor=el('#editor');const source=el('#diagram-source'),before=source.value;source.value+='\n%% Keep sidebar draft';source.dispatchEvent(new Event('input',{bubbles:true}));const draft=source.value;el('.diagram-book-list .sidebar-add').click();await wait(()=>el('#notebook-dialog').open);el('[data-close-notebook]').click();assert(source.value===draft&&el('#editor')===editor,'sidebar dialog retains editor draft');source.focus();source.setSelectionRange(source.value.length,source.value.length);el('#diagram-suggestions button').click();assert(source.value!==before&&el('#draft-status').textContent.includes('Unsaved'),'assisted edit');el('#editor').requestSubmit();await wait(()=>el('#save-feedback').textContent.includes('Diagram saved'));assert(editor===el('#editor'),'save retains DOM');assert(!el('#save-note').disabled,'save enabled again');`)
			}

			b.Navigate(server.URL + "/diagrams/edit?notebook=" + books[0].ID + "&key=flowchart.md")
			b.Run(`el('#diagram-source').value+='\n%% Save retry draft';el('#diagram-source').dispatchEvent(new Event('input',{bubbles:true}));window.retryDraft=el('#diagram-source').value;window.retryETag=el('#editor').elements.etag.value;`)
			for _, status := range []int32{503, 412, 401, 403} {
				nextSave.Store(status)
				b.Run(`el('#editor').requestSubmit();await wait(()=>!el('#save-note').disabled&&!!el('#save-feedback .warning'));assert(el('#diagram-source').value===retryDraft&&el('#editor').elements.etag.value===retryETag,'failed save keeps draft and validator');`)
			}
			b.Run(`el('#editor').requestSubmit();await wait(()=>!el('#save-note').disabled&&el('#save-feedback').textContent.includes('Diagram saved'));`)
			b.Navigate(server.URL + "/diagrams/edit?notebook=" + books[0].ID + "&key=flowchart.md")
			b.Run(`await wait(()=>!el('#diagram-canvas img').hidden);window.initialSource=el('#diagram-source').value;window.lastImage=el('#diagram-canvas img').src;el('#diagram-source').value='flowchart LR\n A[';el('#diagram-source').dispatchEvent(new Event('input',{bubbles:true}));await wait(()=>el('#diagram-preview-status').classList.contains('diagram-error'));assert(el('#diagram-canvas img').src===lastImage,'last valid preview retained');el('#editor').requestSubmit();await wait(()=>el('#save-feedback').textContent.includes('Diagram saved'));assert(el('#diagram-source').value==='flowchart LR\n A[','unfinished source saved');el('#diagram-export').click();assert(el('#diagram-export-dialog').open,'export dialog');el('[data-diagram-export=svg]').click();assert(el('#diagram-export-status').textContent.includes('valid preview'),'stale SVG blocked');el('[data-diagram-close]').click();el('#diagram-source').value=initialSource;el('#diagram-source').dispatchEvent(new Event('input',{bubbles:true}));await wait(()=>el('#diagram-preview-status').textContent==='Live preview');el('#editor').requestSubmit();await wait(()=>!el('#save-note').disabled&&el('#save-feedback').textContent.includes('Diagram saved'));window.confirm=()=>false;el('#diagram-source').value+='\n%% Draft';el('#diagram-source').dispatchEvent(new Event('input',{bubbles:true}));el('.diagram-book-list nav a').click();await frame();assert(location.pathname==='/diagrams/edit','cancel navigation preserves editor');assert(el('#diagram-source').value.endsWith('%% Draft'),'draft retained');window.confirm=()=>true;el('.diagram-book-list nav a').click();await wait(()=>location.pathname==='/diagrams');history.back();await wait(()=>location.pathname==='/diagrams/edit'&&!!document.querySelector('#diagram-source'));assert(!el('#diagram-source').value.endsWith('%% Draft'),'history reads fresh source');assert(cspErrors.length===0,'interaction CSP');`)

			b.Navigate(server.URL + "/diagrams/edit?notebook=" + books[0].ID)
			b.Run(`
const source=el('#diagram-source'),type=el('#diagram-type');
const templates=el('#diagram-starters').content;
const starter=kind=>templates.querySelector('[data-type="'+kind+'"]').dataset.source;
const select=kind=>{type.value=kind;type.dispatchEvent(new Event('change',{bubbles:true}));};
el('#note-title').value='Starter draft';el('#note-title').dispatchEvent(new Event('input',{bubbles:true}));
for(const kind of [...type.options].map(o=>o.value).concat('flowchart')) {
  select(kind);assert(source.value===starter(kind),'untouched source follows type '+kind);
  assert(el('#diagram-line-numbers').textContent.split('\n').length===source.value.split('\n').length,'updated line numbers');
}
source.value+='\n%% Keep my changes';source.dispatchEvent(new Event('input',{bubbles:true}));
const draft=source.value;select('sequence');assert(source.value===draft,'type preserves edited source');
source.value=starter('flowchart');source.dispatchEvent(new Event('input',{bubbles:true}));
select('class');assert(source.value===starter('flowchart'),'editing back to template still preserves source');
source.value='';source.dispatchEvent(new Event('input',{bubbles:true}));
select('er');assert(source.value==='','cleared source is an edit');
el('.syntax-help').open=true;el('#diagram-starter').click();
assert(source.value===starter('er'),'starter button inserts selected template');
select('state');assert(source.value===starter('state'),'explicit starter restores type switching');
source.focus();source.setSelectionRange(source.value.length,source.value.length);el('#diagram-suggestions button').click();
const assisted=source.value;select('sequence');assert(source.value===assisted,'suggestions count as source edits');
window.confirm=()=>false;el('#diagram-starter').click();assert(source.value===assisted,'cancel replacement preserves source');
window.confirm=()=>true;el('#diagram-starter').click();assert(source.value===starter('sequence'),'confirmed starter replaces source');
select('flowchart');assert(source.value===starter('flowchart'),'switch after replacement');
await wait(()=>el('#diagram-preview-status').textContent==='Live preview');
assert(!el('#diagram-canvas img').hidden,'replacement preview renders');
`)
			b.Run(`el('#note-title').value='New exported diagram';el('#note-title').dispatchEvent(new Event('input',{bubbles:true}));el('#diagram-notebook').value=` + browser.Quote(books[1].ID) + `;el('#diagram-notebook').dispatchEvent(new Event('change',{bubbles:true}));el('#editor').requestSubmit();await wait(()=>el('#save-feedback').textContent.includes('Diagram saved'));assert(location.search.includes(` + browser.Quote(books[1].ID) + `),'new diagram saves in selected notebook');assert(el('#diagram-notebook').disabled,'saved notebook stays fixed');await wait(()=>el('#diagram-preview-status').textContent==='Live preview');`)
			b.Run(`const source=el('#diagram-source'),type=el('#diagram-type'),saved=source.value;type.value='sequence';type.dispatchEvent(new Event('change',{bubbles:true}));assert(source.value===saved,'saved source preserved even without typing');type.value='flowchart';type.dispatchEvent(new Event('change',{bubbles:true}));el('#editor').requestSubmit();await wait(()=>!el('#save-note').disabled&&el('#save-feedback').textContent.includes('Diagram saved'));`)
			downloadDir := t.TempDir()
			b.Call("Browser.setDownloadBehavior", map[string]any{"behavior": "allow", "downloadPath": downloadDir})
			b.Run(`el('#diagram-export').click();el('[data-diagram-export=mmd]').click();el('[data-diagram-export=svg]').click();el('[data-diagram-close]').click();`)
			// CDP returns before the download completes; wait on file existence via
			// the browser's download status before reading the actual artifact.
			for _, extension := range []string{"mmd", "svg"} {
				path := filepath.Join(downloadDir, "New-exported-diagram."+extension)
				deadline := time.Now().Add(5 * time.Second)
				var data []byte
				for time.Now().Before(deadline) {
					data, err = os.ReadFile(path)
					if err == nil {
						break
					}
					time.Sleep(20 * time.Millisecond)
				}
				if err != nil {
					t.Fatal(err)
				}
				if extension == "mmd" && string(data) != diagramTypes[0].Source {
					t.Fatal("wrong source export")
				}
				if extension == "svg" && (!bytes.Contains(data, []byte("<svg")) || bytes.Contains(data, []byte("<script"))) {
					t.Fatal("wrong SVG export")
				}
			}

			for _, kind := range diagramTypes {
				if !strings.HasPrefix(kind.ID, "c4-") {
					continue
				}
				b.Navigate(server.URL + "/diagrams/edit?notebook=" + books[0].ID)
				b.Run(`const type=el('#diagram-type');type.value=` + browser.Quote(kind.ID) + `;type.dispatchEvent(new Event('change',{bubbles:true}));await wait(()=>el('#diagram-preview-status').textContent==='Live preview');assert(el('#diagram-source').value===` + browser.Quote(kind.Source) + `,'C4 starter');assert([...document.querySelectorAll('#diagram-suggestions button')].some(b=>b.textContent===` + browser.Quote(map[string]string{"c4-context": "user", "c4-container": "web", "c4-component": "api", "c4-dynamic": "web", "c4-deployment": "api"}[kind.ID]) + `),'C4 alias suggestions');el('.syntax-help').open=true;window.confirm=()=>true;for(let i=0;i<document.querySelectorAll('#diagram-suggestions button[title]').length;i++){const source=el('#diagram-source');source.setSelectionRange(source.value.length,source.value.length);el('#diagram-suggestions').querySelectorAll('button[title]')[i].click();await wait(()=>el('#diagram-preview-status').textContent==='Live preview');el('#diagram-starter').click();await wait(()=>el('#diagram-preview-status').textContent==='Live preview');}el('.syntax-help').open=false;el('#note-title').value=` + browser.Quote(kind.ID) + `;el('#note-title').dispatchEvent(new Event('input',{bubbles:true}));el('#editor').requestSubmit();await wait(()=>!el('#save-note').disabled&&el('#save-feedback').textContent.includes('Diagram saved'));el('#diagram-export').click();el('[data-diagram-export=mmd]').click();el('[data-diagram-export=svg]').click();el('[data-diagram-close]').click();assert(cspErrors.length===0,'C4 CSP');`)
				for _, extension := range []string{"mmd", "svg"} {
					path := filepath.Join(downloadDir, kind.ID+"."+extension)
					deadline := time.Now().Add(5 * time.Second)
					var data []byte
					for time.Now().Before(deadline) {
						data, err = os.ReadFile(path)
						if err == nil {
							break
						}
						time.Sleep(20 * time.Millisecond)
					}
					if err != nil {
						t.Fatal(err)
					}
					if extension == "mmd" && string(data) != kind.Source {
						t.Fatal("C4 source export", kind.ID)
					}
					if extension == "svg" && (!bytes.Contains(data, []byte("<svg")) || bytes.Contains(data, []byte("<script")) || !bytes.Contains(data, []byte("background-color: rgb(255, 255, 255)"))) {
						t.Fatal("C4 SVG export", kind.ID)
					}
				}
				var reopenedURL string
				if err = json.Unmarshal(b.Eval("location.href"), &reopenedURL); err != nil {
					t.Fatal(err)
				}
				b.Navigate(reopenedURL)
				b.Run(`await wait(()=>!!document.querySelector('#diagram-source')&&el('#diagram-preview-status').textContent==='Live preview');assert(el('#diagram-source').value===` + browser.Quote(kind.Source) + `,'C4 reopens');`)
				for _, width := range []int{320, 390, 768, 1440} {
					b.Viewport(width, 1000)
					b.Run(`await frame();assert(document.documentElement.scrollWidth<=innerWidth,'C4 editor overflow');`)
				}
				if kind.ID == "c4-context" {
					diagramShot(t, b, theme, "c4-context", 1440)
				}
			}

			b.Navigate(server.URL + "/diagram-books")
			for _, width := range []int{320, 390, 768, 1440} {
				b.Viewport(width, 1000)
				b.Run(`await frame();assert(document.documentElement.scrollWidth<=innerWidth,'book management overflow');assert(document.querySelectorAll('h1').length===1,'management heading');assert(visible(el('.diagram-book-list')),'mobile book list');`)
				if width == 390 || width == 1440 {
					diagramShot(t, b, theme, "books", width)
				}
			}
			b.Run(`assert(el('h1').textContent==='Diagram books','management heading');assert(document.querySelectorAll('.notebook-card').length===2,'only diagram books listed');window.managementShell=el('header');el('#add-notebook').click();await wait(()=>el('#notebook-dialog').open&&!document.querySelector('#notebook-dialog .htmx-settling'));await frame();assert(el('#notebook-dialog [name=kind]').value==='diagrams','dialog book kind');el('#notebook-name').value='Created diagrams';el('#notebook-bucket').value='test';el('#notebook-prefix').value=` + browser.Quote("created-"+theme) + `;el('[data-notebook-form]').requestSubmit();await wait(()=>!el('#notebook-dialog').open&&document.querySelectorAll('.notebook-card').length===3&&!el('#app-layout').classList.contains('htmx-settling'));assert(el('header')===managementShell,'setup keeps shell');window.createdCard=()=>[...document.querySelectorAll('.notebook-card')].find(c=>c.textContent.includes('Created diagrams'));createdCard().querySelector('.default-form').requestSubmit();await wait(()=>createdCard().hasAttribute('data-is-default')&&!el('#app-layout').classList.contains('htmx-settling'));assert(document.querySelectorAll('.sidebar-default').length===1&&!!el('.diagram-book-list .sidebar-default'),'one shared default');el('.service-name').click();await wait(()=>location.pathname==='/'&&!!document.querySelector('.diagram-filters'));assert(el('h1').textContent==='Created diagrams','launch selects default diagram book');el('.notebook-list:not(.diagram-book-list) nav a').click();await wait(()=>!!document.querySelector('.paper-library')&&!el('#app-layout').classList.contains('htmx-settling'));el('.page-heading .default-form').requestSubmit();await wait(()=>!!document.querySelector('.default-badge'));assert(document.querySelectorAll('.sidebar-default').length===1&&!document.querySelector('.diagram-book-list .sidebar-default'),'notebook replaces diagram default');`)
			b.Navigate(server.URL + "/diagram-books")
			b.Run(`const card=[...document.querySelectorAll('.notebook-card')].find(c=>c.textContent.includes('Created diagrams'));card.querySelector('.notebook-removal').open=true;card.querySelector('[name=confirm]').checked=true;const form=card.querySelector('.notebook-removal form');const result=await fetch(form.action,{method:'POST',body:new URLSearchParams(new FormData(form))});assert(result.ok&&new URL(result.url).pathname==='/diagram-books','removal returns to diagram books');`)
			b.Navigate(server.URL + "/diagram-books")
			b.Run(`assert(document.querySelectorAll('.notebook-card').length===2,'removed book');`)
			for _, kind := range []string{"notes", "diagrams"} {
				path, selector, destination := "/?notebook="+notesBook.ID, ".notebook-list:not(.diagram-book-list) .sidebar-add", "/notebooks"
				if kind == "diagrams" {
					path, selector, destination = "/diagrams?notebook="+books[0].ID, ".diagram-book-list .sidebar-add", "/diagram-books"
				}
				b.Navigate(server.URL + path)
				b.Run(`el(` + browser.Quote(selector) + `).click();await wait(()=>el('#notebook-dialog').open&&!document.querySelector('#notebook-dialog .htmx-settling'));await frame();el('#notebook-name').value=` + browser.Quote("Sidebar "+kind) + `;el('#notebook-bucket').value='test';el('#notebook-prefix').value=` + browser.Quote("sidebar-"+kind+"-"+theme) + `;el('[data-notebook-form]').requestSubmit();await wait(()=>!el('#notebook-dialog').open&&location.pathname===` + browser.Quote(destination) + `&&!el('#app-layout').classList.contains('htmx-settling'));assert([...document.querySelectorAll('.notebook-card')].some(card=>card.textContent.includes(` + browser.Quote("Sidebar "+kind) + `)),'sidebar creation saved in correct category');`)
				created, err := a.Repo.Notebooks(ctx, testutil.Owner)
				if err != nil {
					t.Fatal(err)
				}
				for _, book := range created {
					if book.Name == "Sidebar "+kind {
						if err = a.Repo.RemoveNotebook(ctx, book.Owner, book.ID, book.Revision); err != nil {
							t.Fatal(err)
						}
					}
				}
			}
			b.AssertNoErrors()
		}()
	}
	fmt.Println("PASS: diagrams real PostgreSQL/S3 and Mermaid browser flows in both themes at four widths")
}

func diagramShot(t *testing.T, b *browser.Browser, theme, screen string, width int) {
	t.Helper()
	var layout struct {
		Size struct{ Height float64 } `json:"cssContentSize"`
	}
	if err := json.Unmarshal(b.Call("Page.getLayoutMetrics", nil), &layout); err != nil {
		t.Fatal(err)
	}
	var r struct{ Data string }
	if err := json.Unmarshal(b.Call("Page.captureScreenshot", map[string]any{"format": "png", "captureBeyondViewport": true, "clip": map[string]any{"x": 0, "y": 0, "width": width, "height": layout.Size.Height, "scale": 1}}), &r); err != nil {
		t.Fatal(err)
	}
	data, err := base64.StdEncoding.DecodeString(r.Data)
	if err != nil {
		t.Fatal(err)
	}
	dir := "../../docs/screenshots"
	if err = os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, fmt.Sprintf("diagrams-%s-%s-%d.png", screen, theme, width)), data, 0644); err != nil {
		t.Fatal(err)
	}
}
