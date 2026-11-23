/* Static authored receipts only; the demo preference lasts in this tab. */
(() => {
  const names = {personal: 'Personal', projects: 'Projects', archive: 'Team archive', ideas: 'Weekend ideas'};
  const key = 'notes-default-notebook-preview';
  const assets = new URL('.', document.currentScript.src);
  const workspace = document.querySelector('#notebook-workspace');
  const feedback = document.querySelector('#default-feedback');
  const controls = document.querySelector('.default-controls')?.cloneNode(true);
  const links = [...document.querySelectorAll('[data-notebook-link]')];
  let defaultNotebook = sessionStorage.getItem(key);
  if (!Object.hasOwn(names, defaultNotebook)) defaultNotebook = 'personal';

  function syncMarkers() {
    for (const badge of document.querySelectorAll('[data-default-badge]')) badge.hidden = badge.dataset.defaultBadge !== defaultNotebook;
    for (const button of document.querySelectorAll('[data-make-default]')) button.hidden = button.dataset.makeDefault === defaultNotebook;
    for (const star of document.querySelectorAll('[data-sidebar-default]')) star.hidden = star.dataset.sidebarDefault !== defaultNotebook;
    for (const card of document.querySelectorAll('[data-notebook-card]')) card.toggleAttribute('data-is-default', card.dataset.notebookCard === defaultNotebook);
    const view = workspace?.querySelector('[data-notebook]');
    if (view) document.querySelector('#default-explanation').textContent = view.dataset.notebook === defaultNotebook
      ? 'Opens when you launch Notes.' : 'Make this the notebook Notes opens first.';
  }

  function syncNotebook() {
    const view = workspace.querySelector('[data-notebook]');
    const slug = view.dataset.notebook;
    const heading = view.querySelector('h1');
    if (!view.querySelector('.default-controls')) {
      const title = document.createElement('div');
      title.className = 'default-title';
      heading.before(title);
      title.append(heading, controls.cloneNode(true));
      view.querySelector('.page-heading .muted').id = 'default-explanation';
    }
    const action = view.querySelector('[data-make-default]');
    action.dataset.makeDefault = slug;
    action.setAttribute('aria-label', 'Make ' + names[slug] + ' your default notebook');
    action.setAttribute('hx-get', new URL('fragments/default-' + slug + '.html', assets).pathname);
    view.querySelector('[data-default-badge]').dataset.defaultBadge = slug;
    for (const link of links) {
      if (link.dataset.notebookLink === slug) link.setAttribute('aria-current', 'true');
      else link.removeAttribute('aria-current');
    }
    for (const link of document.querySelectorAll('.current-library')) link.href = 'default-notebook.html#' + slug;
    for (const link of view.querySelectorAll('.notebook-settings')) link.href = 'default-notebooks.html';
    history.replaceState(null, '', '#' + slug);
    document.querySelector('#theme-link').hash = slug;
    document.title = names[slug] + ' · Default notebook · Razzie Cloud';
    const status = document.querySelector('#notebook-status');
    status.className = 'visually-hidden';
    status.textContent = names[slug] + ' notebook opened. Sample data.';
    syncMarkers();
    htmx.process(view);
  }

  function openNotebook(slug) {
    if (!workspace || workspace.querySelector('[data-notebook]').dataset.notebook === slug) return;
    const link = links.find(link => link.dataset.notebookLink === slug);
    htmx.ajax('GET', link.getAttribute('hx-get'), {target: workspace, swap: 'innerHTML'});
  }

  document.addEventListener('htmx:afterSwap', event => {
    if (event.detail.target !== feedback) return;
    const receipt = feedback.querySelector('[data-default-receipt]');
    if (!receipt || !Object.hasOwn(names, receipt.dataset.defaultReceipt)) return;
    defaultNotebook = receipt.dataset.defaultReceipt;
    sessionStorage.setItem(key, defaultNotebook);
    syncMarkers();
    const badge = document.querySelector('[data-default-badge="' + defaultNotebook + '"]');
    badge.tabIndex = -1;
    badge.focus({preventScroll: true});
  });
  document.addEventListener('htmx:afterSettle', event => {
    if (event.detail.target === workspace) syncNotebook();
  });
  function showError(event) {
    if (event.detail.target === feedback) {
      feedback.innerHTML = '<p class="notice warning">Your default notebook could not be changed. Try Make default again.</p>';
    } else if (event.detail.target === workspace) {
      const status = document.querySelector('#notebook-status');
      status.className = 'notice warning';
      status.textContent = 'The sample notebook could not load. Select it again to retry.';
    }
  }
  document.addEventListener('htmx:responseError', showError);
  document.addEventListener('htmx:sendError', showError);
  document.addEventListener('submit', event => {
    if (!event.target.matches('[data-sample-search]')) return;
    event.preventDefault();
    const term = event.target.querySelector('input').value.trim().toLowerCase();
    let count = 0;
    for (const row of workspace.querySelectorAll('.note-row')) {
      row.hidden = !row.querySelector('h2').textContent.toLowerCase().includes(term);
      if (!row.hidden) count++;
    }
    workspace.querySelector('[data-result-count]').textContent = count;
    const list = workspace.querySelector('.note-list');
    if (list) list.hidden = count === 0;
    workspace.querySelector('.no-results').hidden = count > 0 || !term;
  });
  window.addEventListener('hashchange', () => {
    const slug = location.hash.slice(1);
    if (Object.hasOwn(names, slug)) openNotebook(slug);
  });
  syncMarkers();
  if (workspace) {
    const slug = location.hash.slice(1);
    const initial = Object.hasOwn(names, slug) ? slug : defaultNotebook;
    syncNotebook();
    openNotebook(initial);
  } else {
    for (const link of links) link.removeAttribute('aria-current');
  }
})();
