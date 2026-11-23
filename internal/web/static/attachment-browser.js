"use strict";
(() => {
  const dialog = document.getElementById("attachment-dialog");
  const content = document.getElementById("attachment-dialog-content");
  if (!dialog || !content) return;
  let opener;
  const busy = () => !!content.querySelector("form.htmx-request");
  function closeDialog() {
    dialog.close();
    content.replaceChildren();
    if (opener?.isConnected) opener.focus();
    else document.getElementById("attachments-nav")?.focus();
  }
  function connectionError(event) {
    const target = event.detail.target;
    if (!["attachment-dialog-content", "attachment-delete-feedback"].includes(target?.id)) return;
    const feedback = document.getElementById(target === content ? "attachment-list-feedback" : "attachment-delete-feedback");
    if (!feedback) return;
    feedback.textContent = target === content
      ? "The confirmation could not be loaded. Your files were kept. Try again."
      : "Deletion could not be confirmed. Refresh the list to check the file before trying again.";
    feedback.focus();
  }
  document.addEventListener("htmx:beforeRequest", event => {
    if (event.detail.target === content) opener = event.detail.elt;
    if (busy() && event.detail.target?.id === "app-layout") event.preventDefault();
  });
  document.addEventListener("htmx:beforeSwap", event => {
    if (event.detail.xhr.status >= 400 && ["attachment-list-feedback", "attachment-delete-feedback"].includes(event.detail.target?.id)) {
      event.detail.shouldSwap = true;
      event.detail.isError = false;
    }
  });
  document.addEventListener("htmx:afterSwap", event => {
    const target = event.detail.target;
    if (target === content && content.querySelector("[data-orphan-delete]") && !dialog.open) {
      htmx.process(content);
      dialog.showModal();
      content.querySelector("[data-close-attachment]").focus();
    }
    if (target?.id === "app-layout" && dialog.open) closeDialog();
    if (["attachment-list-feedback", "attachment-delete-feedback"].includes(target?.id)) target.focus();
  });
  document.addEventListener("htmx:historyRestore", () => {
    if (dialog.open && !busy()) closeDialog();
  });
  document.addEventListener("click", event => {
    if (event.target.closest("[data-close-attachment]") && !busy()) closeDialog();
  });
  dialog.addEventListener("cancel", event => {
    event.preventDefault();
    if (!busy()) closeDialog();
  });
  document.addEventListener("attachmentDeleted", event => {
    closeDialog();
    const destination = new URL(event.detail.value, location.href);
    if (!document.getElementById("attachment-browser") || document.getElementById("main")?.dataset.notebook !== destination.searchParams.get("notebook")) return;
    const feedback = document.getElementById("attachment-list-feedback");
    if (feedback) feedback.textContent = "Attachment deleted. Refreshing the list…";
    // A mutation refreshes the existing history entry, retaining category/search.
    htmx.ajax("GET", location.href, {target:"#app-layout", select:"#app-layout", swap:"outerHTML"});
  });
  document.addEventListener("htmx:sendError", connectionError);
  document.addEventListener("htmx:timeout", connectionError);
})();
