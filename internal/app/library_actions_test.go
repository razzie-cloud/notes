package app

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/razzie-cloud/notes/internal/config"
	"github.com/razzie-cloud/notes/internal/store"
	"github.com/razzie-cloud/notes/tests/browser"
)

func libraryActionsView(diagrams, writable, sharing bool) View {
	book := store.Notebook{ID: "book", Name: "demo", Default: true, Revision: 7, Kind: "notes"}
	if diagrams {
		book.Kind = "diagrams"
	}
	note := Note{Key: "folder/a & b.md", Title: "A note", Modified: time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC), Excerpt: "A short note.", Tags: []string{"demo", "a & b"}}
	return View{Notebook: book, Notebooks: []store.Notebook{book}, Writable: writable, ShareEnabled: sharing, Diagrams: diagrams, Notes: []Note{note}, Total: 1, DiagramCount: 1, DiagramItems: []DiagramCard{{Note: note, NotebookID: book.ID, NotebookName: book.Name, DiagramType: "flowchart", Source: "flowchart LR\n A[Start] --> B[Finish]"}}, User: "demo"}
}

func TestLibraryActionScopes(t *testing.T) {
	a, err := New(config.Config{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, diagrams := range []bool{false, true} {
		for _, writable := range []bool{false, true} {
			for _, sharing := range []bool{false, true} {
				var out bytes.Buffer
				if err := a.templates.ExecuteTemplate(&out, "page", libraryActionsView(diagrams, writable, sharing)); err != nil {
					t.Fatal(err)
				}
				html := out.String()
				if strings.Contains(html, `class="tile-share"`) != sharing {
					t.Fatal("incorrect tile share visibility")
				}
				if sharing && !strings.Contains(html, `href="/shares?notebook=book&amp;key=folder%2fa%20%26%20b.md"`) {
					t.Fatal("missing escaped tile share scope")
				}
				for _, want := range []string{`action="/notebooks/book/delete"`, `name="revision" value="7"`, `name="confirm" required`, "All S3 objects and crypt recovery records are kept."} {
					if !strings.Contains(html, want) {
						t.Fatalf("missing removal contract %s", want)
					}
				}
			}
		}
	}
}

func TestLibraryActionsBrowser(t *testing.T) {
	if os.Getenv("NOTES_BROWSER_TEST") != "1" {
		t.Skip("set NOTES_BROWSER_TEST=1 and CHROMIUM_EXECUTABLE_PATH")
	}
	a, err := New(config.Config{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	handler := a.Handler()
	var failSave atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/static/") {
			handler.ServeHTTP(w, r)
			return
		}
		if r.Method == "POST" && (r.URL.Path == "/save" || r.URL.Path == "/diagrams/save") {
			w.Header().Set("Content-Type", "application/json")
			if failSave.Swap(false) {
				w.WriteHeader(412)
				_, _ = w.Write([]byte(`{"message":"Changed elsewhere; draft kept"}`))
				return
			}
			if err := r.ParseForm(); err != nil {
				t.Error(err)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"key": r.FormValue("key"), "etag": "saved-revision", "front_matter": ""})
			return
		}
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'self'; img-src 'self' blob:; frame-src 'self'; script-src 'self'; connect-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
		v := libraryActionsView(strings.HasPrefix(r.URL.Path, "/diagrams"), r.URL.Query().Get("readonly") == "", true)
		v.Tag = r.URL.Query().Get("tag")
		if strings.HasSuffix(r.URL.Path, "/edit") || r.URL.Path == "/edit" {
			v.Editing = true
			v.Key = "folder/a & b.md"
			v.ETag = "original-revision"
			if r.URL.Query().Has("new") {
				v.ETag = "*"
			}
			v.Title = "Example"
			v.DiagramTypes = diagramTypes
			v.DiagramType = "flowchart"
			v.Body = "A note"
			if v.Diagrams {
				v.Body = "flowchart LR\n A --> B"
			}
		}
		if err := a.templates.ExecuteTemplate(w, "page", v); err != nil {
			t.Error(err)
		}
	}))
	defer server.Close()
	b := browser.Start(nil)
	defer b.Close()
	for _, theme := range []string{"light", "dark"} {
		b.Call("Emulation.setEmulatedMedia", map[string]any{"features": []map[string]string{{"name": "prefers-color-scheme", "value": theme}}})
		for _, width := range []int{320, 390, 768, 1440} {
			b.Viewport(width, 1000)
			for _, path := range []string{"/", "/diagrams"} {
				b.Navigate(server.URL + path)
				b.Run(`assert(document.documentElement.scrollWidth<=innerWidth+1,'library overflow');const create=el('.book-actions .create-action'),createBox=create.getBoundingClientRect();assert(createBox.width===40&&createBox.height===40&&!create.textContent.trim()&&!!create.querySelector('svg'),'creation icon size');assert(getComputedStyle(create).backgroundColor==='rgb(255, 195, 77)','gold creation button');assert(create.getAttribute('aria-label')===(location.pathname==='/diagrams'?'New diagram':'New note'),'creation label');for(const heading of document.querySelectorAll('.notebooks-heading')){assert(!heading.querySelector('.nav-count'),'book count removed');const text=heading.querySelector('h2').getBoundingClientRect(),plus=heading.querySelector('.sidebar-add svg').getBoundingClientRect();assert(Math.abs(text.top+text.height/2-plus.top-plus.height/2)<2,'sidebar plus alignment');}const h=el('.default-title h1').getBoundingClientRect(),badge=el('.default-badge').getBoundingClientRect();if(badge.left>h.right)assert(Math.abs(h.top+h.height/2-badge.top-badge.height/2)<1,'default badge alignment');const shareIcon=el('.tile-share svg').getBoundingClientRect(),pinIcon=el('.pin-toggle svg').getBoundingClientRect();assert(Math.abs(shareIcon.top+shareIcon.height/2-pinIcon.top-pinIcon.height/2)<1,'card action alignment');const share=el('.tile-share');assert(new URL(share.href).searchParams.get('key')==='folder/a & b.md','share scope');share.scrollIntoView({block:'center',behavior:'instant'});const r=share.getBoundingClientRect();assert(share.contains(document.elementFromPoint(r.x+r.width/2,r.y+r.height/2)),'tile share blocked');window.scrollTo({top:0,behavior:'instant'});el('[data-open-book-removal]').focus();el('[data-open-book-removal]').click();assert(el('#book-removal-dialog').open,'removal dialog');const removalButtons=[...el('#book-removal-dialog .form-actions').querySelectorAll('button')],removalRects=removalButtons.map(b=>b.getBoundingClientRect());assert(Math.abs(removalRects[0].height-removalRects[1].height)<1&&(removalRects[1].top>=removalRects[0].bottom||Math.abs(removalRects[0].top-removalRects[1].top)<1),'removal button alignment '+JSON.stringify(removalRects));assert(getComputedStyle(removalButtons[0]).fontSize===getComputedStyle(removalButtons[1]).fontSize&&getComputedStyle(removalButtons[0]).fontWeight===getComputedStyle(removalButtons[1]).fontWeight,'removal button typography');assert(el('#book-removal-dialog article').scrollWidth<=el('#book-removal-dialog article').clientWidth,'removal dialog overflow');assert(!el('#book-removal-dialog form').checkValidity(),'removal must require confirmation');el('[data-close-book-removal]').click();assert(!el('#book-removal-dialog').open,'cancel removal');assert(document.activeElement===el('[data-open-book-removal]'),'restore focus');`)
				if path == "/diagrams" {
					b.Run(`const tag=el('.diagram-card-bottom .tag');assert(tag.textContent==='#demo','diagram tag label');assert(new URL(tag.href).pathname==='/diagrams'&&new URL(tag.href).searchParams.get('notebook')==='book','diagram tag scope');const special=[...document.querySelectorAll('.diagram-card-bottom .tag')].find(a=>a.textContent==='#a & b');assert(new URL(special.href).searchParams.get('tag')==='a & b','special diagram tag');tag.scrollIntoView({block:'center',behavior:'instant'});const bounds=tag.getBoundingClientRect();assert(tag.contains(document.elementFromPoint(bounds.x+bounds.width/2,bounds.y+bounds.height/2)),'tag independently clickable');window.scrollTo({top:0,behavior:'instant'});`)
					b.Run(`await wait(()=>el('[data-diagram-preview] img').naturalWidth>0);const field=el('#diagram-type-filter').getBoundingClientRect(),searchButton=el('.diagram-filters button').getBoundingClientRect(),search=el('#diagram-search').getBoundingClientRect();assert(Math.abs(field.height-searchButton.height)<1&&Math.abs(search.height-searchButton.height)<1,'filter control heights');if(searchButton.left>=field.right)assert(Math.abs(field.top-searchButton.top)<1&&Math.abs(field.bottom-searchButton.bottom)<1,'search button alignment');`)
				}
				if width == 1440 || width == 390 {
					var shot struct{ Data string }
					if err := json.Unmarshal(b.Call("Page.captureScreenshot", map[string]any{"format": "png"}), &shot); err != nil {
						t.Fatal(err)
					}
					raw, err := base64.StdEncoding.DecodeString(shot.Data)
					if err != nil {
						t.Fatal(err)
					}
					kind := "notes"
					if path == "/diagrams" {
						kind = "diagrams"
					}
					if err := os.WriteFile("/tmp/library-actions-"+theme+"-"+kind+"-"+strconv.Itoa(width)+".png", raw, 0600); err != nil {
						t.Fatal(err)
					}
				}
				b.Navigate(server.URL + path + "?readonly=1")
				b.Run(`assert(!document.querySelector('.book-actions a[href*="/edit?"]'),'read-only creation');assert(!!document.querySelector('.tile-share'),'read-only sharing');el('[data-open-book-removal]').click();assert(el('#book-removal-dialog').open,'read-only mapping removal');`)
				if theme == "dark" && (width == 390 || width == 1440) {
					var shot struct{ Data string }
					if err := json.Unmarshal(b.Call("Page.captureScreenshot", map[string]any{"format": "png"}), &shot); err != nil {
						t.Fatal(err)
					}
					raw, err := base64.StdEncoding.DecodeString(shot.Data)
					if err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile("/tmp/book-removal-"+strings.ReplaceAll(path, "/", "diagram")+"-"+strconv.Itoa(width)+".png", raw, 0600); err != nil {
						t.Fatal(err)
					}
				}
				b.Call("Input.dispatchKeyEvent", map[string]any{"type": "keyDown", "key": "Escape", "code": "Escape", "windowsVirtualKeyCode": 27})
				b.Call("Input.dispatchKeyEvent", map[string]any{"type": "keyUp", "key": "Escape", "code": "Escape", "windowsVirtualKeyCode": 27})
				b.Run(`await wait(()=>!el('#book-removal-dialog').open);`)
				if path == "/diagrams" {
					b.Run(`el('.diagram-card-bottom .tag').click();await wait(()=>new URL(location.href).searchParams.get('tag')==='demo'&&!el('#app-layout').classList.contains('htmx-settling'));assert(el('.diagram-filters [name=tag]').value==='demo','tile tag filters library');`)
				}
				// The delegated dialog control must still work after an HTMX replacement.
				b.Run(`const link=el('.tile-share');link.click();await wait(()=>location.pathname==='/shares'&&!el('#app-layout').classList.contains('htmx-settling'));el('[data-open-book-removal]').click();assert(el('#book-removal-dialog').open,'dialog after swap');el('[data-close-book-removal]').click();`)
			}

			for _, path := range []string{"/edit", "/diagrams/edit"} {
				for _, mode := range []string{"", "?new=1", "?readonly=1"} {
					b.Navigate(server.URL + path + mode)
					b.Run(`assert(document.documentElement.scrollWidth<=innerWidth+1,'editor overflow');const actions=[...el('.editor-actions').children],expected=location.search.includes('readonly')?['Cancel',location.pathname.includes('diagrams')?'Export diagram':'Download Markdown','Share']:['Save changes','Cancel',location.pathname.includes('diagrams')?'Export diagram':'Download Markdown','Share',location.pathname.includes('diagrams')?'Delete diagram':'Delete this note'];if(location.pathname.includes('diagrams')&&!location.search.includes('readonly'))expected[0]='Save diagram';assert(actions.map(a=>a.getAttribute('aria-label')).join('|')===expected.join('|'),'editor action order');const shownActions=actions.filter(a=>!a.hidden),rects=shownActions.map(a=>a.getBoundingClientRect());assert(rects.every(r=>r.width===40&&r.height===40&&Math.abs(r.top-rects[0].top)<1),'editor action alignment '+location.href+' '+JSON.stringify(rects));assert(actions.every(a=>a.querySelector('svg')&&!a.textContent.trim()),'icons only');if(location.search.includes('new'))assert(el('[data-share-object]').hidden&&el('#delete-object').hidden,'new object actions hidden');`)
					if path == "/diagrams/edit" {
						b.Run(`await wait(()=>el('#diagram-canvas img').naturalWidth>0);el('#diagram-export').click();assert(el('#diagram-export-dialog').open,'export dialog');el('[data-diagram-close]').click();assert(!el('#diagram-export-dialog').open,'export dialog close');`)
					}
					if mode == "" && (width == 390 || width == 1440) {
						var shot struct{ Data string }
						if err := json.Unmarshal(b.Call("Page.captureScreenshot", map[string]any{"format": "png"}), &shot); err != nil {
							t.Fatal(err)
						}
						raw, err := base64.StdEncoding.DecodeString(shot.Data)
						if err != nil {
							t.Fatal(err)
						}
						if err := os.WriteFile("/tmp/editor-toolbar-"+theme+"-"+strings.ReplaceAll(path, "/", "-")+"-"+strconv.Itoa(width)+".png", raw, 0600); err != nil {
							t.Fatal(err)
						}
					}
					if mode == "?readonly=1" {
						continue
					}
					failSave.Store(true)
					b.Run(`el('#save-note').click();await wait(()=>el('#save-feedback').textContent.includes('Changed elsewhere')&&!el('#save-note').disabled);assert(el('#save-note svg')&&el('#editor [name=etag]').value!=='saved-revision','failed save retains icon and revision');el('#save-note').click();await wait(()=>el('#editor [name=etag]').value==='saved-revision'&&!el('#save-note').disabled);assert(el('#save-note svg'),'save retains icon');assert(el('#editor-delete [name=etag]').value==='saved-revision'&&el('#editor-delete [name=key]').value===el('#editor [name=key]').value,'delete uses latest saved revision');assert(!el('#delete-object').hidden&&!el('[data-share-object]').hidden,'first save enables actions');assert(new URL(el('[data-share-object]').href).searchParams.get('key')==='folder/a & b.md','saved share scope');const download=document.querySelector('[data-editor-export]');if(download)assert(!download.hidden&&decodeURIComponent(new URL(download.href).pathname).endsWith('/folder/a & b.md'),'saved export scope');`)
					b.Run(`window.deleteAttempts=[];document.addEventListener('submit',e=>{if(e.target.id==='editor-delete'){deleteAttempts.push({canceled:e.defaultPrevented,etag:new FormData(e.target).get('etag')});e.preventDefault();}});window.confirm=()=>false;el('#delete-object').click();assert(deleteAttempts.at(-1).canceled,'delete confirmation cancel');window.confirm=()=>true;el('#delete-object').click();assert(!deleteAttempts.at(-1).canceled&&deleteAttempts.at(-1).etag==='saved-revision','confirmed deletion token');const title=el('#note-title');title.value+=' draft';title.dispatchEvent(new Event('input',{bubbles:true}));window.confirm=()=>false;el('[data-editor-cancel]').click();await frame();assert(!!document.querySelector('#editor'),'cancel retains unconfirmed draft');window.confirm=()=>true;el('[data-editor-cancel]').click();await wait(()=>!document.querySelector('#editor'));`)
				}
			}
		}
	}
	b.AssertNoErrors()
}
