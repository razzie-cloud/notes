/* Static fixtures only. No user input is submitted or persisted. */
(() => {
  const workspace = document.querySelector('#notebook-workspace');
  const status = document.querySelector('#notebook-status');
  const links = [...document.querySelectorAll('[data-notebook-link]')];
  function syncNotebook() {
    const view = workspace.querySelector('[data-notebook]');
    for (const link of links) {
      if (link.dataset.notebookLink === view.dataset.notebook) link.setAttribute('aria-current', 'true');
      else link.removeAttribute('aria-current');
    }
    history.replaceState(null, '', '#' + view.dataset.notebook);
    document.querySelector('#theme-link').hash = view.dataset.notebook;
    document.title = view.dataset.name + ' · Notebook sidebar · Razzie Cloud';
    status.className = 'visually-hidden';
    status.textContent = view.dataset.name + ' notebook opened. Sample data.';
  }
  function openHash() {
    const link = links.find(link => '#' + link.dataset.notebookLink === location.hash);
    if (link && link.dataset.notebookLink !== workspace.querySelector('[data-notebook]').dataset.notebook) {
      htmx.ajax('GET', link.getAttribute('hx-get'), {target: workspace, swap: 'innerHTML'});
    }
  }
  document.addEventListener('htmx:afterSettle', event => {
    if (event.detail.target === workspace) syncNotebook();
  });
  function showError(event) {
    if (event.detail.target !== workspace) return;
    status.className = 'notice warning';
    status.textContent = 'The sample notebook could not load. Your current notebook is still open. Select the notebook again to retry.';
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
    workspace.querySelector('#sample-search-help').textContent = term
      ? count + ' sample title matches. Clear the search and press Search to reset.'
      : 'Sample library · search filters the example titles on this page.';
  });
  window.addEventListener('hashchange', openHash);
  window.addEventListener('load', () => {
    if (location.hash && location.hash !== '#personal' && links.some(link => '#' + link.dataset.notebookLink === location.hash)) openHash();
    else syncNotebook();
  });
})();
