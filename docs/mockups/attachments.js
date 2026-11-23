/* Static preview: retain file metadata only; never read or upload file contents. */
(() => {
  'use strict';
  const $ = selector => document.querySelector(selector);
  const form = $('#attachment-editor');
  const queue = [];
  let nextID = 0;
  let busy = false;
  let dirty = false;
  let newNote = document.body.dataset.newNote === 'true';
  let sampleBatch = 0;
  let nextResult = 'success';
  const lightURL = document.documentElement.dataset.theme === 'light' ? location.href : $('[data-theme-link]').href;
  const darkURL = document.documentElement.dataset.theme === 'dark' ? location.href : $('[data-theme-link]').href;
  const savedNames = new Set([...$('#saved-list').querySelectorAll('p')].map(p => p.textContent));
  const fileIcon = '<span class="file-symbol" aria-hidden="true"><svg class="icon" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6"><path d="M14 3H5v18h14V8Z"/><path d="M14 3v5h5M8 12h8M8 16h6"/></svg></span>';
  const pause = ms => new Promise(resolve => setTimeout(resolve, ms));
  const size = bytes => bytes < 1024 ? `${bytes} B` : bytes < 1048576 ? `${(bytes / 1024).toFixed(1)} KB` : `${(bytes / 1048576).toFixed(1)} MB`;

  function announce(message) {
    $('#queue-announcement').textContent = message;
  }

  function render() {
    $('#pending-list').replaceChildren();
    for (const item of queue) {
      const row = document.createElement('li');
      row.className = 'attachment-row';
      row.dataset.fileID = item.id;
      // Only this fixed markup is HTML. Filenames always use textContent.
      row.innerHTML = fileIcon + '<div class="file-copy"><p></p><small></small></div><span class="badge amber file-state"></span><button type="button" class="text-button">Remove</button>';
      row.querySelector('p').textContent = item.name;
      row.querySelector('small').textContent = size(item.size);
      row.querySelector('.file-state').textContent = item.state;
      row.querySelector('.file-state').classList.toggle('green', item.state === 'Uploaded');
      row.querySelector('.file-state').classList.toggle('amber', item.state !== 'Uploaded');
      const remove = row.querySelector('button');
      remove.setAttribute('aria-label', `Remove ${item.name}`);
      remove.disabled = busy;
      // Completed files are retained for retry, rather than offered as pending removals.
      remove.hidden = item.state === 'Uploaded';
      remove.addEventListener('click', () => {
        const position = queue.indexOf(item);
        queue.splice(position, 1);
        dirty = true;
        render();
        const buttons = [...$('#pending-list').querySelectorAll('button:not([hidden])')];
        (buttons[Math.min(position, buttons.length - 1)] || $('#add-files')).focus();
        announce(`${item.name} removed from pending uploads.`);
      });
      $('#pending-list').append(row);
    }
    $('#pending-section').hidden = queue.length === 0;
    $('#pending-count').textContent = queue.length;
    $('#pending-section h3').firstChild.textContent = queue.some(item => item.state === 'Uploaded') ? 'Upload list ' : 'Pending upload ';
    $('#pending-size').textContent = `${size(queue.reduce((sum, item) => sum + item.size, 0))} total`;
    $('#empty-attachments').hidden = queue.length > 0 || savedNames.size > 0;
    $('#saved-section').hidden = savedNames.size === 0;
    $('#saved-count').textContent = savedNames.size;
    for (const button of document.querySelectorAll('[data-remove-attached]')) button.disabled = busy;
    $('#save-note').textContent = busy ? 'Saving…' : newNote ? 'Create note' : 'Save changes';
    if (!busy) $('#draft-status').textContent = queue.length ? `Unsaved changes · ${queue.filter(item => item.state !== 'Uploaded').length} files pending` : newNote ? 'New note · not saved yet' : dirty ? 'Unsaved changes' : 'All changes saved · preview only';
  }

  function addFiles(files) {
    if (busy) return;
    const duplicates = [];
    let added = 0;
    for (const file of files) {
      if (savedNames.has(file.name) || queue.some(item => item.name === file.name)) {
        duplicates.push(file.name);
        continue;
      }
      queue.push({ id: String(++nextID), name: file.name, size: file.size, state: 'Pending' });
      added++;
    }
    $('#file-warning').hidden = duplicates.length === 0;
    $('#file-warning').textContent = duplicates.length ? `Already attached or queued: ${duplicates.join(', ')}. Rename a different file with the same name before adding it.` : '';
    if (added) {
      dirty = true;
      $('#save-feedback').replaceChildren();
    }
    render();
    announce(`${added} ${added === 1 ? 'file added' : 'files added'}. ${queue.length} in the upload list.`);
  }

  function sampleFiles() {
    sampleBatch++;
    const suffix = sampleBatch === 1 ? '' : `-${sampleBatch}`;
    addFiles([
      { name: `network-diagram${suffix}.png`, size: 2516582 },
      { name: `restore-test${suffix}.md`, size: 12288 },
      { name: `disk-layout${suffix}.csv`, size: 8192 }
    ]);
  }

  function setBusy(value) {
    busy = value;
    $('#editor-fields').disabled = value;
    for (const selector of ['#add-files', '#attachment-files', '#sample-files', '#save-note', '#save-outcome']) $(selector).disabled = value;
    for (const link of document.querySelectorAll('[data-leave]')) {
      if (value) link.setAttribute('aria-disabled', 'true');
      else link.removeAttribute('aria-disabled');
    }
    form.setAttribute('aria-busy', String(value));
    render();
  }

  function feedbackFailed() {
    $('#save-feedback').textContent = 'The preview receipt could not load. Your draft and file list are still here. Click Save to retry.';
    setBusy(false);
    $('#upload-progress').hidden = true;
    $('#save-feedback').focus();
  }

  function finish(result) {
    if (result === 'success') {
      for (const item of queue) {
        const row = document.createElement('div');
        row.className = 'attachment-row';
        row.innerHTML = fileIcon;
        const copy = document.createElement('div');
        copy.className = 'file-copy';
        const name = document.createElement('p');
        name.textContent = item.name;
        const meta = document.createElement('small');
        meta.textContent = `${size(item.size)} · attached in this preview`;
        copy.append(name, meta);
        row.append(copy, attachedRemove(item.name));
        $('#saved-list').append(row);
        htmx.process(row);
        savedNames.add(item.name);
      }
      queue.length = 0;
      dirty = false;
      newNote = false;
    }
    setBusy(false);
    $('#upload-progress').hidden = true;
    $('#save-feedback').focus();
  }

  // Authored HTMX receipts demonstrate results without submitting editor or file data.
  const base = form.getAttribute('hx-get').replace('attachments-saved.html', '');
  function attachedRemove(name) {
    const button = document.createElement('button');
    button.type = 'button';
    button.className = 'text-button';
    button.textContent = 'Remove';
    button.setAttribute('aria-label', `Remove ${name}`);
    button.setAttribute('data-remove-attached', '');
    button.setAttribute('hx-get', base + 'attachments-removed.html');
    button.setAttribute('hx-swap', 'none');
    button.setAttribute('hx-params', 'none');
    button.setAttribute('hx-sync', '#saved-list:drop');
    button.setAttribute('hx-disabled-elt', '#saved-list [data-remove-attached], #save-note');
    return button;
  }
  for (const [result, file] of [['upload-failed', 'attachments-interrupted.html'], ['conflict', 'attachments-conflict.html']]) {
    const receipt = document.createElement('div');
    receipt.hidden = true;
    receipt.dataset.receipt = result;
    receipt.setAttribute('hx-get', base + file);
    receipt.setAttribute('hx-trigger', 'preview-result');
    receipt.setAttribute('hx-target', '#save-feedback');
    receipt.setAttribute('hx-params', 'none');
    document.body.append(receipt);
    htmx.process(receipt);
  }
  function receipt(result) {
    nextResult = result;
    htmx.trigger(result === 'success' ? form : $(`[data-receipt="${result}"]`), result === 'success' ? 'preview-save' : 'preview-result');
  }
  document.addEventListener('htmx:afterSwap', event => {
    if (event.detail.target.id === 'save-feedback' && busy) finish(nextResult);
  });
  document.addEventListener('htmx:afterRequest', event => {
    const button = event.detail.elt;
    if (button.matches('[data-remove-attached]')) {
      if (event.detail.successful) {
        const row = button.closest('.attachment-row');
        const name = row.querySelector('p').textContent;
        const position = [...$('#saved-list').children].indexOf(row);
        savedNames.delete(name);
        row.remove();
        render();
        const buttons = [...$('#saved-list').querySelectorAll('button')];
        (buttons[Math.min(position, buttons.length - 1)] || $('#add-files')).focus();
        $('#file-warning').hidden = true;
        announce(`${name} removed from attached files in this preview.`);
      } else if (event.detail.failed) {
        $('#file-warning').hidden = false;
        $('#file-warning').textContent = 'The preview could not remove this attachment. Try Remove again. Your draft and pending files are still here.';
      }
      return;
    }
    if (event.detail.target?.id === 'save-feedback' && event.detail.failed && busy) feedbackFailed();
  });
  document.addEventListener('htmx:beforeRequest', event => {
    if (busy && event.detail.elt.matches('[data-remove-attached]')) event.preventDefault();
  });

  $('#add-files').addEventListener('click', () => $('#attachment-files').click());
  $('#attachment-files').addEventListener('change', event => {
    addFiles(event.target.files);
    event.target.value = ''; // Allow the same file to be reselected after removing it.
  });
  $('#sample-files').addEventListener('click', sampleFiles);
  form.addEventListener('input', () => { dirty = true; render(); });
  form.addEventListener('submit', async event => {
    event.preventDefault();
    if (busy || $('#saved-list .htmx-request')) return;
    const outcome = $('#save-outcome').value;
    $('#save-feedback').replaceChildren();
    setBusy(true);
    $('#draft-status').textContent = 'Saving note…';
    await pause(350);
    if (outcome === 'conflict') { receipt('conflict'); return; }
    // A new note exists before its attachments; an interrupted batch must not claim total success.
    newNote = false;
    const remaining = queue.filter(item => item.state !== 'Uploaded');
    $('#draft-status').textContent = remaining.length ? 'Uploading attachments…' : 'Finishing save…';
    const total = remaining.reduce((sum, item) => sum + Math.max(1, item.size), 0);
    let completed = 0;
    $('#upload-progress').hidden = remaining.length === 0;
    for (let index = 0; index < remaining.length; index++) {
      const item = remaining[index];
      item.state = 'Uploading';
      render();
      $('#upload-label').textContent = `Uploading ${index + 1} of ${remaining.length}`;
      $('#upload-detail').textContent = item.name;
      for (let step = 0; step <= 10; step++) {
        const percent = Math.round((completed + Math.max(1, item.size) * step / 10) / total * 100);
        $('#upload-bar').value = percent;
        $('#upload-bar').textContent = `${percent}%`;
        $('#upload-percent').textContent = `${percent}%`;
        await pause(95);
        if (outcome === 'upload-failed' && index === Math.min(1, remaining.length - 1) && step === 5) {
          item.state = 'Retry needed';
          $('#save-outcome').value = 'success';
          receipt('upload-failed');
          return;
        }
      }
      item.state = 'Uploaded';
      completed += Math.max(1, item.size);
    }
    $('#draft-status').textContent = 'Finishing save…';
    render();
    await pause(300);
    receipt('success');
  });
  $('[data-theme-link]').addEventListener('click', event => {
    event.preventDefault();
    const dark = document.documentElement.dataset.theme !== 'dark';
    document.documentElement.dataset.theme = dark ? 'dark' : 'light';
    event.currentTarget.textContent = dark ? 'Light mode' : 'Dark mode';
    event.currentTarget.href = dark ? lightURL : darkURL;
    // Keep the current editor and selected file metadata intact during theme preview.
  });
  document.addEventListener('click', event => {
    const link = event.target.closest('a');
    if (busy && link && !link.hasAttribute('data-theme-link') && !link.hasAttribute('download')) event.preventDefault();
  });
  if (!newNote) sampleFiles();
  render();
})();
