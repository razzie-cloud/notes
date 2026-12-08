/* This document has an opaque sandbox origin and cannot fetch or navigate. */
(() => {
  'use strict';
  let busy = false;
  addEventListener('message', async event => {
    if (event.source !== parent || busy || event.data?.type !== 'notes-diagram-render') return;
    const {id, source, dark} = event.data;
    if (typeof id !== 'string' || typeof source !== 'string') return;
    busy = true;
    try {
      if (new TextEncoder().encode(source).length > 32768) throw new Error('size');
      // App-controlled configuration only. Save unfinished/unsupported source,
      // but never execute per-document configuration, CSS or external resources.
      if (/%%\{|^\s*---/m.test(source) || /(?:url\s*\(|@import|@font-face)/i.test(source)) throw new Error('configuration');
      const type=source.match(/^\s*(?:%%[^\n]*\n\s*)*(flowchart|graph|sequenceDiagram|classDiagram|stateDiagram(?:-v2)?|erDiagram|C4Context|C4Container|C4Component|C4Dynamic|C4Deployment)\b/);
      if (!type) throw new Error('type');
      mermaid.initialize({startOnLoad:false, securityLevel:'strict', htmlLabels:false, maxTextSize:32768, maxEdges:500, suppressErrorRendering:true,
        theme:'base', themeVariables:{darkMode:dark,background:dark?'#182231':'#ffffff',primaryColor:dark?'#233147':'#f4f6fb',primaryTextColor:dark?'#dfe7f3':'#26364b',primaryBorderColor:dark?'#8298b6':'#8b9bb1',lineColor:dark?'#a0afc4':'#627185',secondaryColor:dark?'#203d35':'#eef5f1',tertiaryColor:dark?'#3b3224':'#fbf2e2',fontFamily:'ui-sans-serif,system-ui,sans-serif'}, fontFamily:'ui-sans-serif,system-ui,sans-serif', flowchart:{htmlLabels:false, useMaxWidth:false},
        secure:['secure','securityLevel','startOnLoad','htmlLabels','maxTextSize','maxEdges','theme','themeVariables','themeCSS','fontFamily','flowchart','suppressErrorRendering']});
      const {svg} = await mermaid.render('diagram-'+id, source, document.getElementById('drawing'));
      const doc = new DOMParser().parseFromString(svg, 'image/svg+xml');
      // C4 uses a fixed palette with dark relationship labels, including in dark mode.
      if(type[1].startsWith('C4')) doc.documentElement.style.backgroundColor='#fff';
      doc.querySelectorAll('script,foreignObject,image,iframe,object,embed').forEach(el => el.remove());
      for (const el of doc.querySelectorAll('*')) {
        for (const attr of [...el.attributes]) {
          if (/^on/i.test(attr.name) || /href$/i.test(attr.name) && !attr.value.startsWith('#')) el.removeAttribute(attr.name);
        }
      }
      const result = new XMLSerializer().serializeToString(doc.documentElement);
      if (result.length > 2*1024*1024) throw new Error('size');
      parent.postMessage({type:'notes-diagram-result',id,svg:result},'*');
    } catch (error) {
      const message = error?.message === 'configuration' ? 'Diagram configuration and external resources are disabled.' : error?.message === 'size' ? 'Diagram exceeds the preview limit.' : error?.message === 'type' ? 'Use a flowchart, sequence, class, state, ER or C4 diagram.' : String(error?.message || 'Invalid Mermaid syntax').slice(0,1200);
      parent.postMessage({type:'notes-diagram-result',id,error:message},'*');
    } finally { document.getElementById('drawing').replaceChildren(); busy = false; }
  });
  parent.postMessage({type:'notes-diagram-ready'},'*');
})();
