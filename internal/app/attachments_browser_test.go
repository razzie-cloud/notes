package app

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/razzie-cloud/notes/internal/index"
	"github.com/razzie-cloud/notes/internal/testutil"
	"github.com/razzie-cloud/notes/tests/browser"
)

type attachmentGate struct {
	started, release chan struct{}
	once             sync.Once
}

func (g *attachmentGate) close() { g.once.Do(func() { close(g.release) }) }

func TestAttachmentsBrowser(t *testing.T) {
	if os.Getenv("NOTES_BROWSER_TEST") != "1" {
		t.Skip("set NOTES_BROWSER_TEST=1 and CHROMIUM_EXECUTABLE_PATH")
	}
	ctx := context.Background()
	pool := testutil.Database(t)
	fixture, cfg := testutil.ObjectStore(t)
	registry, book := testutil.Attach(t, pool, fixture, cfg, testutil.Owner, "browser-attachments", false, "")
	root, err := index.New(pool, registry, cfg)
	if err != nil {
		t.Fatal(err)
	}
	engine, err := root.Bind(ctx, testutil.Owner, book.ID)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	server := httptest.NewServer(mux)
	defer server.Close()
	cfg.Origin = server.URL
	cfg.MaxAttachmentBytes = 1 << 20
	a, err := New(cfg, root)
	if err != nil {
		t.Fatal(err)
	}
	handler := a.Handler()
	var held atomic.Pointer[attachmentGate]
	var failUpload, failRemove atomic.Bool
	var failSave atomic.Int32
	var uploads atomic.Int32
	var lock sync.Mutex
	puts := map[string]int{}
	mux.Handle("/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Set("X-Auth-Request-User", testutil.Owner)
		r.Header.Set("X-Auth-Request-Name", "razzie")
		if r.URL.Path == "/save" {
			if status := failSave.Swap(0); status != 0 {
				http.Error(w, "Expected failure", int(status))
				return
			}
		}
		if r.URL.Path == "/attachments/delete" && failRemove.Swap(false) {
			http.Error(w, "Expected removal failure", 503)
			return
		}
		if r.Method == "PUT" && strings.HasPrefix(r.URL.Path, "/v1/attachments/") {
			uploads.Add(1)
			lock.Lock()
			puts[r.URL.Path]++
			lock.Unlock()
			if path.Base(r.URL.Path) == "retry.txt" && failUpload.Swap(false) {
				http.Error(w, "Expected upload failure", 503)
				return
			}
			if gate := held.Load(); gate != nil && held.CompareAndSwap(gate, nil) {
				close(gate.started)
				select {
				case <-gate.release:
				case <-r.Context().Done():
					return
				}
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
				b.Navigate(server.URL + "/?notebook=" + book.ID)
				b.Run(`window.shell=document.querySelector('header');el('.page-heading a[href^="/edit"]').click();await wait(()=>!!document.querySelector('#editor'));await frame();assert(shell===document.querySelector('header'),'editor must initialize after HTMX');assert(el('#attachment-files').multiple,'multiple chooser');assert(!document.querySelector('.upload-form'),'separate upload form');window.key=el('[name=key]').value;window.originalToken=el('[name=etag]').value;window.fill=(selector,value)=>{el(selector).value=value;el(selector).dispatchEvent(new Event('input',{bubbles:true}))};fill('[name=title]','Attachment field notes');fill('[name=content]','## Keep this draft\n\nA note with supporting files.');window.select=files=>{const transfer=new DataTransfer();for(const file of files)transfer.items.add(file);el('#attachment-files').files=transfer.files;el('#attachment-files').dispatchEvent(new Event('change',{bubbles:true}))};window.firstName='network diagram #1%.txt';window.payload='attachment bytes '.repeat(1024);select([new File([payload],firstName),new File(['remove me'],'second.txt')]);select([new File([],'third.txt')]);assert(el('#pending-count').textContent==='3','append repeated multi-selection');select([new File(['duplicate'],firstName)]);assert(el('#pending-count').textContent==='3'&&!el('#file-warning').hidden,'duplicate names');el('[aria-label="Remove second.txt"]').click();assert(el('#pending-count').textContent==='2','individual queue removal');select([new File(['reselected'],'second.txt')]);assert(el('#pending-count').textContent==='3','reselect removed file');assert(el('#attachment-files').value==='','reset chooser');window.confirm=()=>false;const before=location.href;el('.service-name').click();await frame();assert(location.href===before&&el('#pending-count').textContent==='3','queue navigation guard');assert(document.querySelectorAll('h1').length===1&&document.documentElement.scrollWidth<=innerWidth,'queued layout');`)
				if width == 320 {
					b.Call("Page.setInterceptFileChooserDialog", map[string]any{"enabled": true})
					b.Run(`window.chooserOpens=0;const input=el('#attachment-files'),open=input.click.bind(input);input.click=()=>{chooserOpens++;open()};el('#add-files').focus();`)
					for _, kind := range []string{"keyDown", "keyUp"} {
						params := map[string]any{"type": kind, "key": "Enter", "code": "Enter", "windowsVirtualKeyCode": 13}
						if kind == "keyDown" {
							params["text"] = "\r"
						}
						b.Call("Input.dispatchKeyEvent", params)
					}
					b.Run(`assert(chooserOpens===1&&el('#pending-count').textContent==='3','keyboard chooser retains queue');`)
					b.Call("Page.setInterceptFileChooserDialog", map[string]any{"enabled": false})
				}
				if width == 390 || width == 1440 {
					attachmentScreenshot(t, b, theme, "pending", width)
				}
				gate := &attachmentGate{started: make(chan struct{}), release: make(chan struct{})}
				t.Cleanup(gate.close)
				held.Store(gate)
				b.Run(`el('#save-note').click();await wait(()=>!el('#upload-progress').hidden);assert(el('[name=etag]').value!==originalToken&&el('[name=etag]').value!=='*','new note revision recorded before upload');assert(el('#editor-fields').disabled&&el('#add-files').disabled&&el('#save-note').disabled,'save locks controls');const before=location.href;el('.service-name').click();await frame();assert(location.href===before,'navigation during upload');const unload=new Event('beforeunload',{cancelable:true});dispatchEvent(unload);assert(unload.defaultPrevented,'upload unload guard');await wait(()=>el('#upload-bar').value>0);assert(el('#upload-bar').value<=100,'byte progress range');`)
				if width == 390 || width == 1440 {
					attachmentScreenshot(t, b, theme, "progress", width)
				}
				gate.close()
				b.Run(`await wait(()=>el('#save-feedback').textContent.includes('Saved.'));assert(el('#pending-section').hidden,'clear completed queue');assert(el('#saved-count').textContent==='3','show uploaded files before index');assert(!el('#save-note').disabled&&!el('#editor-fields').disabled,'save unlocks');assert(el('[name=key]').readOnly&&location.pathname==='/edit'&&new URL(location.href).searchParams.get('key')===key,'created note URL and fixed key');assert(shell===document.querySelector('header'),'save retains shell');for(const row of document.querySelectorAll('#saved-list .attachment-row')){const icon=row.querySelector('.file-symbol').getBoundingClientRect(),copy=row.querySelector('.file-copy').getBoundingClientRect(),button=row.querySelector('button').getBoundingClientRect();assert(Math.abs(icon.y+icon.height/2-copy.y-copy.height/2)<2,'attached icon alignment');assert(Math.abs(button.y+button.height/2-copy.y-copy.height/2)<2,'attached remove alignment');assert(button.height>=44&&copy.right<=button.left,'touch target and overlap');}assert((await (await fetch(el('#saved-list a').href)).text())===payload,'exact uploaded/downloaded bytes');assert((await (await fetch(el('[data-filename="third.txt"] a').href)).text())==='','zero-byte attachment');assert(document.documentElement.scrollWidth<=innerWidth,'saved layout');`)
				if width == 390 || width == 1440 {
					attachmentScreenshot(t, b, theme, "saved", width)
				}
				b.Run(`fill('[name=content]','## Keep my edited draft');select([new File(['pending'],'pending.txt')]);window.beforeRemoval=el('[name=content]').value;el('#saved-list button').click();await wait(()=>el('#saved-count').textContent==='2');assert(el('[name=content]').value===beforeRemoval&&el('#pending-count').textContent==='1','remove attached retains draft and queue');assert(document.activeElement===el('#saved-list button'),'remove focus');el('#pending-list button').click();const token=el('[name=etag]').value;el('#save-note').click();await wait(()=>el('#save-feedback').textContent.includes('Saved.')&&!el('#save-note').disabled);assert(el('[name=etag]').value!==token,'subsequent conditional note save');assert(cspErrors.length===0,'CSP errors');assert(document.documentElement.scrollWidth<=innerWidth,'final overflow');`)
				b.Run(`const canvas=document.createElement('canvas');canvas.width=1200;canvas.height=300;const drawing=canvas.getContext('2d');drawing.fillStyle='#e6bc65';drawing.fillRect(0,0,1200,300);const picture=await new Promise(resolve=>canvas.toBlob(resolve));select([new File([picture],'picture #1.png',{type:'image/png'})]);fill('[name=content]','![Attached picture](picture%20%231.png "Picture title")');await wait(()=>el('#preview-status').textContent==='Live preview'&&document.querySelector('#markdown-preview img')?.complete);assert(el('#markdown-preview img').naturalWidth===0,'picture not uploaded yet');el('#save-note').click();await wait(()=>el('#save-feedback').textContent.includes('Saved.')&&el('#markdown-preview img').naturalWidth===1200);assert(el('#markdown-preview img').alt==='Attached picture'&&el('#markdown-preview img').title==='Picture title','image description and title');assert(el('#markdown-preview img').width<=el('#markdown-preview').clientWidth&&document.documentElement.scrollWidth<=innerWidth,'preview image fits');assert(cspErrors.length===0,'image CSP');`)
				var noteKey string
				_ = json.Unmarshal(b.Eval(`key`), &noteKey)
				b.Navigate(server.URL + "/note?notebook=" + book.ID + "&key=" + url.QueryEscape(noteKey))
				b.Run(`await wait(()=>document.querySelector('.document img')?.naturalWidth===1200);assert(el('.document img').width<=el('.document').clientWidth&&document.documentElement.scrollWidth<=innerWidth,'reader image fits');el('.page-heading a[href^="/edit"]').click();await wait(()=>document.querySelector('#markdown-preview img')?.naturalWidth===1200);assert(cspErrors.length===0,'image after editor swap');`)
				if width == 390 || width == 1440 {
					attachmentScreenshot(t, b, theme, "images", width)
				}
				t.Logf("PASS %s %dpx: new/existing note, uploads/downloads, progress, removal, retained draft and Markdown images before/after upload and HTMX swaps", theme, width)
			}
			b.Navigate(server.URL + "/edit?notebook=" + book.ID)
			b.Run(`window.select=files=>{const transfer=new DataTransfer();for(const file of files)transfer.items.add(file);el('#attachment-files').files=transfer.files;el('#attachment-files').dispatchEvent(new Event('change',{bubbles:true}))};el('[name=content]').value='Draft retained after failure';el('[name=title]').value='Retry field notes';select([new File(['first'],'first.txt'),new File(['retry'],'retry.txt')]);select([new File([new Uint8Array(1048577)],'too-large.bin'),new File(['bad'],'../bad.txt')]);assert(el('#pending-count').textContent==='2'&&!el('#file-warning').hidden,'size and filename validation');window.key=el('[name=key]').value;`)
			fixture.FailPut.Store(true)
			b.Run(`el('#save-note').click();await wait(()=>el('#save-feedback').textContent.includes('Save failed'));assert(el('[name=etag]').value==='*'&&el('#pending-count').textContent==='2','failed note save retains create token and files');assert(el('[name=content]').value==='Draft retained after failure'&&!el('#save-note').disabled,'failed save retains draft and unlocks');`)
			fixture.FailPut.Store(false)
			failUpload.Store(true)
			b.Run(`el('#save-note').click();await wait(()=>el('#save-feedback').textContent.includes('attachment upload failed'));assert(el('[name=etag]').value!=='*','partial save retains current revision');assert(el('#pending-list').textContent.includes('Uploaded')&&el('#pending-list').textContent.includes('Retry needed'),'partial upload states');assert(el('#pending-count').textContent==='2'&&el('[name=content]').value==='Draft retained after failure','partial upload retains files and draft');`)
			b.Run(`el('#save-note').click();await wait(()=>el('#save-feedback').textContent.includes('Saved.')&&!el('#save-note').disabled);assert(el('#saved-count').textContent==='2'&&el('#pending-section').hidden,'partial upload retry success');`)
			var noteKey string
			_ = json.Unmarshal(b.Eval(`key`), &noteKey)
			lock.Lock()
			firstPuts := puts["/v1/attachments/"+noteKey+"/first.txt"]
			lock.Unlock()
			if firstPuts != 1 {
				t.Fatalf("completed upload repeated %d times", firstPuts)
			}
			failRemove.Store(true)
			b.Run(`el('[name=content]').value='Draft retained during removal';el('[name=content]').dispatchEvent(new Event('input',{bubbles:true}));select([new File(['pending'],'remaining.txt')]);el('#saved-list button').click();await wait(()=>el('#save-feedback').textContent.includes('could not be removed'));assert(el('#saved-count').textContent==='2'&&el('#pending-count').textContent==='1','failed removal keeps all files');el('#saved-list button').click();await wait(()=>el('#saved-count').textContent==='1');assert(el('[name=content]').value==='Draft retained during removal'&&el('#pending-count').textContent==='1','removal retry preserves draft and queue');`)
			full := testutil.Owner + "/notes/" + noteKey
			meta, err := engine.Storage.Head(ctx, full)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = engine.Storage.Put(ctx, full, []byte("# External update"), meta.Validator(), "text/markdown"); err != nil {
				t.Fatal(err)
			}
			before := uploads.Load()
			b.Run(`window.stale=el('[name=etag]').value;el('#save-note').click();await wait(()=>el('#save-feedback').textContent.includes('changed elsewhere'));assert(el('[name=etag]').value===stale&&el('#pending-count').textContent==='1','conflict retains stale token and queue');assert(el('[name=content]').value==='Draft retained during removal','conflict retains draft');`)
			if uploads.Load() != before {
				t.Fatal("conflict uploaded attachments")
			}
			failSave.Store(401)
			b.Run(`el('#save-note').click();await wait(()=>el('#save-feedback').textContent.includes('session could not be verified'));assert(el('[name=content]').value==='Draft retained during removal'&&el('#pending-count').textContent==='1','expired session keeps draft and files');assert(cspErrors.length===0,'failure CSP');window.confirm=()=>true;el('.service-name').click();await wait(()=>!document.querySelector('#editor'));el('.page-heading a[href^="/edit"]').click();await wait(()=>!!document.querySelector('#editor'));assert(el('#pending-section').hidden,'discarded editor releases queue');`)
			if _, err = pool.Exec(ctx, `UPDATE storage_connections SET read_only=true WHERE id=$1`, book.ConnectionID); err != nil {
				t.Fatal(err)
			}
			b.Navigate(server.URL + "/edit?notebook=" + book.ID + "&key=" + url.QueryEscape(noteKey))
			b.Run(`assert(!document.querySelector('#add-files')&&!document.querySelector('#save-note')&&!document.querySelector('[data-attachment-form]'),'read-only controls');assert(el('[name=content]').readOnly,'read-only editor');assert(document.documentElement.scrollWidth<=innerWidth,'read-only layout');`)
			if _, err = pool.Exec(ctx, `UPDATE storage_connections SET read_only=false WHERE id=$1`, book.ConnectionID); err != nil {
				t.Fatal(err)
			}
			b.AssertNoErrors()
		}()
	}
}

func attachmentScreenshot(t *testing.T, b *browser.Browser, theme, state string, width int) {
	t.Helper()
	if state == "images" {
		b.Run(`await wait(()=>!document.querySelector('.htmx-settling'));el('#markdown-preview img').scrollIntoView({block:'center',behavior:'instant'});await frame();assert(el('#markdown-preview img').getBoundingClientRect().top>=0&&el('#markdown-preview img').getBoundingClientRect().bottom<=innerHeight,'image visible in screenshot');`)
	} else {
		b.Run(`el('#editor-attachments').scrollIntoView({block:'center'});if(!el('#upload-progress').hidden)el('.save-area').scrollIntoView({block:'end'});await frame();`)
	}
	var shot struct {
		Data string `json:"data"`
	}
	if err := json.Unmarshal(b.Call("Page.captureScreenshot", map[string]any{"format": "png", "captureBeyondViewport": false}), &shot); err != nil {
		t.Fatal(err)
	}
	data, err := base64.StdEncoding.DecodeString(shot.Data)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(fmt.Sprintf("/tmp/notes-attachments-%s-%s-%d.png", theme, state, width), data, 0600); err != nil {
		t.Fatal(err)
	}
}
