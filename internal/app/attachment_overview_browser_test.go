package app

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/razzie-cloud/notes/internal/index"
	"github.com/razzie-cloud/notes/internal/storage"
	"github.com/razzie-cloud/notes/internal/testutil"
	"github.com/razzie-cloud/notes/tests/browser"
)

func TestAttachmentOverviewBrowser(t *testing.T) {
	if os.Getenv("NOTES_BROWSER_TEST") != "1" {
		t.Skip("set NOTES_BROWSER_TEST=1 and CHROMIUM_EXECUTABLE_PATH")
	}
	ctx := context.Background()
	pool := testutil.Database(t)
	fixture, cfg := testutil.ObjectStore(t)
	registry, book := testutil.Attach(t, pool, fixture, cfg, testutil.Owner, "attachment-browser-ui", false, "")
	_, archive := testutil.Attach(t, pool, fixture, cfg, testutil.Owner, "attachment-browser-archive", false, "")
	_, empty := testutil.Attach(t, pool, fixture, cfg, testutil.Owner, "attachment-browser-empty", false, "")
	for id, name := range map[string]string{book.ID: "Personal", archive.ID: "Team archive", empty.ID: "Weekend ideas"} {
		if _, err := pool.Exec(ctx, `UPDATE notebooks SET name=$1 WHERE id=$2`, name, id); err != nil {
			t.Fatal(err)
		}
	}
	root, err := index.New(pool, registry, cfg)
	if err != nil {
		t.Fatal(err)
	}
	e, err := root.Bind(ctx, testutil.Owner, book.ID)
	if err != nil {
		t.Fatal(err)
	}
	put := func(engine *index.Engine, relative, body string) storage.Meta {
		t.Helper()
		key := testutil.Owner + "/" + relative
		meta, err := engine.Storage.Put(ctx, key, []byte(body), "*", "text/plain")
		if err != nil {
			t.Fatal(err)
		}
		if err = engine.Index(ctx, key); err != nil {
			t.Fatal(err)
		}
		return meta
	}
	put(e, "notes/server.md", "# Home server field notes")
	put(e, "attachments/server.md/checklist.md", "# Recovery checklist")
	put(e, "attachments/server.md/inventory.csv", "name,size\nsample,1\n")
	ae, err := root.Bind(ctx, testutil.Owner, archive.ID)
	if err != nil {
		t.Fatal(err)
	}
	put(ae, "attachments/old.md/archive.txt", "read only file")
	if _, err = pool.Exec(ctx, `UPDATE storage_connections SET read_only=true WHERE id=$1`, archive.ConnectionID); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	server := httptest.NewServer(mux)
	defer server.Close()
	cfg.Origin = server.URL
	a, err := New(cfg, root)
	if err != nil {
		t.Fatal(err)
	}
	handler := a.Handler()
	mux.Handle("/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Set("X-Auth-Request-User", testutil.Owner)
		r.Header.Set("X-Auth-Request-Name", "razzie")
		handler.ServeHTTP(w, r)
	}))
	for _, theme := range []string{"light", "dark"} {
		func() {
			b := browser.Start(nil)
			defer b.Close()
			b.Call("Page.addScriptToEvaluateOnNewDocument", map[string]any{"source": `window.cspErrors=[];addEventListener('securitypolicyviolation',e=>cspErrors.push(e.violatedDirective));`})
			b.Call("Emulation.setEmulatedMedia", map[string]any{"features": []map[string]string{{"name": "prefers-color-scheme", "value": theme}}})
			for _, width := range []int{320, 390, 768, 1440} {
				orphan := "attachments/old-server.md/migration %_#.txt"
				put(e, orphan, "orphan bytes")
				b.Viewport(width, 1000)
				b.Navigate(server.URL + "/?notebook=" + book.ID)
				b.Run(`window.shell=document.querySelector('header');assert(visible(el('#attachments-nav')),'mobile attachment navigation');el('#attachments-nav').click();await wait(()=>!!document.querySelector('#attachment-browser')&&location.pathname==='/attachments');await frame();assert(shell===document.querySelector('header'),'stable header');assert(el('#attachments-nav').getAttribute('aria-current')==='page'&&!el('.current-library').hasAttribute('aria-current'),'sidebar selected state');assert(document.querySelectorAll('.browser-row').length===3,'attachment list');assert(document.querySelectorAll('.browser-row[data-orphan=true]').length===1,'verified orphan');assert(el('.service-name').getAttribute('href')==='/','default service link');assert(document.querySelectorAll('h1').length===1,'single heading');assert(visible(el('.account-link')),'mobile identity');for(const row of document.querySelectorAll('.browser-row')){const icon=row.querySelector('.browser-symbol').getBoundingClientRect(),copy=row.querySelector('.browser-file>div').getBoundingClientRect(),actions=row.querySelector('.browser-actions').getBoundingClientRect();assert(Math.abs(icon.y+icon.height/2-copy.y-copy.height/2)<2,'file icon alignment');assert(copy.right<=actions.left+1,'file/action overlap');for(const action of row.querySelectorAll('.browser-actions a'))assert(action.getBoundingClientRect().height>=44,'action touch target');}const search=el('#attachment-search').getBoundingClientRect(),submit=el('.attachment-search button').getBoundingClientRect();assert(search.width>=100&&submit.width<150&&Math.abs(search.bottom-submit.bottom)<2,'search width and baseline');assert([...document.images].every(img=>img.complete&&img.naturalWidth),'loaded assets');assert(document.documentElement.scrollWidth<=document.documentElement.clientWidth,'all page overflow');`)
				if width == 390 || width == 1440 {
					attachmentBrowserShot(t, b, theme, "all", width)
				}
				b.Run(`await wait(()=>!el('#app-layout').classList.contains('htmx-settling'));el('[aria-label="Attachment category"] a[href*="category=orphaned"]').focus();`)
				for _, kind := range []string{"keyDown", "keyUp"} {
					args := map[string]any{"type": kind, "key": "Enter", "code": "Enter", "windowsVirtualKeyCode": 13}
					if kind == "keyDown" {
						args["text"] = "\r"
					}
					b.Call("Input.dispatchKeyEvent", args)
				}
				b.Run(`await wait(()=>location.search.includes('category=orphaned')&&document.querySelectorAll('.browser-row').length===1&&!el('#app-layout').classList.contains('htmx-settling'));assert(el('.browser-row').dataset.orphan==='true','orphan category');window.setSearch=value=>{el('#attachment-search').value=value;el('.attachment-search').requestSubmit()};setSearch('%_');await wait(()=>new URL(location.href).searchParams.get('q')==='%_'&&el('#attachment-search').value==='%_'&&!!document.querySelector('.browser-row'));assert(document.querySelectorAll('.browser-row').length===1,'literal special search');history.back();await wait(()=>!new URL(location.href).searchParams.get('q')&&el('#attachment-search').value==='');history.forward();await wait(()=>new URL(location.href).searchParams.get('q')==='%_'&&el('#attachment-search').value==='%_');assert(shell===document.querySelector('header'),'fresh history keeps header');const before=document.querySelector('#app-layout');const download=await fetch(el('.browser-actions a[download]').href);assert(download.headers.get('Content-Disposition').includes('attachment')&&(await download.text())==='orphan bytes','actual download bytes');assert(before===document.querySelector('#app-layout'),'download native');`)
				if width == 390 || width == 1440 {
					attachmentBrowserShot(t, b, theme, "orphaned", width)
				}
				b.Run(`el('.remove-orphan').click();await wait(()=>el('#attachment-dialog').open);assert(document.activeElement===el('[data-close-attachment]'),'safe confirmation focus');assert(el('#attachment-dialog-content').textContent.includes('migration %_#.txt'),'escaped filename');`)
				if width == 390 || width == 1440 {
					attachmentBrowserShot(t, b, theme, "confirmation", width)
				}
				b.Escape()
				b.Run(`assert(!el('#attachment-dialog').open&&document.activeElement.matches('.remove-orphan'),'Escape retains file and returns focus');el('.remove-orphan').click();await wait(()=>el('#attachment-dialog').open);history.back();await wait(()=>!new URL(location.href).searchParams.get('q')&&!el('#attachment-dialog').open);history.forward();await wait(()=>new URL(location.href).searchParams.get('q')==='%_'&&document.querySelector('#attachment-search')?.value==='%_'&&!el('#app-layout').classList.contains('htmx-settling')&&document.querySelector('.remove-orphan'));window.beforeHistory=history.length;el('.remove-orphan').click();await wait(()=>el('#attachment-dialog').open);el('[data-orphan-delete] button[type=submit]').click();await wait(()=>!el('#attachment-dialog').open&&!!document.querySelector('.attachment-empty'));assert(history.length===beforeHistory,'deletion must not push history');assert(new URL(location.href).searchParams.get('q')==='%_'&&new URL(location.href).searchParams.get('category')==='orphaned','deletion keeps filters');assert(el('#attachments-nav .nav-count').textContent==='2','sidebar count refreshed');assert(shell===document.querySelector('header'),'deletion keeps shell');`)
				b.Run(`el('[aria-label=Notebooks] a[href*="` + archive.ID + `" ]').click();await wait(()=>el('#main').dataset.notebook==='` + archive.ID + `'&&document.querySelectorAll('.browser-row').length===1);assert(location.pathname==='/attachments','notebook switch keeps browser');assert(!document.querySelector('.remove-orphan')&&el('.readonly-note').textContent.includes('read-only'),'read-only controls');`)
				if width == 390 || width == 1440 {
					attachmentBrowserShot(t, b, theme, "readonly", width)
				}
				b.Run(`el('[aria-label=Notebooks] a[href*="` + empty.ID + `" ]').click();await wait(()=>el('#main').dataset.notebook==='` + empty.ID + `'&&!!document.querySelector('.attachment-empty'));assert(el('.attachment-empty h2').textContent==='No attachments yet','empty notebook');assert(!document.querySelector('.browser-row'),'no cross-notebook files');assert(document.documentElement.scrollWidth<=document.documentElement.clientWidth,'empty overflow');assert(cspErrors.length===0,'CSP');`)
				if width == 390 || width == 1440 {
					attachmentBrowserShot(t, b, theme, "empty", width)
				}
				t.Logf("PASS %s %dpx: sidebar, categories, search, download, confirmation, deletion, history, notebook/read-only/empty states and alignment", theme, width)
			}
			// Storage failures during confirmation keep the current list usable.
			put(e, "attachments/old-server.md/failure.txt", "failure bytes")
			b.Navigate(server.URL + "/attachments?notebook=" + book.ID + "&category=orphaned")
			fixture.FailHead.Store(true)
			b.Run(`el('.remove-orphan').click();await wait(()=>el('#attachment-list-feedback').textContent.includes('unavailable'));assert(!el('#attachment-dialog').open,'failed confirmation remains in list');`)
			fixture.FailHead.Store(false)
			b.Run(`el('.remove-orphan').click();await wait(()=>el('#attachment-dialog').open);`)
			parent := put(e, "notes/old-server.md", "# Restored parent")
			b.Run(`el('[data-orphan-delete] button[type=submit]').click();await wait(()=>el('#attachment-delete-feedback').textContent.includes('parent note exists again'));assert(el('#attachment-dialog').open,'failure retains confirmation');assert(document.querySelector('.browser-row'),'failure retains file');`)
			if err := e.Storage.Delete(ctx, testutil.Owner+"/notes/old-server.md", parent.Validator()); err != nil {
				t.Fatal(err)
			}
			if err := e.Index(ctx, testutil.Owner+"/notes/old-server.md"); err != nil {
				t.Fatal(err)
			}
			b.Run(`el('[data-orphan-delete] button[type=submit]').click();await wait(()=>!el('#attachment-dialog').open&&!!document.querySelector('.attachment-empty'));assert(cspErrors.length===0,'retry CSP');`)
			// A dirty editor reached through HTMX must guard this new sidebar link.
			b.Navigate(server.URL + "/edit?notebook=" + book.ID + "&key=server.md")
			b.Run(`window.confirm=()=>false;el('[name=content]').value='Keep my draft';el('[name=content]').dispatchEvent(new Event('input',{bubbles:true}));el('#attachments-nav').click();await frame();assert(!!document.querySelector('#editor')&&el('[name=content]').value==='Keep my draft','attachment navigation draft guard');window.confirm=()=>true;el('#attachments-nav').click();await wait(()=>!!document.querySelector('#attachment-browser'));assert(!document.querySelector('#editor'),'accepted navigation');`)
			b.AssertNoErrors()
		}()
	}
}

func attachmentBrowserShot(t *testing.T, b *browser.Browser, theme, state string, width int) {
	t.Helper()
	b.Run(`await frame();await Promise.all(document.getAnimations().map(animation=>animation.finished.catch(()=>{})));`)
	params := map[string]any{"format": "png", "captureBeyondViewport": false}
	if state != "confirmation" {
		var layout struct {
			Size struct{ Height float64 } `json:"cssContentSize"`
		}
		if err := json.Unmarshal(b.Call("Page.getLayoutMetrics", nil), &layout); err != nil {
			t.Fatal(err)
		}
		params["captureBeyondViewport"] = true
		params["clip"] = map[string]any{"x": 0, "y": 0, "width": width, "height": layout.Size.Height, "scale": 1}
	}
	var shot struct {
		Data string `json:"data"`
	}
	if err := json.Unmarshal(b.Call("Page.captureScreenshot", params), &shot); err != nil {
		t.Fatal(err)
	}
	data, err := base64.StdEncoding.DecodeString(shot.Data)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(fmt.Sprintf("/tmp/notes-attachment-browser-%s-%s-%d.png", theme, state, width), data, 0600); err != nil {
		t.Fatal(err)
	}
}
