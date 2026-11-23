"use strict";
// Navigation swaps the notebook context and sidebar together. Keep one set of
// browser listeners while editor instances, previews and requests come and go.
(() => {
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
    return !state?.dirty || window.confirm("Discard your unsaved note changes?");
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
    if (editor && location.pathname === "/save") {
      const url = new URL("/edit", location.href);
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
  const fileSize = bytes => bytes < 1024 ? `${bytes} B` : bytes < 1048576 ? `${(bytes / 1024).toFixed(1)} KB` : `${(bytes / 1048576).toFixed(1)} MB`;
  function fileIcon() { return byID("attachment-icon").content.firstElementChild.cloneNode(true); }
  function feedback(message, warning = true) {
    const notice = document.createElement("div");
    notice.className = warning ? "notice warning" : "notice";
    notice.textContent = message;
    byID("save-feedback").replaceChildren(notice);
    byID("save-feedback").focus({ preventScroll: true });
    byID("save-feedback").scrollIntoView({ block: "nearest" });
  }
  function renderFiles(active) {
    if (state !== active || !byID("pending-list")) return;
    byID("pending-list").replaceChildren();
    for (const item of active.files) {
      const row = document.createElement("li");
      row.className = "attachment-row";
      row.innerHTML = '<div class="file-copy"><p></p><small></small></div><span class="badge file-state"></span><button type="button" class="text-button">Remove</button>';
      row.prepend(fileIcon());
      row.querySelector("p").textContent = item.file.name;
      row.querySelector("small").textContent = fileSize(item.file.size);
      const badge = row.querySelector(".file-state");
      badge.textContent = item.result ? "Uploaded" : item.status;
      badge.classList.add(item.result ? "green" : "amber");
      const remove = row.querySelector("button");
      remove.setAttribute("aria-label", `Remove ${item.file.name}`);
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
        byID("queue-announcement").textContent = `${item.file.name} removed from pending uploads.`;
      });
      byID("pending-list").append(row);
    }
    byID("pending-section").hidden = active.files.length === 0;
    byID("pending-count").textContent = active.files.length;
    byID("queue-title").textContent = active.files.some(item => item.result) ? "Upload list" : "Pending upload";
    byID("pending-size").textContent = `${fileSize(active.files.reduce((sum, item) => sum + item.file.size, 0))} total`;
    const attached = byID("saved-list").children.length;
    byID("saved-count").textContent = attached;
    byID("saved-section").hidden = attached === 0;
    byID("empty-attachments").hidden = attached > 0 || active.files.length > 0;
    byID("save-note").textContent = active.busy === "save" ? "Saving…" : active.editor.elements.etag.value === "*" ? "Create note" : "Save changes";
    if (!active.busy) byID("draft-status").textContent = active.files.length
      ? `Unsaved changes · ${active.files.filter(item => !item.result).length} files pending`
      : active.noteDirty ? "Unsaved changes" : "Explicit save · Markdown stays portable.";
  }
  function busy(active, kind) {
    active.busy = kind;
    active.revision++;
    byID("editor-fields").disabled = !!kind;
    for (const selector of ["#add-files", "#attachment-files", "#save-note", "#saved-list button"]) {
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
    if (status === 401) return "Your session could not be verified. Sign in in another tab, then retry. Your draft and files are still here.";
    if (status === 403) return "This notebook or its connection is read-only, or access is no longer available. Your draft and files are still here.";
    if (status === 412) return upload ? "This attachment already exists. Remove it from the pending list or rename the file before adding it again." : "This note changed elsewhere. Your draft and pending files are still here. Open the current note in another tab and compare before saving.";
    if (status === 413) return upload ? "This attachment exceeds the allowed size." : "This note exceeds the allowed size. Your draft and files are still here.";
    return upload ? "The attachment could not be uploaded. Your file list is still here." : "The save could not be completed. Your draft and files are still here.";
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
    active.noteDirty = false;
    const url = new URL("/edit", location.href);
    url.search = new URLSearchParams({ notebook: active.notebook, key: result.key });
    history.replaceState(history.state, "", url);
    currentURL = location.href;
    rendered = { position, url: currentURL };
    document.querySelector(".page-heading h1").textContent = "Edit note";
    document.querySelector('nav[aria-label="breadcrumb"] li:last-child').textContent = "Edit note";
    const title = active.editor.elements.title.value.trim();
    document.title = (title ? title + " · " : "") + "Notes · Razzie Cloud";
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
      for (const event of ["error", "timeout", "abort"]) xhr.addEventListener(event, () => reject(new Error("Upload interrupted. Your file list is still here. Retrying never overwrites existing attachments.")));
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
    remove.textContent = "Remove";
    remove.setAttribute("aria-label", `Remove ${item.file.name}`);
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
    byID("draft-status").textContent = "Saving note…";
    let current;
    let saved = false;
    try {
      await saving;
      saved = true;
      const remaining = active.files.filter(item => !item.result);
      const total = remaining.reduce((sum, item) => sum + Math.max(1, item.file.size), 0);
      let completed = 0;
      byID("upload-progress").hidden = remaining.length === 0;
      byID("draft-status").textContent = remaining.length ? "Uploading attachments…" : "Finishing save…";
      for (const [index, item] of remaining.entries()) {
        current = item;
        item.status = "Uploading";
        renderFiles(active);
        byID("upload-label").textContent = `Uploading ${index + 1} of ${remaining.length}`;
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
      feedback("Saved. Your note and attachments are up to date.", false);
    } catch (error) {
      if (state !== active) return;
      if (current && !current.result) current.status = "Retry needed";
      active.dirty = true;
      active.noteDirty ||= !saved;
      const message = error instanceof TypeError ? requestError(0) : error.message;
      feedback(saved ? `The note was saved, but an attachment upload failed. ${message} Files marked Uploaded will be kept; Save retries the remaining files.` : message);
    } finally {
      if (state === active) {
        active.xhr = null;
        active.operation = null;
        byID("upload-progress").hidden = true;
        busy(active, false);
      }
    }
  }
  async function removeAttachment(active, form) {
    if (active.busy) return;
    const data = new URLSearchParams(new FormData(form));
    active.operation = new AbortController();
    busy(active, "remove");
    byID("draft-status").textContent = "Removing attachment…";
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
      byID("queue-announcement").textContent = `${name} removed from attached files.`;
    } catch {
      if (state === active) feedback("The attachment could not be removed. Your draft, attached file and pending files are still here. Try Remove again.");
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
      if (!file.name || file.name === "." || file.name === ".." || /[/\\\p{Cc}]/u.test(file.name)) rejected.push(`${file.name}: invalid filename`);
      else if (limit > 0 && file.size > limit) rejected.push(`${file.name}: exceeds ${fileSize(limit)}`);
      else if (names.has(file.name)) rejected.push(`${file.name}: already attached or queued`);
      else { state.files.push({ file, status: "Pending" }); names.add(file.name); added++; }
    }
    event.target.value = "";
    if (added) { state.dirty = true; state.revision++; }
    byID("file-warning").textContent = rejected.join(". ");
    byID("file-warning").hidden = rejected.length === 0;
    byID("queue-announcement").textContent = `${added} ${added === 1 ? "file" : "files"} added. ${state.files.length} in the upload list.`;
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
    reload.textContent = "Reload page";
    status.append(reload);
    status.scrollIntoView({ block: "nearest" });
  }
  document.addEventListener("input", event => {
    if (!state || !state.editor.contains(event.target)) return;
    state.dirty = true;
    state.noteDirty = true;
    state.revision++;
    document.getElementById("draft-status").textContent = "Unsaved changes";
    if (event.target.name !== "content") return;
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
        if (!response.ok) throw new Error("Preview unavailable");
        const html = await response.text();
        if (state === active && active.pending === pending) {
          preview.innerHTML = html;
          htmx.process(preview);
          status.textContent = "Live preview";
        }
      } catch (error) {
        if (error.name !== "AbortError" && state === active && active.pending === pending) status.textContent = "Preview unavailable · draft kept";
      }
    }, 350);
  });
  document.addEventListener("submit", event => {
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
        ? "Your session could not be verified. Your current page and any draft are still here."
        : "This page could not be opened. Your current page and any draft are still here.", event.detail.xhr.responseURL);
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
    navigationError("Navigation failed or sign-in is required. Your current page and any draft are still here.", event.detail.pathInfo?.finalRequestPath);
  });
  document.addEventListener("htmx:timeout", event => {
    if (event.detail.target?.id === "app-layout") navigationError("Navigation timed out. Your current page and any draft are still here.");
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
        navigationError("This page could not be restored. Your current page and any draft are still here.");
      } else if (consent && revision() !== consent.revision && !discardDraft()) {
        load.stopImmediatePropagation();
        restorePosition(consent.previous);
      }
    }, true);
    xhr.addEventListener("error", () => {
      if (pendingHistory !== xhr) return;
      pendingHistory = null;
      if (consent) restorePosition(consent.previous);
      navigationError("Navigation failed or sign-in is required. Your current page and any draft are still here.");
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
