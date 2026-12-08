(() => {
  'use strict';
  document.addEventListener('htmx:beforeSwap',event=> {
    if(event.detail.target?.id==='public-content' && event.detail.xhr.status>=400) {
      event.detail.shouldSwap=false;event.detail.isError=false;
      const status=document.getElementById('public-navigation-status');
      status.textContent=status.dataset.message;status.hidden=false;status.focus();
    }
    if(event.detail.target?.id==='share-feedback' || event.detail.target?.id.startsWith('share-revoke-feedback-')) {
      if(event.detail.xhr.status>=400) {event.detail.shouldSwap=true;event.detail.isError=false;}
    }
  });
  document.addEventListener('click',async event=> {
    const button=event.target.closest('[data-copy-share]');
    if(!button) return;
    try {
      await navigator.clipboard.writeText(button.dataset.copyShare);
      button.parentElement.querySelector('[data-copy-status]').textContent=button.dataset.copied;
    } catch {
      const input=button.closest('.share-card').querySelector('input[readonly]');
      input.focus();input.select();
    }
  });
})();
