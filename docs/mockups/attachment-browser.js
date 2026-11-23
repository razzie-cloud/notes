/* Static inventory and authored receipts; no production API requests. */
(() => {
  const root = new URL('.', document.currentScript.src);
  const names = {personal:'Personal', projects:'Projects', archive:'Team archive', ideas:'Weekend ideas'};
  const params = new URLSearchParams(location.search);
  const book = Object.hasOwn(names, params.get('notebook')) ? params.get('notebook') : 'personal';
  let category = params.get('category') === 'orphaned' ? 'orphaned' : 'all';
  let selected = null;
  let opener = null;
  const dialog = document.querySelector('#delete-attachment');
  const workspace = () => document.querySelector('#attachment-workspace');
  const rows = () => [...workspace().querySelectorAll('.browser-row')];
  const theme = () => document.documentElement.dataset.theme;

  function updateURL() {
    const url = new URL(location.href);
    if (url.searchParams.has('notebook') || book !== 'personal') url.searchParams.set('notebook', book);
    if (category === 'orphaned') url.searchParams.set('category', category);
    else url.searchParams.delete('category');
    history.replaceState(null, '', url);
    const link = document.querySelector('[data-theme-link]');
    link.href = new URL((theme() === 'dark' ? '' : 'dark/') + 'attachment-browser.html' + url.search, root);
  }
  function render() {
    const all = rows();
    const orphaned = all.filter(row => row.dataset.orphan === 'true');
    const query = workspace().querySelector('#attachment-search').value.trim().toLowerCase();
    let count = 0;
    all.forEach(row => {
      const matches = (category === 'all' || row.dataset.orphan === 'true') && row.querySelector('.browser-file').textContent.concat(row.querySelector('.browser-parent').textContent).toLowerCase().includes(query);
      row.hidden = !matches;
      if (matches) count++;
    });
    workspace().querySelector('[data-total]').textContent = all.length;
    workspace().querySelector('[data-orphans]').textContent = orphaned.length;
    document.querySelector('#sidebar-attachments').textContent = all.length;
    workspace().querySelectorAll('[data-category]').forEach(button => button.setAttribute('aria-pressed', String(button.dataset.category === category)));
    workspace().querySelector('#result-count').textContent = `${count} ${category === 'orphaned' ? 'orphaned ' : ''}attachment${count === 1 ? '' : 's'}${query ? ' found' : ''}`;
    workspace().querySelector('#attachment-empty').hidden = count > 0;
    workspace().querySelector('.browser-table-heading').hidden = count === 0;
    workspace().querySelector('#empty-title').textContent = query ? 'No matching attachments' : category === 'orphaned' ? 'No orphaned attachments' : 'No attachments yet';
    workspace().querySelector('#empty-copy').textContent = query ? 'Try a different filename or note path.' : category === 'orphaned' ? 'Every listed attachment has a parent note. Nothing needs reviewing here.' : 'Files added to notes in this notebook will appear here.';
    workspace().querySelector('#clear-filters').hidden = !query;
    updateURL();
  }
  function initialize() {
    const panel = workspace();
    document.querySelectorAll('[data-book-link]').forEach(link => {
      if (link.dataset.bookLink === book) link.setAttribute('aria-current','true');
      else link.removeAttribute('aria-current');
    });
    document.querySelector('#context-heading').textContent = 'In ' + names[book];
    document.querySelector('#all-notes-link .nav-count').textContent = panel.dataset.notes;
    document.querySelector('#all-notes-link').href = new URL((theme() === 'dark' ? 'dark/' : '') + 'default-notebook.html#' + book, root);
    document.querySelector('[aria-label="Current notebook"] a[href$="tags.html"] .nav-count').textContent = panel.dataset.tags;
    document.querySelector('.context-tags').hidden = book !== 'personal';
    panel.querySelectorAll('a[download]').forEach(link => link.href = new URL('samples/' + link.getAttribute('href').split('/').pop(), root));
    panel.querySelectorAll('.parent-note').forEach(link => link.href = new URL((theme() === 'dark' ? 'dark/' : '') + 'note.html', root));
    render();
    document.body.dataset.ready = 'true';
  }
  document.addEventListener('click', event => {
    const categoryButton = event.target.closest('[data-category]');
    if (categoryButton) { category = categoryButton.dataset.category; render(); }
    if (event.target.closest('#clear-filters')) {
      workspace().querySelector('#attachment-search').value = '';
      render();
      workspace().querySelector('#attachment-search').focus();
    }
    const remove = event.target.closest('[data-remove]');
    if (remove) {
      selected = remove.closest('.browser-row');
      opener = remove;
      document.querySelector('#delete-filename').textContent = remove.dataset.remove;
      document.querySelector('#delete-feedback').replaceChildren();
      dialog.showModal();
      document.querySelector('#cancel-delete').focus();
    }
    if (event.target.closest('#cancel-delete')) dialog.close();
  });
  document.addEventListener('input', event => { if (event.target.id === 'attachment-search') render(); });
  dialog.addEventListener('cancel', event => {
    if (document.querySelector('#confirm-delete').disabled) event.preventDefault();
  });
  dialog.addEventListener('close', () => {
    if (dialog.open) return;
    if (opener?.isConnected) opener.focus();
    else workspace().querySelector('[data-category="orphaned"]').focus();
    selected = null;
  });
  document.addEventListener('htmx:afterRequest', event => {
    if (event.detail.elt.id !== 'confirm-delete') return;
    if (!event.detail.successful) {
      document.querySelector('#delete-feedback').textContent = 'Could not delete the file. It is still listed. Try again.';
      return;
    }
    const outcome = document.querySelector('#delete-outcome').value;
    if (outcome !== 'success') {
      const messages = {changed:'The file changed since this listing. Reload the list before deleting it.', restored:'The parent note exists again. This file was kept; reload the list to update its category.', failed:'Storage is unavailable. The file was kept. Try again.'};
      document.querySelector('#delete-feedback').textContent = messages[outcome];
      return;
    }
    if (!selected) return;
    const name = selected.querySelector('.browser-file p').textContent;
    selected.remove();
    render();
    const feedback = document.querySelector('#browser-feedback');
    const notice = document.createElement('p');
    notice.className = 'notice';
    notice.textContent = `${name} removed from this preview. No storage was changed.`;
    feedback.replaceChildren(notice);
    dialog.close();
    feedback.focus();
  });
  document.addEventListener('htmx:afterSwap', event => {
    if (event.detail.target.id === 'main') initialize();
  });
  if (book === 'personal') initialize();
  else {
    document.querySelector('#main').setAttribute('aria-busy','true');
    htmx.ajax('GET', new URL(`fragments/attachment-browser-${book}.html`, root).href, {target:'#main',swap:'innerHTML'}).then(() => document.querySelector('#main').removeAttribute('aria-busy')).catch(() => {
      document.querySelector('#main').textContent = 'Could not load this sample notebook. Reload to try again.';
    });
  }
})();
