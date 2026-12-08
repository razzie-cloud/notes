"use strict";
// Navigation swaps the notebook context and sidebar together. Keep one set of
// browser listeners while editor instances, previews and requests come and go.
(() => {
  document.addEventListener("click", event => {
    if (event.target.closest("[data-open-book-removal]")) document.getElementById("book-removal-dialog").showModal();
    if (event.target.closest("[data-close-book-removal]")) document.getElementById("book-removal-dialog").close();
  });
  let state;
  const navigationConsent = new WeakMap();
  let lastPosition = -1;
  try { lastPosition = Number(sessionStorage.getItem("notes-history-position") ?? -1); } catch {}
  // Native save/upload redirects create a new document and an entry with no
  // state. Continue the tab's position sequence so cancellation can still find
  // the entry on the correct side of earlier HTMX pages.
  let position = Number.isInteger(history.state?.notesPosition) ? history.state.notesPosition : lastPosition + 1;
  let currentURL = location.href;
  let rendered = { position, url: currentURL };
  let returning = false;
  let historyConsent;
  let pendingHistory;
  let generation = 0;
  function rememberPosition() {
    history.replaceState({ ...history.state, notesPosition: position }, "", location.href);
    try { sessionStorage.setItem("notes-history-position", String(position)); } catch {}
  }
  rememberPosition();
  function discardDraft() {
    if (state?.busy) return false;
    return !state?.dirty || window.confirm(notesText("discardDraft"));
  }
  function revision() { return state?.dirty || state?.busy ? state.revision : null; }
  function stopPreview() {
    if (!state) return;
    clearTimeout(state.timer);
    state.pending?.abort();
  }
  function initialize() {
    const editor = document.getElementById("editor");
    // A native explicit save renders its result at the POST URL. Give that
    // editor a reloadable GET URL before it becomes an HTMX history entry.
    if (editor && ["/save", "/diagrams/save"].includes(location.pathname)) {
      const url = new URL(editor.dataset.diagram ? "/diagrams/edit" : "/edit", location.href);
      url.search = new URLSearchParams({ notebook: document.getElementById("main").dataset.notebook, key: editor.elements.key.value });
      history.replaceState(history.state, "", url);
      currentURL = location.href;
      rendered = { position, url: currentURL };
    }
    if (state?.editor !== editor) {
      stopPreview();
      state?.operation?.abort();
      state?.xhr?.abort();
      state = editor ? { editor, dirty: editor.dataset.failed === "true", noteDirty: editor.dataset.failed === "true", revision: 0, files: [], notebook: document.getElementById("main").dataset.notebook } : null;
    }
  }

  const byID = id => document.getElementById(id);
  const decimal = new Intl.NumberFormat(document.documentElement.lang, {minimumFractionDigits: 1, maximumFractionDigits: 1, useGrouping: false});
  const fileSize = bytes => bytes < 1024 ? `${bytes} B` : bytes < 1048576 ? `${decimal.format(bytes / 1024)} KB` : `${decimal.format(bytes / 1048576)} MB`;
  function fileIcon() { return byID("attachment-icon").content.firstElementChild.cloneNode(true); }
  function feedback(message, warning = true) {
    const notice = document.createElement("div");
    notice.className = warning ? "notice warning" : "notice";
    notice.textContent = message;
    byID("save-feedback").replaceChildren(notice);
    byID("save-feedback").focus({ preventScroll: true });
    byID("save-feedback").scrollIntoView({ block: "nearest" });
  }
  function saveLabel(label) {
    byID("save-note").setAttribute("aria-label", label);
    byID("save-note").title = label;
  }
  function renderFiles(active) {
    if (state !== active) return;
    if (active.editor.dataset.diagram) {
      if (byID("save-note")) saveLabel(notesText(active.busy ? "saving" : "saveDiagram"));
      if (!active.busy) byID("draft-status").textContent = notesText(active.noteDirty ? "unsavedChanges" : "explicitSaveDiagram");
      return;
    }
    if (!byID("pending-list")) return;
    byID("pending-list").replaceChildren();
    for (const item of active.files) {
      const row = document.createElement("li");
      row.className = "attachment-row";
      row.innerHTML = '<div class="file-copy"><p></p><small></small></div><span class="badge file-state"></span><button type="button" class="text-button"></button>';
      row.prepend(fileIcon());
      row.querySelector("p").textContent = item.file.name;
      row.querySelector("small").textContent = fileSize(item.file.size);
      const badge = row.querySelector(".file-state");
      badge.textContent = notesText(item.result ? "uploaded" : item.status);
      badge.classList.add(item.result ? "green" : "amber");
      const remove = row.querySelector("button");
      remove.textContent = notesText("remove");
      remove.setAttribute("aria-label", notesText("removeFile", {name: item.file.name}));
      remove.hidden = !!item.result;
      remove.disabled = !!active.busy;
      remove.addEventListener("click", () => {
        const index = active.files.indexOf(item);
        active.files.splice(index, 1);
        active.dirty = active.noteDirty || active.files.length > 0;
        active.revision++;
        renderFiles(active);
        const buttons = [...byID("pending-list").querySelectorAll("button:not([hidden])")];
        (buttons[Math.min(index, buttons.length - 1)] || byID("add-files")).focus();
        byID("queue-announcement").textContent = notesText("removedPending", {name: item.file.name});
      });
      byID("pending-list").append(row);
    }
    byID("pending-section").hidden = active.files.length === 0;
    byID("pending-count").textContent = active.files.length;
    byID("queue-title").textContent = active.files.some(item => item.result) ? notesText("uploadList") : notesText("pendingUpload");
    byID("pending-size").textContent = notesText("totalSize", {size: fileSize(active.files.reduce((sum, item) => sum + item.file.size, 0))});
    const attached = byID("saved-list").children.length;
    byID("saved-count").textContent = attached;
    byID("saved-section").hidden = attached === 0;
    byID("empty-attachments").hidden = attached > 0 || active.files.length > 0;
    if (byID("save-note")) saveLabel(active.busy === "save" ? notesText("saving") : active.editor.elements.etag.value === "*" ? notesText("createNote") : notesText("saveChanges"));
    const pending = active.files.filter(item => !item.result).length;
    if (!active.busy) byID("draft-status").textContent = active.files.length
      ? notesText(pending === 1 ? "unsavedFile" : "unsavedFiles", {count: pending})
      : active.noteDirty ? notesText("unsavedChanges") : notesText("explicitSave");
  }
  function busy(active, kind) {
    active.busy = kind;
    active.revision++;
    byID("editor-fields").disabled = !!kind;
    for (const selector of ["#add-files", "#attachment-files", "#save-note", "#delete-object", "#saved-list button"]) {
      for (const control of document.querySelectorAll(selector)) control.disabled = !!kind;
    }
    active.editor.setAttribute("aria-busy", String(!!kind));
    renderFiles(active);
  }
  function contentURL(active, kind, key) {
    const url = new URL(`/v1/${kind}/` + key.split("/").map(encodeURIComponent).join("/"), location.origin);
    url.searchParams.set("notebook", active.notebook);
    return url.href;
  }
  function requestError(status, upload = false) {
    if (!upload && state?.editor.dataset.diagram) {
      if (status === 412) return notesText("diagramRemoteChange");
      if (status === 401) return notesText("diagramSessionUnverified");
      if (status === 403) return notesText("diagramReadOnly");
      return notesText("diagramSaveFailed");
    }
    if (status === 401) return notesText("sessionDraftUnverified");
    if (status === 403) return notesText("accessUnavailable");
    if (status === 412) return upload ? notesText("attachmentExists") : notesText("remoteChange");
    if (status === 413) return upload ? notesText("attachmentTooLarge") : notesText("noteTooLarge");
    return upload ? notesText("uploadFailed") : notesText("saveFailed");
  }
  async function saveNote(active) {
    const data = new URLSearchParams(new FormData(active.editor));
    const response = await fetch(active.editor.action, { method: "POST", body: data, headers: { Accept: "application/json" }, redirect: "error", signal: AbortSignal.any([active.operation.signal, AbortSignal.timeout(65000)]) });
    const result = response.headers.get("Content-Type")?.includes("application/json") ? await response.json() : null;
    if (!response.ok) throw new Error(result?.message || requestError(response.status));
    if (result?.key !== active.editor.elements.key.value || !result.etag || typeof result.front_matter !== "string") throw new Error(requestError(0));
    if (state !== active) throw new Error(requestError(0));
    active.editor.elements.etag.value = result.etag;
    active.editor.elements.front_matter.value = result.front_matter;
    active.editor.elements.key.readOnly = true;
    if (active.editor.dataset.diagram && byID("diagram-notebook")) byID("diagram-notebook").disabled = true;
    active.noteDirty = false;
    active.notebook = new URL(active.editor.action).searchParams.get("notebook");
    const share = document.querySelector('[data-share-object]');
    if (share) {
      share.href = '/shares?' + new URLSearchParams({notebook: active.notebook, key: result.key});
      share.hidden = false;
    }
    const deletion = byID("editor-delete");
    if (deletion) {
      deletion.action = (active.editor.dataset.diagram ? "/diagrams/delete?" : "/delete?") + new URLSearchParams({notebook: active.notebook});
      deletion.elements.key.value = result.key;
      deletion.elements.etag.value = result.etag;
      byID("delete-object").hidden = false;
    }
    const download = document.querySelector('[data-editor-export]');
    if (download) {
      download.href = contentURL(active, "notes", result.key);
      download.download = result.key.split("/").pop();
      download.hidden = false;
    }
    document.querySelector('[data-editor-cancel]').href = (active.editor.dataset.diagram ? "/diagrams?" : "/?") + new URLSearchParams({notebook: active.notebook});
    const url = new URL(active.editor.dataset.diagram ? "/diagrams/edit" : "/edit", location.href);
    url.search = new URLSearchParams({ notebook: active.notebook, key: result.key });
    history.replaceState(history.state, "", url);
    currentURL = location.href;
    rendered = { position, url: currentURL };
    document.querySelector(".page-heading h1").textContent = active.editor.dataset.diagram ? active.editor.elements.title.value : notesText("editNote");
    document.querySelector('nav[aria-label="breadcrumb"] li:last-child').textContent = active.editor.dataset.diagram ? active.editor.elements.title.value : notesText("editNote");
    const title = active.editor.elements.title.value.trim();
    document.title = title ? notesText("noteTitle", {title}) : notesText("appTitle");
  }
  function uploadFile(active, item, progress) {
    return new Promise((resolve, reject) => {
      const xhr = new XMLHttpRequest();
      active.xhr = xhr;
      const key = active.editor.elements.key.value + "/" + item.file.name;
      const url = contentURL(active, "attachments", key);
      xhr.open("PUT", url);
      xhr.timeout = 65000;
      xhr.responseType = "json";
      xhr.setRequestHeader("Accept", "application/json");
      xhr.setRequestHeader("Content-Type", "application/octet-stream");
      xhr.setRequestHeader("If-None-Match", "*");
      xhr.upload.addEventListener("progress", event => { if (event.lengthComputable) progress(event.loaded); });
      xhr.addEventListener("load", () => {
        if (xhr.status >= 200 && xhr.status < 300 && xhr.responseURL === url && xhr.response?.key === key && xhr.response?.etag) resolve(xhr.response);
        else reject(new Error(requestError(xhr.status, true)));
      });
      for (const event of ["error", "timeout", "abort"]) xhr.addEventListener(event, () => reject(new Error(notesText("uploadInterrupted"))));
      xhr.send(item.file);
    });
  }
  function attachFile(active, item) {
    const row = document.createElement("div");
    row.className = "attachment-row";
    row.dataset.filename = item.file.name;
    const copy = document.createElement("div");
    copy.className = "file-copy";
    copy.innerHTML = '<p><a download></a></p><small></small>';
    copy.querySelector("a").href = contentURL(active, "attachments", item.result.key);
    copy.querySelector("a").textContent = item.file.name;
    copy.querySelector("small").textContent = fileSize(item.file.size);
    const form = document.createElement("form");
    form.method = "post";
    form.action = "/attachments/delete?" + new URLSearchParams({ notebook: active.notebook });
    form.setAttribute("data-attachment-form", "");
    for (const [name, value] of Object.entries({ note: active.editor.elements.key.value, key: item.result.key, etag: item.result.etag })) {
      const field = document.createElement("input");
      field.type = "hidden"; field.name = name; field.value = value;
      form.append(field);
    }
    const remove = document.createElement("button");
    remove.type = "submit";
    remove.className = "text-button";
    remove.textContent = notesText("remove");
    remove.setAttribute("aria-label", notesText("removeFile", {name: item.file.name}));
    form.append(remove);
    row.append(fileIcon(), copy, form);
    byID("saved-list").append(row);
  }
  async function saveEditor(active) {
    if (active.busy || !byID("save-note")) return;
    active.operation = new AbortController();
    // FormData must include the enabled fields before the save locks the editor.
    const saving = saveNote(active);
    busy(active, "save");
    byID("save-feedback").replaceChildren();
    byID("draft-status").textContent = notesText("savingNote");
    let current;
    let saved = false;
    try {
      await saving;
      saved = true;
      if (active.editor.dataset.diagram) {
        active.dirty = false;
        feedback(notesText("diagramSaved"), false);
        return;
      }
      const remaining = active.files.filter(item => !item.result);
      const total = remaining.reduce((sum, item) => sum + Math.max(1, item.file.size), 0);
      let completed = 0;
      byID("upload-progress").hidden = remaining.length === 0;
      byID("draft-status").textContent = remaining.length ? notesText("uploadingAttachments") : notesText("finishingSave");
      for (const [index, item] of remaining.entries()) {
        current = item;
        item.status = "uploading";
        renderFiles(active);
        byID("upload-label").textContent = notesText("uploadingPosition", {position: index + 1, count: remaining.length});
        byID("upload-detail").textContent = item.file.name;
        const progress = loaded => {
          if (state !== active) return;
          const percent = Math.min(index === remaining.length - 1 && item.result ? 100 : 99, Math.floor((completed + Math.min(Math.max(1, item.file.size), loaded)) / total * 100));
          byID("upload-bar").value = percent;
          byID("upload-bar").textContent = `${percent}%`;
          byID("upload-percent").textContent = `${percent}%`;
        };
        progress(0);
        item.result = await uploadFile(active, item, progress);
        progress(Math.max(1, item.file.size));
        completed += Math.max(1, item.file.size);
      }
      if (state !== active) return;
      for (const item of active.files) attachFile(active, item);
      for (const image of byID("markdown-preview").querySelectorAll("img")) image.src = image.src;
      active.files = [];
      active.dirty = false;
      feedback(notesText("saved"), false);
    } catch (error) {
      if (state !== active) return;
      if (current && !current.result) current.status = "retry";
      active.dirty = true;
      active.noteDirty ||= !saved;
      const message = error instanceof TypeError ? requestError(0) : error.message;
      feedback(saved ? notesText("partialSave", {message}) : message);
    } finally {
      if (state === active) {
        active.xhr = null;
        active.operation = null;
        if (byID("upload-progress")) byID("upload-progress").hidden = true;
        busy(active, false);
      }
    }
  }
  async function removeAttachment(active, form) {
    if (active.busy) return;
    const data = new URLSearchParams(new FormData(form));
    active.operation = new AbortController();
    busy(active, "remove");
    byID("draft-status").textContent = notesText("removing");
    let focus;
    try {
      const response = await fetch(form.action, { method: "POST", body: data, headers: { Accept: "application/json" }, redirect: "error", signal: AbortSignal.any([active.operation.signal, AbortSignal.timeout(65000)]) });
      if (response.status !== 204) throw new Error(requestError(response.status, true));
      if (state !== active) return;
      const row = form.closest(".attachment-row");
      const index = [...row.parentElement.children].indexOf(row);
      const name = row.dataset.filename;
      row.remove();
      const buttons = [...byID("saved-list").querySelectorAll("button")];
      focus = buttons[Math.min(index, buttons.length - 1)] || byID("add-files");
      byID("queue-announcement").textContent = notesText("removedAttached", {name});
    } catch {
      if (state === active) feedback(notesText("removeFailed"));
    } finally {
      if (state === active) { active.operation = null; busy(active, false); focus?.focus(); }
    }
  }
  document.addEventListener("click", event => {
    if (event.target.closest("#add-files") && !state?.busy) byID("attachment-files").click();
  });
  document.addEventListener("click", event => {
    if (state?.busy && event.target.closest('a:not([download]):not([target="_blank"])')) {
      event.preventDefault();
      event.stopImmediatePropagation();
    }
  }, true);
  document.addEventListener("change", event => {
    if (event.target.id !== "attachment-files" || !state || state.busy) return;
    const names = new Set([...document.querySelectorAll("#saved-list [data-filename]")].map(row => row.dataset.filename));
    for (const item of state.files) names.add(item.file.name);
    const limit = Number(byID("editor-attachments").dataset.limit);
    const rejected = [];
    let added = 0;
    for (const file of event.target.files) {
      if (!file.name || file.name === "." || file.name === ".." || /[/\\\p{Cc}]/u.test(file.name)) rejected.push(notesText("invalidFilename", {name: file.name}));
      else if (limit > 0 && file.size > limit) rejected.push(notesText("fileTooLarge", {name: file.name, size: fileSize(limit)}));
      else if (names.has(file.name)) rejected.push(notesText("fileAlreadyQueued", {name: file.name}));
      else { state.files.push({ file, status: "pending" }); names.add(file.name); added++; }
    }
    event.target.value = "";
    if (added) { state.dirty = true; state.revision++; }
    byID("file-warning").textContent = rejected.join(". ");
    byID("file-warning").hidden = rejected.length === 0;
    byID("queue-announcement").textContent = notesText(added === 1 ? "fileAdded" : "filesAdded", {added, count: state.files.length});
    renderFiles(state);
  });
  function navigationError(message, destination = location.href) {
    if (!returning && location.href !== rendered.url) restorePosition(rendered);
    const status = document.getElementById("navigation-status");
    if (!status) return;
    status.hidden = false;
    status.textContent = message + " ";
    const reload = document.createElement("a");
    const url = new URL(destination, location.href);
    reload.href = url.origin === location.origin ? url.href : location.href;
    reload.textContent = notesText("reload");
    status.append(reload);
    status.scrollIntoView({ block: "nearest" });
  }
  document.addEventListener("input", event => {
    if (!state || !state.editor.contains(event.target)) return;
    state.dirty = true;
    state.noteDirty = true;
    state.revision++;
    document.getElementById("draft-status").textContent = notesText("unsavedChanges");
    if (event.target.name !== "content" || state.editor.dataset.diagram) return;
    stopPreview();
    const active = state;
    const preview = document.getElementById("markdown-preview");
    const status = document.getElementById("preview-status");
    status.textContent = "Updating…";
    active.timer = setTimeout(async () => {
      const pending = new AbortController();
      active.pending = pending;
      try {
        const response = await fetch(preview.dataset.url, {
          method: "POST", signal: pending.signal,
          body: new URLSearchParams({ content: active.editor.elements.content.value, key: active.editor.elements.key.value })
        });
        if (!response.ok) throw new Error(notesText("previewUnavailable"));
        const html = await response.text();
        if (state === active && active.pending === pending) {
          preview.innerHTML = html;
          htmx.process(preview);
          status.textContent = notesText("livePreview");
        }
      } catch (error) {
        if (error.name !== "AbortError" && state === active && active.pending === pending) status.textContent = notesText("previewDraftKept");
      }
    }, 350);
  });
  document.addEventListener("submit", event => {
    if (event.target.matches("[data-note-delete]") && !window.confirm(notesText("noteConfirmDelete"))) {
      event.preventDefault();
      return;
    }
    if (event.target === state?.editor) {
      event.preventDefault();
      void saveEditor(state);
    } else if (state && event.target.matches("[data-attachment-form]")) {
      event.preventDefault();
      void removeAttachment(state, event.target);
    }
  });
  window.addEventListener("beforeunload", event => {
    if (state?.dirty || state?.busy) { event.preventDefault(); event.returnValue = ""; }
  });
  document.addEventListener("htmx:beforeRequest", event => {
    if (event.detail.target?.id !== "app-layout") return;
    if (!discardDraft()) { event.preventDefault(); return; }
    pendingHistory?.abort();
    pendingHistory = null;
    navigationConsent.set(event.detail.xhr, { revision: revision(), generation: ++generation });
  });
  document.addEventListener("htmx:beforeSwap", event => {
    if (event.detail.target?.id !== "app-layout") return;
    const consent = navigationConsent.get(event.detail.xhr);
    if (consent && consent.generation !== generation) {
      event.detail.shouldSwap = false;
      return;
    }
    if (event.detail.xhr.status >= 400) {
      event.detail.shouldSwap = false;
      event.detail.isError = false;
      navigationError(event.detail.xhr.status === 401
        ? notesText("sessionUnverified")
        : notesText("pageUnavailable"), event.detail.xhr.responseURL);
      return;
    }
    // A draft can change while the navigation request is in flight.
    if (event.detail.shouldSwap && revision() !== consent?.revision && !discardDraft()) {
      event.detail.shouldSwap = false;
      if (location.href !== rendered.url) restorePosition(rendered);
    }
  });
  document.addEventListener("htmx:beforeCleanupElement", event => {
    if (state && (event.detail.elt === state.editor || event.detail.elt.contains(state.editor))) {
      stopPreview();
      state.operation?.abort();
      state.xhr?.abort();
      state = null;
    }
  });
  document.addEventListener("htmx:afterSwap", event => {
    initialize();
    if (event.target.id === "app-layout") {
      // Bind links before the settle phase so a rapid second click remains an
      // HTMX navigation rather than following an unprocessed native anchor.
      htmx.process(document.getElementById("app-layout"));
      rendered = { position, url: location.href };
    }
  });
  document.addEventListener("htmx:afterSettle", event => {
    if (event.target.id !== "app-layout") return;
    (document.getElementById("default-confirmation") || document.getElementById("main"))?.focus({ preventScroll: true });
  });
  document.addEventListener("htmx:sendError", event => {
    if (event.detail.target?.id !== "app-layout") return;
    navigationError(notesText("navigationFailed"), event.detail.pathInfo?.finalRequestPath);
  });
  document.addEventListener("htmx:timeout", event => {
    if (event.detail.target?.id === "app-layout") navigationError(notesText("navigationTimedOut"));
  });
  document.addEventListener("htmx:pushedIntoHistory", () => {
    position++;
    currentURL = location.href;
    rememberPosition();
  });
  document.addEventListener("htmx:replacedInHistory", () => {
    currentURL = location.href;
    rememberPosition();
  });
  // HTMX marks the outgoing entry immediately before this event, replacing its
  // state object. Reattach our position before HTMX pushes the next entry.
  document.addEventListener("htmx:beforeHistoryUpdate", rememberPosition);
  function restorePosition(previous) {
    const delta = previous.position - position;
    position = previous.position;
    currentURL = previous.url;
    if (delta) {
      returning = true;
      history.go(delta);
    } else {
      history.replaceState({ ...history.state, notesPosition: position }, "", currentURL);
    }
  }
  // This capture listener runs before HTMX's popstate handler. Canceling Back
  // or Forward must restore the original entry as well as keep the live draft.
  window.addEventListener("popstate", event => {
    if (returning) { returning = false; rememberPosition(); event.stopImmediatePropagation(); return; }
    if (!event.state?.htmx) return;
    pendingHistory?.abort();
    pendingHistory = null;
    generation++;
    htmx.trigger(document.getElementById("app-layout"), "htmx:abort");
    const previous = rendered;
    position = Number.isInteger(event.state.notesPosition) ? event.state.notesPosition : position;
    if (!discardDraft()) {
      event.stopImmediatePropagation();
      restorePosition(previous);
      return;
    }
    currentURL = location.href;
    historyConsent = { previous, revision: revision() };
  }, true);
  // History snapshots stay disabled. HTMX fetches fresh HTML and restores only
  // hx-history-elt, keeping header/dialog controllers and their listeners alive.
  document.addEventListener("htmx:historyCacheMiss", event => {
    const consent = historyConsent;
    const xhr = event.detail.xhr;
    pendingHistory = xhr;
    rememberPosition();
    xhr.addEventListener("load", load => {
      if (pendingHistory !== xhr) {
        load.stopImmediatePropagation();
        return;
      }
      pendingHistory = null;
      if (xhr.status >= 400) {
        load.stopImmediatePropagation();
        if (consent) restorePosition(consent.previous);
        navigationError(notesText("restoreFailed"));
      } else if (consent && revision() !== consent.revision && !discardDraft()) {
        load.stopImmediatePropagation();
        restorePosition(consent.previous);
      }
    }, true);
    xhr.addEventListener("error", () => {
      if (pendingHistory !== xhr) return;
      pendingHistory = null;
      if (consent) restorePosition(consent.previous);
      navigationError(notesText("navigationFailed"));
    });
  });
  document.addEventListener("htmx:historyRestore", () => {
    initialize();
    currentURL = location.href;
    rememberPosition();
    document.getElementById("main")?.focus({ preventScroll: true });
  });
  initialize();
})();

function configureEncryption() {
  const encryption = document.querySelector("#encrypted");
  if (!encryption || encryption.dataset.bound) return;
  encryption.dataset.bound = "true";
  const options = document.querySelector("#crypt-options");
  const password = options.querySelector("[name=crypt_password]");
  const initialize = options.querySelector("[name=new_crypt_prefix]");
  const verify = options.querySelector("[name=verify_path]");
  const update = () => {
    options.hidden = !encryption.checked;
    encryption.setAttribute("aria-expanded", String(encryption.checked));
    for (const control of options.querySelectorAll("input, select")) control.disabled = !encryption.checked;
    password.required = encryption.checked;
    verify.required = encryption.checked && !initialize.checked;
    verify.disabled = !encryption.checked || initialize.checked;
    document.getElementById("crypt-existing-file").hidden = initialize.checked;
  };
  encryption.addEventListener("change", update);
  initialize.addEventListener("change", update);
  update();
}

configureEncryption();
document.addEventListener("htmx:afterSwap", configureEncryption);
