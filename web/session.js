(() => {
  const connection = new EventSource('/api/session');
  window.addEventListener('pagehide', () => connection.close(), { once: true });
  window.addEventListener('pageshow', event => {
    if (event.persisted) window.location.reload();
  });
})();
