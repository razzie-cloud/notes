/* Browser-only design fixtures. No API calls, storage writes, or live renderer. */
(() => {
  'use strict';
  const $ = (s) => document.querySelector(s);
  const params = new URLSearchParams(location.search);
  const assetBase = new URL(document.documentElement.dataset.theme === 'dark' ? 'assets/diagrams/dark/' : 'assets/diagrams/', document.querySelector('script[src$="diagrams.js"]').src);
  const themeLink = $('[data-theme-link]');
  themeLink.search = location.search;
  const pinSVG = '<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m16 3 5 5-4 1-3 5-1 4-7-7 4-1 5-3 1-4ZM9 15l-6 6"/></svg>';
  if ($('#diagram-search')) {
    const cards = [...document.querySelectorAll('.diagram-card')];
    const filter = () => {
      const search = $('#search').value.toLowerCase().trim();
      const notebook = $('#notebook-filter').value;
      const type = $('#type-filter').value;
      cards.forEach(card => { card.hidden = Boolean((search && !card.dataset.search.includes(search)) || (notebook && card.dataset.notebook !== notebook) || (type && card.dataset.type !== type)); });
      const count = cards.filter(card => !card.hidden).length;
      $('#result-count').textContent = count;
      $('#diagram-empty').hidden = count !== 0;
      $('#library-status').textContent = `${count} sample diagrams shown`;
    };
    if ([...$('#notebook-filter').options].some(o => o.value === params.get('notebook'))) $('#notebook-filter').value = params.get('notebook');
    $('#diagram-search').addEventListener('submit', e => { e.preventDefault(); filter(); });
    $('#search').addEventListener('input', filter);
    $('#notebook-filter').addEventListener('change', filter);
    $('#type-filter').addEventListener('change', filter);
    $('#clear-filters').addEventListener('click', () => { $('#diagram-search').reset(); filter(); $('#search').focus(); });
    cards.forEach((card, rank) => {
      const pin = card.querySelector('.diagram-pin');
      pin.innerHTML = pinSVG;
      card.dataset.rank = rank;
      pin.addEventListener('click', () => {
        const pinned = pin.getAttribute('aria-pressed') !== 'true';
        pin.setAttribute('aria-pressed', String(pinned));
        pin.title = pinned ? 'Unpin diagram' : 'Pin diagram';
        [...cards].sort((a,b) => Number(b.querySelector('button').getAttribute('aria-pressed') === 'true') - Number(a.querySelector('button').getAttribute('aria-pressed') === 'true') || a.dataset.rank - b.dataset.rank).forEach(c => $('.diagram-grid').append(c));
        pin.focus();
        $('#library-status').textContent = `${pinned ? 'Pinned' : 'Unpinned'} ${card.querySelector('h2').textContent}. Preview only.`;
      });
    });
    filter();
    return;
  }
  if (!$('#diagram-source')) return;
  const samples = {
    request: {title:'Request routing',type:'Flowchart',book:'Projects',source:'flowchart LR\n    browser[Browser] -->|Request| gateway[Access gateway]\n    gateway -->|Signed identity| notes[Notes]\n    gateway -->|No session| login[Sign in]\n    login --> browser',inserts:[['Node','\n    cache[Cache]'],['Decision','\n    valid{Valid session?}'],['Connection','\n    notes --> cache'],['Group','\n    subgraph backend[Backend]\n        notes\n    end']],help:'Node: id[Label] · Decision: id{Question?} · Arrow: A -->|Label| B'},
    sequence: {title:'Notebook sign-in',type:'Sequence',book:'Projects',source:'sequenceDiagram\n    participant Browser\n    participant Gateway\n    participant Notes\n    Browser->>Notes: Open notebook\n    Notes->>Gateway: Verify identity\n    Gateway-->>Notes: Valid assertion\n    Notes-->>Browser: Notebook content',inserts:[['Participant','\n    participant Cache'],['Message','\n    Notes->>Cache: Read'],['Reply','\n    Cache-->>Notes: Result'],['Alternative','\n    alt Session expired\n        Notes-->>Browser: Sign in\n    end']],help:'Message: A->>B: Text · Reply: B-->>A: Text · Branch: alt … else … end'},
    schema: {title:'Notebook data model',type:'ER diagram',book:'Projects',source:'erDiagram\n    users ||--o{ notebooks : owns\n    notebooks ||--o{ diagrams : contains\n    users {\n        uuid id PK\n        text name\n    }\n    notebooks {\n        uuid id PK\n        uuid owner FK\n        text name\n    }\n    diagrams {\n        uuid id PK\n        uuid notebook FK\n        text source\n    }',inserts:[['Entity','\n    tags {\n        uuid id PK\n        text name\n    }'],['Relationship','\n    diagrams }o--o{ tags : uses']],help:'One-to-many: A ||--o{ B : label · Attributes: type name PK/FK'},
    state: {title:'Background job lifecycle',type:'State',book:'Projects',source:'stateDiagram-v2\n    [*] --> Queued\n    Queued --> Running: Start\n    Running --> Complete: Success\n    Running --> Retry: Failure\n    Retry --> Queued\n    Complete --> [*]',inserts:[['State','\n    state Paused'],['Transition','\n    Running --> Paused: Pause'],['Final state','\n    Paused --> [*]']],help:'Transition: A --> B: Event · Initial/final: [*]'},
    deploy: {title:'Release pipeline',type:'Flowchart',book:'Personal',source:'flowchart LR\n    push[Git push] --> build[Build & test]\n    build -->|Pass| deploy[Deploy]\n    build -->|Fail| fix[Fix build]\n    fix --> push',inserts:[['Node','\n    verify[Verify health]'],['Connection','\n    deploy --> verify']],help:'Node: id[Label] · Arrow: A -->|Label| B'},
    classes: {title:'Document model',type:'Class',book:'Personal',source:'classDiagram\n    Document <|-- Diagram\n    Notebook "1" --> "*" Diagram\n    class Document {\n        title\n        updatedAt\n    }\n    class Diagram {\n        source\n        revision\n    }\n    class Notebook {\n        name\n        diagrams\n    }',inserts:[['Class','\n    class Project {\n        name\n    }'],['Inheritance','\n    Document <|-- Project'],['Relationship','\n    Project --> Diagram']],help:'Inheritance: Parent <|-- Child · Association: A --> B · Members: class A { … }'}
  };
  let key = Object.hasOwn(samples, params.get('diagram')) ? params.get('diagram') : 'request';
  let sample = samples[key];
  let baseline;
  let saving = false;
  let dirty = false;
  let zoom = 100;
  const source = $('#diagram-source');
  const title = $('#diagram-title');
  const notebook = $('#editor-notebook');
  const snapshot = () => ({source:source.value,title:title.value,book:notebook.value,key});
  const lineNumbers = () => { $('#line-numbers').textContent = source.value.split('\n').map((_,i) => i+1).join('\n'); };
  const setStatus = (text, problem=false) => { $('#save-status').textContent = text; $('#save-status').classList.toggle('problem',problem); };
  function updateReadOnly() {
    const readonly = notebook.value === 'Team archive';
    source.readOnly = readonly; title.readOnly = readonly;
    $('#readonly-note').hidden = !readonly;
    $('#save-diagram').disabled = readonly;
    $('#suggestion-buttons').querySelectorAll('button').forEach(b => { b.disabled = readonly; });
    $('#starter-type').disabled = readonly;
    if (readonly) setStatus('Read-only notebook');
  }
  function changed() {
    lineNumbers();
    $('#editor-heading').textContent = title.value.trim() || 'Untitled diagram';
    $('#breadcrumb-title').textContent = $('#editor-heading').textContent;
    dirty = baseline !== undefined && JSON.stringify(snapshot()) !== baseline;
    if (source.value !== sample.source) $('#preview-feedback').textContent = 'Source changed · This fixed example does not update. The production editor would render your Mermaid source here.';
    else $('#preview-feedback').textContent = 'Example preview · Mermaid rendering is represented by a fixed sample.';
    setStatus(dirty ? '● Unsaved changes' : 'No unsaved changes',dirty);
  }
  function loadSample(id, fresh=false) {
    key=id; sample=samples[id];
    source.value=sample.source;
    title.value=fresh ? 'Untitled diagram' : sample.title;
    notebook.value=sample.book;
    $('#diagram-type').textContent=sample.type;
    $('#diagram-preview').src=new URL(id+'.svg',assetBase).href;
    $('#diagram-preview').alt=`Example ${sample.type.toLowerCase()}: ${sample.title}`;
    $('#syntax-example').textContent=sample.help;
    $('#suggestion-buttons').replaceChildren();
    sample.inserts.forEach(([label,text]) => {
      const button=document.createElement('button'); button.type='button'; button.textContent=label; button.title=text.trim();
      button.addEventListener('click', () => {
        if(source.readOnly) return;
        source.setRangeText(text,source.selectionStart,source.selectionEnd,'end');
        source.focus(); changed();
      });
      $('#suggestion-buttons').append(button);
    });
    changed(); updateReadOnly();
  }
  loadSample(key,params.has('new'));
  if (params.has('new')) $('#starter-label').hidden=false;
  baseline=JSON.stringify(snapshot());
  changed();
  source.addEventListener('input',changed);
  source.addEventListener('scroll', () => { $('#line-numbers').scrollTop=source.scrollTop; });
  source.addEventListener('keydown',e => {
    if(e.ctrlKey && e.code === 'Space') { e.preventDefault(); $('#suggestion-buttons button')?.focus(); }
    if(e.key === 'Tab' && !e.shiftKey && !source.readOnly) { e.preventDefault(); source.setRangeText('    ',source.selectionStart,source.selectionEnd,'end'); changed(); }
  });
  title.addEventListener('input',changed);
  notebook.addEventListener('change',()=> {changed();updateReadOnly();});
  $('#starter-type').addEventListener('change',e => { if(source.value!==sample.source) { $('#preview-feedback').textContent='Starter kept your draft. Reload the new-diagram preview to choose a different starter.'; e.target.value=key; return; } loadSample(e.target.value,true); });
  $('#open-export').addEventListener('click',()=>$('#export-dialog').showModal());
  document.querySelectorAll('[data-close]').forEach(button=>button.addEventListener('click',()=>button.closest('dialog').close()));
  const zooms=[50,75,100,125,150];
  function setZoom(value) { zoom=value; $('#preview-canvas').dataset.zoom=value; $('#zoom-level').textContent=value+'%'; }
  $('#zoom-in').addEventListener('click',()=>setZoom(zooms[Math.min(4,zooms.indexOf(zoom)+1)]));
  $('#zoom-out').addEventListener('click',()=>setZoom(zooms[Math.max(0,zooms.indexOf(zoom)-1)]));
  $('#zoom-fit').addEventListener('click',()=>setZoom(100));
  const fragmentBase=new URL('fragments/',document.querySelector('script[src$="diagrams.js"]').src);
  $('#save-diagram').addEventListener('click',async()=> {
    if (source.readOnly || saving) return;
    if (!title.value.trim()) { title.focus(); setStatus('Add a title before saving',true); return; }
    saving=true;
    const submitted=JSON.stringify(snapshot());
    const outcome=$('#save-outcome').value;
    $('#save-diagram').disabled=true;
    setStatus('Saving in preview…');
    $('#save-feedback').hidden=false;
    try {
      await htmx.ajax('GET',new URL('diagram-'+outcome+'.html',fragmentBase).href,{target:'#save-feedback',swap:'innerHTML'});
      if(outcome==='saved') {
        baseline=submitted; changed();
        if(!dirty) setStatus('✓ Saved in preview');
      } else setStatus(outcome==='offline'?'Save failed · Draft retained':'Conflict · Draft retained',true);
    } catch { setStatus('Save failed · Draft retained',true); $('#save-feedback').textContent='The preview receipt could not load. Your draft is still here. Try saving again.'; }
    finally { saving=false; $('#save-diagram').disabled=source.readOnly; }
  });
  document.addEventListener('click',e=> {
    const link=e.target.closest('a[href]');
    if (!link || link.hasAttribute('download') || link.hash==='#main' || link.target==='_blank' || e.ctrlKey || e.metaKey || e.shiftKey || e.altKey) return;
    if (dirty && !confirm('Leave this diagram and discard unsaved changes?')) e.preventDefault();
  });
  addEventListener('beforeunload',e=>{ if(dirty) {e.preventDefault();e.returnValue='';} });
  document.querySelectorAll('[data-export]').forEach(button=>button.addEventListener('click',()=> {
    const filename=(title.value.trim() || 'diagram').replace(/[^a-z0-9_-]+/gi,'-').toLowerCase();
    const link=document.createElement('a'); link.download=filename+'.'+button.dataset.export;
    let url;
    if(button.dataset.export==='mmd') { url=URL.createObjectURL(new Blob([source.value],{type:'text/plain;charset=utf-8'})); link.href=url; }
    else link.href=$('#diagram-preview').src;
    document.body.append(link); link.click(); link.remove();
    if(url) setTimeout(()=>URL.revokeObjectURL(url),1000);
    $('#export-status').textContent=button.dataset.export==='mmd'?'Downloaded current Mermaid source.':'Downloaded the fixed SVG example. It does not include source edits.';
  }));
})();
