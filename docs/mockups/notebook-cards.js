/* Static preview: local filtering and pinning only; nothing is sent or saved. */
(() => {
  const grid = document.querySelector('.paper-grid');
  const cards = [...grid.children];
  const status = document.querySelector('#card-status');
  function fadePreviews() {
    for (const card of cards) {
      const preview = card.querySelector('.paper-preview');
      preview.classList.toggle('is-overflowing', preview.scrollHeight > preview.clientHeight + 1);
    }
  }
  for (const card of cards) {
    card.querySelector('.pin-toggle').addEventListener('click', event => {
      const button = event.currentTarget;
      const pinned = card.dataset.pinned !== 'true';
      card.dataset.pinned = String(pinned);
      button.setAttribute('aria-pressed', String(pinned));
      button.title = pinned ? 'Unpin note' : 'Pin note';
      card.querySelector('.pin-label').textContent = pinned ? 'Pinned' : 'Note';
      const ordered = [...cards].sort((a, b) => Number(b.dataset.pinned === 'true') - Number(a.dataset.pinned === 'true') || Number(a.dataset.rank) - Number(b.dataset.rank));
      grid.append(...ordered);
      button.focus({preventScroll:true});
      status.textContent = card.querySelector('h2').textContent + (pinned ? ' pinned. Pinned notes appear first.' : ' unpinned. Returned to recently updated order.') + ' Sample change only.';
      fadePreviews();
    });
  }
  document.querySelector('#card-search').addEventListener('submit', event => {
    event.preventDefault();
    const term = document.querySelector('#search').value.trim().toLowerCase();
    let count = 0;
    for (const card of cards) {
      card.hidden = ![card.querySelector('h2'), card.querySelector('.paper-preview'), card.querySelector('.tag')].some(element => element.textContent.toLowerCase().includes(term));
      if (!card.hidden) count++;
    }
    document.querySelector('#result-count').textContent = count;
    document.querySelector('#no-results').hidden = count > 0;
    status.textContent = count + ' sample notes shown.';
    fadePreviews();
  });
  new ResizeObserver(fadePreviews).observe(grid);
  fadePreviews();
})();
