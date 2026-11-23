//go:build ignore

// Run from notes/: CHROMIUM_EXECUTABLE_PATH=/usr/bin/brave go run tests/attachments-mockup-browser.go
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
	var failRemoval atomic.Bool
	fixtureDir, err := os.MkdirTemp("", "notes-attachments-selection-")
	check(err)
	defer os.RemoveAll(fixtureDir)
	files := []string{filepath.Join(fixtureDir, "first.txt"), filepath.Join(fixtureDir, "second.txt"), filepath.Join(fixtureDir, "third.txt")}
	for _, file := range files {
		check(os.WriteFile(file, []byte("Local selection fixture; never uploaded."), 0600))
	}
	for _, theme := range []string{"light", "dark"} {
		func() {
			b := browser.Start(func(r browser.Request) browser.Response {
				if strings.HasPrefix(r.URL, "chrome-extension://") {
					return browser.Response{Status: 204}
				}
				mu.Lock()
				requests++
				if !strings.HasPrefix(r.URL, server.URL+"/") || r.Method != "GET" || r.PostData != "" || strings.Contains(r.URL, "?") {
					bad = append(bad, r.Method+" "+r.URL)
				}
				mu.Unlock()
				if !strings.HasPrefix(r.URL, server.URL+"/") {
					return browser.Response{Status: 403}
				}
				if failReceipt.Load() && strings.HasSuffix(r.URL, "attachments-saved.html") {
					return browser.Response{Status: 503, Type: "text/plain", Body: []byte("Intentional fixture failure")}
				}
				if failRemoval.Load() && strings.HasSuffix(r.URL, "attachments-removed.html") {
					return browser.Response{Status: 503, Type: "text/plain", Body: []byte("Intentional removal failure")}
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
			b.Call("Page.addScriptToEvaluateOnNewDocument", map[string]any{"source": `window.cspErrors=[];window.consoleErrors=[];addEventListener('securitypolicyviolation',e=>cspErrors.push(e.violatedDirective));const originalError=console.error;console.error=(...args)=>{consoleErrors.push(args.join(' '));originalError(...args)};`})
			prefix := ""
			if theme == "dark" {
				prefix = "dark/"
			}
			for _, page := range []string{"attachments.html", "attachments-new.html"} {
				for _, width := range []int{320, 390, 768, 1440} {
					b.Viewport(width, 1000)
					b.Navigate(server.URL + "/notes/docs/mockups/" + prefix + page)
					b.Run(`await wait(()=>window.htmx&&el('#save-note'));assert(document.querySelectorAll('h1').length===1,'one heading');assert(el('#attachment-files').multiple,'multiple selection');assert(visible(el('.account-link')),'mobile account');assert(el('.brand-mark').naturalWidth===256,'logo');assert([...document.images].every(img=>img.complete&&img.naturalWidth),'loaded assets');assert(document.documentElement.scrollWidth<=innerWidth,'initial overflow');const count=el('.notebooks-heading .nav-count').getBoundingClientRect(),heading=el('.notebooks-heading h2').getBoundingClientRect();assert(Math.abs(count.y+count.height/2-heading.y-heading.height/2)<2,'sidebar heading alignment');`)
					if page == "attachments-new.html" {
						b.Run(`assert(visible(el('#empty-attachments')),'new empty state');el('#note-title').value='A new note';el('#note-content').value='Keep this draft';`)
						if width == 1440 || width == 390 {
							screenshot(b, prefix, "attachments-new-empty", width, root)
						}
						b.Run(`el('#sample-files').click();assert(el('#pending-count').textContent==='3','new note queue before save');`)
					}
					if width == 390 || width == 1440 {
						if width == 1440 {
							screenshot(b, prefix, strings.TrimSuffix(page, ".html")+"-page", width, root)
						}
						screenshot(b, prefix, strings.TrimSuffix(page, ".html"), width, root)
					}
					b.Run(`window.expectedIcon=el('#pending-list .file-symbol').outerHTML;window.filenameX=el('#pending-list .file-copy').getBoundingClientRect().x;for(const row of document.querySelectorAll('#saved-list .attachment-row')){const icon=row.querySelector('.file-symbol');assert(icon&&icon.outerHTML===expectedIcon,'matching attached icon');const symbol=icon.getBoundingClientRect(),copy=row.querySelector('.file-copy').getBoundingClientRect();assert(Math.abs(copy.y+copy.height/2-symbol.y-symbol.height/2)<2,'attached icon centered');assert(Math.abs(copy.x-filenameX)<2,'pending and attached filename alignment');}`)
					if page == "attachments.html" {
						b.Run(`assert(document.querySelectorAll('#saved-list [data-remove-attached]').length===2,'already attached removal controls');for(const row of document.querySelectorAll('#saved-list .attachment-row')){const copy=row.querySelector('.file-copy').getBoundingClientRect(),remove=row.querySelector('button').getBoundingClientRect();assert(remove.height>=44&&copy.right<=remove.left,'attached remove target and overlap');assert(Math.abs(copy.y+copy.height/2-remove.y-remove.height/2)<2,'attached remove alignment');}window.draftBeforeRemove=el('#note-content').value;el('[aria-label="Remove recovery-checklist.md"]').focus();`)
						enter(b)
						b.Run(`await wait(()=>el('#saved-count').textContent==='1');assert(el('#note-content').value===draftBeforeRemove,'attached removal retains draft');assert(el('#pending-count').textContent==='3','attached removal preserves queue');assert(document.activeElement===el('#saved-list button'),'attached removal focus');`)
					}
					b.Run(`assert(el('#pending-count').textContent==='3','initial sample queue');el('#sample-files').click();assert(el('#pending-count').textContent==='6','append selection');el('#pending-list button').click();assert(el('#pending-count').textContent==='5','single removal');assert(document.activeElement.matches('#pending-list button'),'focus after remove');const value=el('#note-content').value;el('[data-theme-link]').click();assert(el('#note-content').value===value&&el('#pending-count').textContent==='5','theme retains draft and files');el('[data-theme-link]').click();for(const row of document.querySelectorAll('#pending-list li')){const copy=row.querySelector('.file-copy').getBoundingClientRect(),symbol=row.querySelector('.file-symbol').getBoundingClientRect(),button=row.querySelector('button').getBoundingClientRect();assert(button.height>=44,'remove touch target');if(innerWidth>760){const state=row.querySelector('.file-state').getBoundingClientRect();assert(Math.abs(copy.y+copy.height/2-state.y-state.height/2)<2,'state baseline');assert(Math.abs(copy.y+copy.height/2-symbol.y-symbol.height/2)<2,'file icon alignment');}assert(copy.right<=button.left+1,'filename and remove overlap');}assert(document.documentElement.scrollWidth<=innerWidth,'queued overflow');`)
					// Real native file inputs append across selections, including after a canceled chooser.
					var doc struct {
						Root struct {
							NodeID int `json:"nodeId"`
						} `json:"root"`
					}
					check(json.Unmarshal(b.Call("DOM.getDocument", nil), &doc))
					var input struct {
						NodeID int `json:"nodeId"`
					}
					check(json.Unmarshal(b.Call("DOM.querySelector", map[string]any{"nodeId": doc.Root.NodeID, "selector": "#attachment-files"}), &input))
					b.Call("Page.setInterceptFileChooserDialog", map[string]any{"enabled": true})
					b.Run(`window.chooserOpens=0;const input=el('#attachment-files'),open=input.click.bind(input);input.click=()=>{chooserOpens++;open()};el('#add-files').focus();`)
					enter(b)
					b.Run(`assert(chooserOpens===1,'keyboard opens native chooser: '+chooserOpens);`)
					b.Call("Page.setInterceptFileChooserDialog", map[string]any{"enabled": false})
					b.Call("DOM.setFileInputFiles", map[string]any{"nodeId": input.NodeID, "files": files[:2]})
					b.Call("DOM.setFileInputFiles", map[string]any{"nodeId": input.NodeID, "files": []string{}})
					b.Call("DOM.setFileInputFiles", map[string]any{"nodeId": input.NodeID, "files": files[2:]})
					b.Run(`assert(el('#pending-count').textContent==='8','native repeated selections');assert(el('#attachment-files').files.length===0,'input reset for reselection');const transfer=new DataTransfer();transfer.items.add(new File([''], 'first.txt'));el('#attachment-files').files=transfer.files;el('#attachment-files').dispatchEvent(new Event('change'));assert(el('#pending-count').textContent==='8'&&visible(el('#file-warning')),'duplicate filename handling');for(const name of ['first.txt','second.txt','third.txt'])el('[aria-label="Remove '+name+'"]').click();assert(el('#pending-count').textContent==='5','remove individual native files');el('#file-warning').hidden=true;`)
					b.Run(`for(const row of document.querySelectorAll('#pending-list li')){const copy=row.querySelector('.file-copy').getBoundingClientRect(),button=row.querySelector('button').getBoundingClientRect();if(innerWidth>760)assert(Math.abs(copy.y+copy.height/2-button.y-button.height/2)<2,'remove alignment');}const head=el('.attachment-heading h2').getBoundingClientRect(),add=el('#add-files').getBoundingClientRect();assert(Math.abs(head.y+head.height/2-add.y-add.height/2)<2,'attachment heading/action alignment');const save=el('#save-note').getBoundingClientRect(),all=el('.save-actions a').getBoundingClientRect();assert(Math.abs(save.y+save.height/2-all.y-all.height/2)<2,'save action alignment');`)
					b.Run(`el('#save-note').click();await wait(()=>visible(el('#upload-progress')));assert(el('#add-files').disabled&&el('#save-note').disabled&&el('#editor-fields').disabled,'save locks controls');await wait(()=>el('#upload-bar').value>0);assert(el('#upload-percent').textContent.endsWith('%'),'visible percent');assert(el('#upload-bar').value>=0&&el('#upload-bar').value<=100,'bounded progress');`)
					b.Run(`assert([...document.querySelectorAll('[data-remove-attached]')].every(button=>button.disabled),'attached removal locked during save');`)
					if page == "attachments.html" && (width == 390 || width == 1440) {
						b.Run(`await wait(()=>el('#upload-bar').value>=35);`)
						screenshot(b, prefix, "attachments-progress", width, root)
					}
					b.Run(`await wait(()=>!!document.querySelector('[data-save-result=success]'));assert(!visible(el('#pending-section')),'saved queue clears');assert(!el('#save-note').disabled,'save unlocked');assert(document.activeElement===el('#save-feedback'),'receipt focus');assert(el('#saved-list').textContent.includes('disk-layout-2.csv'),'uploaded files attached');assert(cspErrors.length===0,'CSP');assert(consoleErrors.length===0,'console errors');assert(document.documentElement.scrollWidth<=innerWidth,'save overflow');`)
					b.Run(`assert(document.querySelectorAll('#saved-list [data-remove-attached]').length===Number(el('#saved-count').textContent),'newly saved files have Remove');assert(document.querySelectorAll('#saved-list .file-symbol').length===Number(el('#saved-count').textContent),'newly saved files have icons');for(const icon of document.querySelectorAll('#saved-list .file-symbol'))assert(icon.outerHTML===expectedIcon,'newly saved matching icon');window.attachedBeforeRemove=Number(el('#saved-count').textContent);el('[aria-label="Remove disk-layout-2.csv"]').click();await wait(()=>Number(el('#saved-count').textContent)===attachedBeforeRemove-1);assert(!el('#saved-list').textContent.includes('disk-layout-2.csv'),'newly saved removal');`)
					fmt.Printf("PASS %s %s %dpx\n", theme, page, width)
				}
			}
			b.Viewport(320, 1000)
			b.Navigate(server.URL + "/notes/docs/mockups/" + prefix + "attachments-new.html")
			b.Run(`const transfer=new DataTransfer();window.longName='a-very-long-attachment-name-'.repeat(7)+'.txt';window.htmlName='<img src=x onerror=alert(1)>.txt';for(const name of [longName,htmlName,'empty.txt'])transfer.items.add(new File([],name));el('#attachment-files').files=transfer.files;el('#attachment-files').dispatchEvent(new Event('change'));assert(el('#pending-count').textContent==='3','zero-byte queue');assert(el('#pending-size').textContent==='0 B total','zero-byte size');assert(el('#pending-list').textContent.includes(htmlName)&&!el('#pending-list').querySelector('img'),'filename is text');assert(document.documentElement.scrollWidth<=innerWidth,'long name mobile overflow');el('[aria-label="Remove '+longName+'"]').focus();`)
			enter(b)
			b.Run(`assert(el('#pending-count').textContent==='2','keyboard removal');while(el('#pending-list button')){el('#pending-list button').click();if(!document.querySelector('#pending-list button'))break;}assert(document.activeElement===el('#add-files'),'last removal focus');assert(visible(el('#empty-attachments')),'queue returns to empty');`)
			// Check a fresh new note can also save with no attachments selected.
			b.Run(`el('#note-content').value='A note without attachments';el('#save-note').focus();`)
			enter(b)
			b.Run(`await wait(()=>!!document.querySelector('[data-save-result=success]'));assert(!visible(el('#upload-progress')),'no upload progress for empty queue');`)
			b.Viewport(1440, 1000)
			b.Navigate(server.URL + "/notes/docs/mockups/" + prefix + "attachments-new.html")
			b.Run(`el('#note-content').value='Preserve my draft';el('#note-title').value='New note with interrupted attachments';el('#sample-files').click();el('#save-outcome').value='upload-failed';el('#save-note').click();await wait(()=>!!document.querySelector('[data-save-result=upload-failed]'));assert(el('#pending-count').textContent==='3','failed upload retains list');assert(el('#pending-list .file-state').textContent==='Uploaded','completed file retained');assert(el('#note-content').value==='Preserve my draft','draft retained');assert(el('#pending-list').textContent.includes('Retry needed'),'failed file visible');assert(el('#save-note').textContent==='Save changes','new note exists after partial upload');`)
			screenshot(b, prefix, "attachments-interrupted", 1440, root)
			b.Run(`el('#save-note').click();await wait(()=>visible(el('#upload-progress')));assert(el('#upload-label').textContent==='Uploading 1 of 2','retry skips uploaded files');await wait(()=>!!document.querySelector('[data-save-result=success]'));assert(el('#saved-count').textContent==='3','retry has no duplicate attachments');el('#sample-files').click();el('#save-outcome').value='conflict';el('#save-note').click();await wait(()=>!!document.querySelector('[data-save-result=conflict]'));assert(el('#pending-count').textContent==='3','conflict retains files');assert([...document.querySelectorAll('.file-state')].every(e=>e.textContent==='Pending'),'conflict uploads nothing');assert(el('#note-content').value==='Preserve my draft','conflict retains draft');el('#save-outcome').value='success';el('#save-note').click();await wait(()=>!!document.querySelector('[data-save-result=success]'));`)
			// Fail only the static receipt; preserve state and permit a subsequent save.
			failReceipt.Store(true)
			b.Run(`el('#save-note').click();await wait(()=>el('#save-feedback').textContent.includes('could not load'));assert(!el('#save-note').disabled,'receipt failure unlocks');assert(el('#note-content').value==='Preserve my draft','receipt failure draft');`)
			failReceipt.Store(false)
			b.Run(`consoleErrors=[];el('#save-note').click();await wait(()=>!!document.querySelector('[data-save-result=success]'));assert(cspErrors.length===0,'final CSP');assert(consoleErrors.length===0,'final console');`)
			failRemoval.Store(true)
			b.Run(`el('#sample-files').click();window.pendingBeforeRemove=el('#pending-count').textContent;window.savedBeforeRemove=el('#saved-count').textContent;el('#saved-list button').click();await wait(()=>el('#file-warning').textContent.includes('could not remove'));assert(el('#saved-count').textContent===savedBeforeRemove,'failed removal retains attachment');assert(el('#pending-count').textContent===pendingBeforeRemove&&el('#note-content').value==='Preserve my draft','failed removal preserves draft and queue');assert(!el('#saved-list button').disabled&&!el('#save-note').disabled,'failed removal unlocks retry');`)
			failRemoval.Store(false)
			b.Run(`consoleErrors=[];el('#saved-list button').click();await wait(()=>Number(el('#saved-count').textContent)===Number(savedBeforeRemove)-1);assert(!visible(el('#file-warning')),'removal retry clears warning');assert(el('#pending-count').textContent===pendingBeforeRemove,'removal retry retains pending files');while(document.querySelector('#saved-list button')){const count=el('#saved-count').textContent;el('#saved-list button').click();await wait(()=>el('#saved-count').textContent!==count);}assert(!visible(el('#saved-section')),'last attached removal hides empty section');assert(document.activeElement===el('#add-files'),'last attached removal focus');assert(cspErrors.length===0&&consoleErrors.length===0,'removal retry browser errors');`)
			b.AssertNoErrors()
			fmt.Printf("PASS %s interrupted new-note upload, retry, conflict, receipt failure/retry, attached removal/failure/retry\n", theme)
		}()
	}
	mu.Lock()
	defer mu.Unlock()
	if len(bad) > 0 {
		panic(strings.Join(bad, "\n"))
	}
	fmt.Printf("PASS %d local GET requests; no submitted form values or file contents\n", requests)
}

func enter(b *browser.Browser) {
	for _, event := range []string{"keyDown", "keyUp"} {
		params := map[string]any{"type": event, "key": "Enter", "code": "Enter", "windowsVirtualKeyCode": 13}
		if event == "keyDown" {
			params["text"] = "\r"
		}
		b.Call("Input.dispatchKeyEvent", params)
	}
}

func screenshot(b *browser.Browser, prefix, name string, width int, root string) {
	params := map[string]any{"format": "png", "captureBeyondViewport": false}
	if strings.HasSuffix(name, "-page") {
		var layout struct {
			Size struct{ Width, Height float64 } `json:"cssContentSize"`
		}
		check(json.Unmarshal(b.Call("Page.getLayoutMetrics", nil), &layout))
		params["captureBeyondViewport"] = true
		params["clip"] = map[string]any{"x": 0, "y": 0, "width": layout.Size.Width, "height": layout.Size.Height, "scale": 1}
	} else if strings.Contains(name, "progress") || strings.Contains(name, "interrupted") {
		b.Run(`el('.save-area').scrollIntoView({block:'end'});await frame();`)
	} else {
		b.Run(`el('.editor-bottom').scrollIntoView({block:'center'});await frame();`)
	}
	var result struct {
		Data string `json:"data"`
	}
	check(json.Unmarshal(b.Call("Page.captureScreenshot", params), &result))
	data, err := base64.StdEncoding.DecodeString(result.Data)
	check(err)
	device := "desktop"
	if width < 768 {
		device = "mobile"
	}
	check(os.WriteFile(filepath.Join(root, "notes/docs/mockups", prefix, name+"-"+device+".png"), data, 0644))
}
