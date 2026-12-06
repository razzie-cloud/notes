(() => {
  let grid;
  const observer = new ResizeObserver(measure);
  function measure() {
    if (!grid?.isConnected) return;
    for (const preview of grid.querySelectorAll('.paper-preview, .paper-bottom .tag-list')) {
      const overflowing = preview.matches('.paper-preview') && preview.scrollHeight > preview.clientHeight + 1;
      preview.classList.toggle('fits', !overflowing);
      const bounds = preview.getBoundingClientRect();
      for (const link of preview.querySelectorAll('a')) {
        const rect = link.getBoundingClientRect();
        const clipped = rect.bottom > bounds.bottom - (overflowing ? 56 : 0) || rect.top < bounds.top;
        link.tabIndex = clipped ? -1 : 0;
        link.classList.toggle('clipped-link', clipped);
      }
    }
  }
  function initialize() {
    observer.disconnect();
    grid = document.querySelector('.paper-grid');
    if (grid) observer.observe(grid);
    measure();
  }
  document.addEventListener('htmx:beforeCleanupElement', event => {
    if (grid && (event.detail.elt === grid || event.detail.elt.contains(grid))) {
      observer.disconnect();
      grid = null;
    }
  });
  document.addEventListener('htmx:afterSwap', initialize);
  document.addEventListener('htmx:afterSettle', event => {
    const form = event.detail.requestConfig?.elt;
    if (form?.matches('[data-pin-form]')) {
      document.getElementById(form.querySelector('button').id)?.focus({preventScroll:true});
    }
  });
  document.addEventListener('load', event => {
    if (event.target.matches?.('.paper-preview img')) measure();
  }, true);
  initialize();
})();
