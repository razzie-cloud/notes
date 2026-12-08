/* Mermaid stays in an opaque sandbox. SVG is displayed as an image, never HTML. */
(() => {
  'use strict';
  let frame, ready, readyResolve, running;
  let queue = Promise.resolve();
  let generation = 0;
  const previews = new Map();
  const dark = matchMedia('(prefers-color-scheme: dark)');
  const text = (key, values) => notesText(key, values);
  function dispose() {
    generation++;
    if (running) {clearTimeout(running.timer); running.reject(new Error(text('diagramPreviewUnavailable'))); running=null;}
    readyResolve?.(); readyResolve=null;
    for (const [el, state] of previews) {clearTimeout(state.timer); if(state.url) URL.revokeObjectURL(state.url);}
    previews.clear(); frame?.remove(); frame=null; ready=null; queue=Promise.resolve();
  }
  function renderer() {
    if (frame) return;
    ready = new Promise(resolve => {readyResolve=resolve;});
    frame=document.createElement('iframe');
    frame.className='diagram-render-frame'; frame.title=text('diagramRenderer'); frame.tabIndex=-1;
    frame.setAttribute('aria-hidden','true'); frame.setAttribute('sandbox','allow-scripts');
    frame.src='/static/diagram-render.html';
    document.body.append(frame);
  }
  addEventListener('message',event=> {
    if (!frame || event.source!==frame.contentWindow || event.origin!=='null') return;
    if (event.data?.type==='notes-diagram-ready') {readyResolve?.();readyResolve=null;return;}
    if (event.data?.type!=='notes-diagram-result' || !running || event.data.id!==running.id) return;
    const request=running;running=null;clearTimeout(request.timer);
    if (typeof event.data.svg==='string' && event.data.svg.length<=2*1024*1024) request.resolve(event.data.svg);
    else request.reject(new Error(typeof event.data.error==='string' ? event.data.error.slice(0,1200) : text('diagramPreviewUnavailable')));
  });
  function render(source, version) {
    renderer();
    const request=async()=> {
      if(version!==generation) throw new Error('obsolete');
      await Promise.race([ready,new Promise((_,reject)=>setTimeout(()=>reject(new Error(text('diagramPreviewUnavailable'))),15000))]);
      if(version!==generation) throw new Error('obsolete');
      return new Promise((resolve,reject)=> {
        const id=crypto.randomUUID();
        running={id,resolve,reject,timer:setTimeout(()=>{if(running?.id===id){running=null;reject(new Error(text('diagramPreviewUnavailable')));}},15000)};
        frame.contentWindow.postMessage({type:'notes-diagram-render',id,source,dark:dark.matches},'*');
      });
    };
    const result=queue.then(request); queue=result.catch(()=>{}); return result;
  }
  function previewStatus(el,message,error=false) {
    const status=el.id==='diagram-canvas' ? document.getElementById('diagram-preview-status') : el.querySelector('.diagram-render-status');
    if(status) {status.textContent=message; status.hidden=!message; status.classList.toggle('diagram-error',error);}
  }
  async function updatePreview(el,source) {
    const state=previews.get(el);if(!state) return;
    const version=generation, revision=++state.revision;
    state.svg=null;state.source=source;
    previewStatus(el,text('diagramRendering'));
    try {
      const svg=await render(source,version);
      if(!el.isConnected || version!==generation || revision!==state.revision) return;
      if(state.url) URL.revokeObjectURL(state.url);
      state.url=URL.createObjectURL(new Blob([svg],{type:'image/svg+xml'}));
      state.svg=svg;
      const img=el.querySelector('img');img.src=state.url;img.hidden=false;
      previewStatus(el,el.id==='diagram-canvas' ? text('livePreview') : '');
    } catch(error) {
      if(el.isConnected && version===generation && revision===state.revision) previewStatus(el,text('diagramInvalidPreview')+' '+error.message,true);
    }
  }
  const help = {
    flowchart:{syntax:'A[Label] -->|Connection| B{Decision?}', snippets:[['diagramNode','\n    cache[Cache]'],['diagramDecision','\n    valid{Valid session?}'],['diagramConnection','\n    A --> B'],['diagramGroup','\n    subgraph backend[Backend]\n        A\n    end']]},
    sequence:{syntax:'A->>B: Message · B-->>A: Reply · alt … else … end',snippets:[['diagramParticipant','\n    participant Cache'],['diagramMessage','\n    Browser->>Notes: Request'],['diagramReply','\n    Notes-->>Browser: Response'],['diagramAlternative','\n    alt Success\n        Notes-->>Browser: OK\n    else Failure\n        Notes-->>Browser: Error\n    end']]},
    class:{syntax:'Parent <|-- Child · A --> B · class A { … }',snippets:[['diagramClass','\n    class Project {\n        name\n    }'],['diagramInheritance','\n    Document <|-- Diagram'],['diagramRelationship','\n    Notebook --> Diagram']]},
    state:{syntax:'A --> B: Event · [*] --> A · B --> [*]',snippets:[['diagramState','\n    state Paused'],['diagramTransition','\n    Running --> Paused: Pause'],['diagramFinal','\n    Complete --> [*]']]},
    er:{syntax:'A ||--o{ B : label · Attributes: type name PK/FK',snippets:[['diagramEntity','\n    tags {\n        uuid id PK\n        text name\n    }'],['diagramRelationship','\n    diagrams }o--o{ tags : uses']]},
    'c4-context':{syntax:'Person(id, "Name", "Description") · System(id, "Name", "Description") · Rel(from, to, "Label")',snippets:[['diagramPerson','\n    Person(admin, "Administrator", "Manages access")'],['diagramSystem','\n    System_Ext(mail, "Email", "Delivers notifications")'],['diagramBoundary','\n    System_Boundary(cloud, "Cloud") {\n        System(files, "Files", "Stores documents")\n    }'],['diagramRelationship','\n    Rel(user, notes, "Uses", "HTTPS")']]},
    'c4-container':{syntax:'Container(id, "Name", "Technology", "Description") · ContainerDb(…) · System_Boundary(id, "Name") { … }',snippets:[['diagramContainer','\n    Container(worker, "Worker", "Go", "Processes background jobs")'],['diagramEntity','\n    ContainerDb(cache, "Cache", "Valkey", "Caches sessions")'],['diagramBoundary','\n    System_Boundary(background, "Background services") {\n        Container(queue, "Queue", "NATS", "Queues jobs")\n    }'],['diagramRelationship','\n    Rel(web, db, "Queries", "SQL")']]},
    'c4-component':{syntax:'Component(id, "Name", "Technology", "Description") · Container_Boundary(id, "Name") { … } · Rel(from, to, "Label")',snippets:[['diagramComponent','\n    Component(search, "Search", "Go", "Finds documents")'],['diagramBoundary','\n    Container_Boundary(jobs, "Background worker") {\n        Component(indexer, "Indexer", "Go", "Indexes documents")\n    }'],['diagramRelationship','\n    Rel(api, storage, "Uses")']]},
    'c4-dynamic':{syntax:'Container(id, "Name", "Technology") · RelIndex(number, from, to, "Message")',snippets:[['diagramContainer','\n    Container(worker, "Worker", "Go", "Processes background jobs")'],['diagramIndexedRelationship','\n    RelIndex(4, web, api, "Fetches saved note")']]},
    'c4-deployment':{syntax:'Deployment_Node(id, "Name", "Technology") { Container(…) } · Rel(from, to, "Label")',snippets:[['diagramDeploymentNode','\n    Deployment_Node(edge, "Edge host", "Linux") {\n        Container(proxy, "Proxy", "Caddy", "Routes requests")\n    }'],['diagramContainer','\n    Container(worker, "Worker", "Go", "Processes background jobs")'],['diagramRelationship','\n    Rel(api, db, "Queries", "SQL")']]}
  };
  function insert(source,content) {
    source.setRangeText(content,source.selectionStart,source.selectionEnd,'end');
    source.dispatchEvent(new Event('input',{bubbles:true}));source.focus();
  }
  function assistance(editor) {
    const source=editor.elements.content, type=editor.elements.diagram_type;
    const list=document.getElementById('diagram-suggestions');
    const example=help[type.value]||help.flowchart;
    document.getElementById('diagram-syntax').textContent=example.syntax;
    if(!list) return;
    list.replaceChildren();
    for(const [name,content] of example.snippets) {
      const button=document.createElement('button');button.type='button';button.textContent=text(name);button.title=content.trim();
      button.addEventListener('click',()=>insert(source,content));list.append(button);
    }
    // Reuse identifiers already present in the source; no second Mermaid parser.
    const identifiers=type.value.startsWith('c4-')
      ? /^\s*(?:Person\w*|System\w*|Container\w*|Component\w*|Boundary|Enterprise_Boundary|Deployment_Node|Node(?:_[LR])?)\(\s*([A-Za-z_]\w*)/gm
      : /(?:^|\n)\s*(?:participant\s+|class\s+|state\s+)?([A-Za-z_][\w]*)\s*(?:\[|\{|\(|--|->|$)/g;
    const ids=[...new Set([...source.value.matchAll(identifiers)].map(m=>m[1]))].filter(id=>!['end','else','flowchart','graph','classDiagram','sequenceDiagram','stateDiagram','erDiagram'].includes(id)).slice(0,8);
    for(const id of ids) {
      const button=document.createElement('button');button.type='button';button.textContent=id;
      button.addEventListener('click',()=>insert(source,id));list.append(button);
    }
  }
  function initialize() {
    const nodes=[...document.querySelectorAll('[data-diagram-preview]')];
    for(const el of nodes) {
      if(previews.has(el)) continue;
      previews.set(el,{revision:0,svg:null,url:null});void updatePreview(el,el.dataset.source||'');
    }
    const viewer=document.querySelector('[data-public-diagram]');
    if(viewer && !viewer.dataset.bound) {
      viewer.dataset.bound='true';
      viewer.querySelectorAll('[data-public-diagram-export]').forEach(button=>button.addEventListener('click',()=> {
        const canvas=viewer.querySelector('[data-diagram-preview]'),state=previews.get(canvas),kind=button.dataset.publicDiagramExport;
        if(kind==='svg' && !state?.svg) {viewer.querySelector('[data-export-status]').textContent=text('diagramExportInvalid');return;}
        const content=kind==='svg'?state.svg:canvas.dataset.source;
        const url=URL.createObjectURL(new Blob([content],{type:kind==='svg'?'image/svg+xml':'text/plain;charset=utf-8'}));
        const link=document.createElement('a');link.href=url;link.download='diagram.'+kind;document.body.append(link);link.click();link.remove();setTimeout(()=>URL.revokeObjectURL(url),1000);
        viewer.querySelector('[data-export-status]').textContent=text('diagramExported');
      }));
    }
    const editor=document.querySelector('#editor[data-diagram]');
    if(!editor || editor.dataset.diagramBound) return;
    editor.dataset.diagramBound='true';
    const source=editor.elements.content, canvas=document.getElementById('diagram-canvas');
    const starter=()=>[...document.getElementById('diagram-starters').content.querySelectorAll('[data-type]')].find(t=>t.dataset.type===editor.elements.diagram_type.value)?.dataset.source;
    let sourceEdited=editor.dataset.failed==='true' || editor.elements.etag.value!=='*' || source.value!==starter();
    function useStarter() {
      const template=starter();
      if(template===undefined) return;
      source.value=template;source.dispatchEvent(new Event('input',{bubbles:true}));sourceEdited=false;
    }
    const numbers=document.getElementById('diagram-line-numbers');
    const lines=()=>{numbers.textContent=source.value.split('\n').map((_,i)=>i+1).join('\n');};
    lines();assistance(editor);
    source.addEventListener('input',()=> {
      sourceEdited=true;
      lines();assistance(editor);
      const state=previews.get(canvas);if(!state) return;
      state.revision++;state.svg=null;clearTimeout(state.timer);
      previewStatus(canvas,text('diagramRendering'));
      state.timer=setTimeout(()=>void updatePreview(canvas,source.value),350);
    });
    source.addEventListener('scroll',()=>{numbers.scrollTop=source.scrollTop;});
    source.addEventListener('keydown',event=> {
      if(source.readOnly || editor.querySelector('fieldset').disabled) return;
      if(event.ctrlKey && event.code==='Space'){event.preventDefault();document.querySelector('#diagram-suggestions button')?.focus();}
    });
    editor.elements.diagram_type.addEventListener('change',()=> {
      if(!sourceEdited && editor.elements.etag.value==='*') useStarter();
      assistance(editor);
    });
    document.getElementById('diagram-starter')?.addEventListener('click',()=> {
      if((sourceEdited || editor.elements.etag.value!=='*') && source.value && !confirm(text('diagramReplaceSource'))) return;
      useStarter();
    });
    document.getElementById('diagram-notebook').addEventListener('change',event=> {
      if(event.target.tagName!=='SELECT') return;
      const url=new URL(editor.action);url.searchParams.set('notebook',event.target.value);editor.action=url.href;
      editor.dispatchEvent(new Event('input',{bubbles:true}));
    });
    let zoom=100;
    function zoomTo(value) {zoom=value;canvas.dataset.zoom=String(zoom);document.getElementById('diagram-zoom-level').textContent=zoom+'%';}
    document.getElementById('diagram-zoom-in').addEventListener('click',()=>zoomTo(Math.min(150,zoom+25)));
    document.getElementById('diagram-zoom-out').addEventListener('click',()=>zoomTo(Math.max(50,zoom-25)));
    document.getElementById('diagram-zoom-fit').addEventListener('click',()=>zoomTo(100));
    const dialog=document.getElementById('diagram-export-dialog');
    document.getElementById('diagram-export').addEventListener('click',()=>dialog.showModal());
    dialog.querySelector('[data-diagram-close]').addEventListener('click',()=>dialog.close());
    dialog.querySelectorAll('[data-diagram-export]').forEach(button=>button.addEventListener('click',()=> {
      const kind=button.dataset.diagramExport, state=previews.get(canvas), status=document.getElementById('diagram-export-status');
      if(kind==='svg' && (!state?.svg || state.source!==source.value)){status.textContent=text('diagramExportInvalid');return;}
      const name=(editor.elements.title.value.trim()||'diagram').replace(/[^\p{L}\p{N}_-]+/gu,'-').slice(0,100);
      const url=URL.createObjectURL(new Blob([kind==='svg'?state.svg:source.value],{type:kind==='svg'?'image/svg+xml':'text/plain;charset=utf-8'}));
      const link=document.createElement('a');link.href=url;link.download=name+'.'+kind;document.body.append(link);link.click();link.remove();setTimeout(()=>URL.revokeObjectURL(url),1000);
      status.textContent=text('diagramExported');
    }));
  }
  document.addEventListener('submit',event=>{if(event.target.matches('[data-diagram-delete]')&&!confirm(text('diagramConfirmDelete')))event.preventDefault();});
  document.addEventListener('change',event=>{if(event.target.closest('#editor[data-diagram]'))event.target.dispatchEvent(new Event('input',{bubbles:true}));});
  document.addEventListener('htmx:beforeCleanupElement',event=>{if(['app-layout','public-content'].includes(event.detail.elt.id))dispose();});
  for(const name of ['htmx:afterSwap','htmx:historyRestore'])document.addEventListener(name,initialize);
  dark.addEventListener('change',()=>{for(const [el,state]of previews)void updatePreview(el,state.source);});
  initialize();
})();
